package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const debugPort = "9333"

// stopBrowser closes the sign-in browser on desktop once pairing ends.
var stopBrowser = func() {}

// watchConfigTab swaps the raw config page for a friendly status page as
// soon as the sign-in tab reaches it.
func watchConfigTab(port string) {
	signinTab.Lock()
	known := signinTab.targetID != ""
	signinTab.Unlock()
	if known {
		return
	}
	if id := findConfigTab(port); id != "" {
		signinTab.Lock()
		signinTab.port, signinTab.targetID = port, id
		signinTab.Unlock()
		showPage(pageWorking())
	}
}

// browserCookies opens Chrome or Edge with a throwaway profile, lets the user
// sign in to Google Messages, then reads the Google cookies over the
// DevTools protocol and writes them to cookiesFile.
func browserCookies() error {
	if runtime.GOOS == "android" {
		return androidCookies()
	}
	bin := findBrowser()
	if bin == "" {
		return errors.New("could not find Chrome or Edge; install one or put cookies in " + cookiesFile)
	}
	profile, err := os.MkdirTemp("", "textbridge-signin-")
	if err != nil {
		return err
	}
	cmd := exec.Command(bin,
		"--remote-debugging-port="+debugPort,
		"--user-data-dir="+profile,
		"--no-first-run", "--no-default-browser-check",
		"--disable-features=EnableBoundSessionCredentials,DeviceBoundSessionCredentials",
		"about:blank")
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not start browser: %w", err)
	}
	stopBrowser = func() { _ = cmd.Process.Kill(); _ = os.RemoveAll(profile) }
	opened := false
	for i := 0; i < 30 && !opened; i++ {
		time.Sleep(500 * time.Millisecond)
		opened = openSigninTab(debugPort) == nil
	}
	if !opened {
		return errors.New("could not control the sign-in browser window")
	}
	fmt.Println("Step 1 of 2: Sign in")
	fmt.Println("  A browser window is opening. Sign in with the Google account your")
	fmt.Println("  phone's Messages app uses. The window closes by itself when you're done.")
	fmt.Println()

	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		time.Sleep(3 * time.Second)
		watchConfigTab(debugPort)
		if ok, err := saveIfSignedIn(debugPort); ok || err != nil {
			if ok {
				fmt.Println("  Signed in.")
				fmt.Println()
			}
			return err
		}
	}
	return errors.New("timed out waiting for sign-in")
}

// saveIfSignedIn writes the Google cookies to cookiesFile once the browser
// holds a full Google session plus the messages.google.com OSID cookie.
func saveIfSignedIn(port string) (bool, error) {
	cookies, err := cdpCookies(port)
	if err != nil {
		return false, nil
	}
	flat := map[string]string{}
	haveOSID := false
	for _, c := range cookies {
		if c.Domain == ".google.com" {
			flat[c.Name] = c.Value
		}
	}
	for _, c := range cookies {
		if strings.HasSuffix(c.Domain, "messages.google.com") {
			flat[c.Name] = c.Value
			if c.Name == "OSID" {
				haveOSID = true
			}
		}
	}
	if flat["SAPISID"] == "" || !haveOSID {
		return false, nil
	}
	data, _ := json.Marshal(flat)
	return true, os.WriteFile(cookiesFile, data, 0600)
}

type cdpCookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
}

func cdpCookies(port string) ([]cdpCookie, error) {
	var res struct {
		Cookies []cdpCookie `json:"cookies"`
	}
	err := cdpCall(port, "Storage.getCookies", nil, &res)
	return res.Cookies, err
}

// cdpCall sends one DevTools protocol command to the browser and decodes
// its result into out.
func cdpCall(port, method string, params any, out any) error {
	return cdpCallSession(port, "", method, params, out)
}

// cdpCallSession sends one command, to a tab when target is set (through a
// flattened session) or to the browser otherwise.
func cdpCallSession(port, target, method string, params any, out any) error {
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/json/version")
	if err != nil {
		return err
	}
	var ver struct {
		WS string `json:"webSocketDebuggerUrl"`
	}
	err = json.NewDecoder(resp.Body).Decode(&ver)
	resp.Body.Close()
	if err != nil || ver.WS == "" {
		return errors.New("no debugger url")
	}
	timeout := 10 * time.Second
	if method == "Runtime.evaluate" {
		timeout = 40 * time.Second // awaits a script that gives up after 25s
	}
	// Chrome refuses DevTools websockets that carry an Origin header;
	// coder/websocket sends none by default.
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, ver.WS, nil)
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(32 << 20)

	type reply struct {
		ID     int             `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	send := func(id int, method, session string, params any) (json.RawMessage, error) {
		req := map[string]any{"id": id, "method": method}
		if params != nil {
			req["params"] = params
		}
		if session != "" {
			req["sessionId"] = session
		}
		if err := wsjson.Write(ctx, conn, req); err != nil {
			return nil, err
		}
		for {
			var msg reply
			if err := wsjson.Read(ctx, conn, &msg); err != nil {
				return nil, err
			}
			if msg.ID != id {
				continue
			}
			if msg.Error != nil {
				return nil, errors.New(msg.Error.Message)
			}
			return msg.Result, nil
		}
	}
	session := ""
	if target != "" {
		raw, err := send(1, "Target.attachToTarget", "", map[string]any{"targetId": target, "flatten": true})
		if err != nil {
			return err
		}
		var att struct {
			SessionID string `json:"sessionId"`
		}
		if err := json.Unmarshal(raw, &att); err != nil {
			return err
		}
		session = att.SessionID
	}
	raw, err := send(2, method, session, params)
	if err != nil {
		return err
	}
	return jsonUnmarshal(raw, out)
}

func findBrowser() string {
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(base, `Google\Chrome\Application\chrome.exe`),
				filepath.Join(base, `Microsoft\Edge\Application\msedge.exe`))
		}
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
	default:
		for _, n := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge"} {
			if p, err := exec.LookPath(n); err == nil {
				candidates = append(candidates, p)
			}
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}
