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
	defer os.RemoveAll(profile)
	url := "https://accounts.google.com/AccountChooser?continue=https://messages.google.com/web/config"
	cmd := exec.Command(bin,
		"--remote-debugging-port="+debugPort,
		"--user-data-dir="+profile,
		"--no-first-run", "--no-default-browser-check",
		"--disable-features=EnableBoundSessionCredentials,DeviceBoundSessionCredentials",
		url)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not start browser: %w", err)
	}
	defer func() { _ = cmd.Process.Kill() }()
	fmt.Println("A browser window opened. Sign in to the Google account your phone's Messages uses.")
	fmt.Println("Waiting for sign-in (up to 5 minutes)...")

	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		time.Sleep(3 * time.Second)
		if ok, err := saveIfSignedIn(debugPort); ok || err != nil {
			if ok {
				fmt.Println("Signed in. Closing the browser.")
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

// closeConfigTabs closes the raw messages.google.com/web/config page so the
// user only ever sees the normal Google sign-in.
func closeConfigTabs(port string) {
	var res struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			URL      string `json:"url"`
		} `json:"targetInfos"`
	}
	if cdpCall(port, "Target.getTargets", nil, &res) != nil {
		return
	}
	for _, t := range res.TargetInfos {
		if strings.HasPrefix(t.URL, "https://messages.google.com/web/config") ||
			strings.HasPrefix(t.URL, "https://accounts.google.com/") {
			_ = cdpCall(port, "Target.closeTarget", map[string]any{"targetId": t.TargetID}, nil)
		}
	}
}

// cdpCall sends one DevTools protocol command to the browser and decodes
// its result into out.
func cdpCall(port, method string, params any, out any) error {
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
	// Chrome refuses DevTools websockets that carry an Origin header;
	// coder/websocket sends none by default.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, ver.WS, nil)
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(32 << 20)
	req := map[string]any{"id": 1, "method": method}
	if params != nil {
		req["params"] = params
	}
	if err := wsjson.Write(ctx, conn, req); err != nil {
		return err
	}
	for {
		var msg struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := wsjson.Read(ctx, conn, &msg); err != nil {
			return err
		}
		if msg.ID != 1 {
			continue
		}
		if msg.Error != nil {
			return errors.New(msg.Error.Message)
		}
		if out != nil {
			return json.Unmarshal(msg.Result, out)
		}
		return nil
	}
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
