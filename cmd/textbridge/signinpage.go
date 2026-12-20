package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// signinTab is the browser tab used for sign-in. After sign-in textbridge
// replaces its contents with simple status pages, so the user never sees
// the raw messages.google.com/web/config response.
var signinTab struct {
	sync.Mutex
	port     string
	targetID string
}

// findConfigTab looks for the tab that reached messages.google.com/web/config.
func findConfigTab(port string) string {
	var res struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
			URL      string `json:"url"`
		} `json:"targetInfos"`
	}
	if cdpCall(port, "Target.getTargets", nil, &res) != nil {
		return ""
	}
	for _, t := range res.TargetInfos {
		if t.Type == "page" && strings.HasPrefix(t.URL, "https://messages.google.com/web/config") {
			return t.TargetID
		}
	}
	return ""
}

// showPage replaces the sign-in tab's document with one of the status pages.
func showPage(body string) {
	signinTab.Lock()
	defer signinTab.Unlock()
	if signinTab.targetID == "" {
		return
	}
	var frame struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	sess := cdpSession{port: signinTab.port, target: signinTab.targetID}
	if sess.call("Page.getFrameTree", nil, &frame) != nil {
		return
	}
	_ = sess.call("Page.setDocumentContent", map[string]any{
		"frameId": frame.FrameTree.Frame.ID,
		"html":    pageHTML(body),
	}, nil)
}

func closeSigninTab() {
	signinTab.Lock()
	defer signinTab.Unlock()
	if signinTab.targetID != "" {
		_ = cdpCall(signinTab.port, "Target.closeTarget", map[string]any{"targetId": signinTab.targetID}, nil)
		signinTab.targetID = ""
	}
}

func pageHTML(body string) string {
	return `<!DOCTYPE html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="color-scheme" content="light dark"><title>textbridge</title><style>
:root{--bg:#f6f8fc;--card:#fff;--text:#1f1f1f;--muted:#5e5e5e;--line:#e3e6ea;--accent:#0b57d0;
--accent-soft:#e8f0fe;--ok:#137333;--ok-soft:#e6f4ea;--bad:#b3261e;--bad-soft:#fce8e6}
@media (prefers-color-scheme:dark){:root{--bg:#0f1114;--card:#1b1d21;--text:#e8eaed;--muted:#a8abb0;
--line:#2c2f34;--accent:#a8c7fa;--accent-soft:#1f2a3d;--ok:#81c995;--ok-soft:#1c2b22;--bad:#f2b8b5;--bad-soft:#3a1f1e}}
*{box-sizing:border-box}html,body{height:100%}
body{margin:0;background:var(--bg);color:var(--text);font:16px/1.5 "Google Sans Text","Google Sans",Roboto,system-ui,-apple-system,"Segoe UI",sans-serif;
display:flex;align-items:center;justify-content:center;padding:24px;-webkit-font-smoothing:antialiased}
.card{width:100%;max-width:440px;background:var(--card);border-radius:28px;padding:36px 28px 32px;text-align:center;
box-shadow:0 1px 2px rgba(0,0,0,.06),0 8px 28px rgba(0,0,0,.06);animation:in .35s ease-out}
@keyframes in{from{opacity:0;transform:translateY(8px)}to{opacity:1;transform:none}}
.brand{display:flex;align-items:center;justify-content:center;gap:10px;font-weight:500;font-size:17px;letter-spacing:.2px;margin-bottom:28px}
.brand svg{width:30px;height:30px}
.steps{display:flex;gap:8px;justify-content:center;margin:0 0 28px}
.steps span{height:4px;width:44px;border-radius:2px;background:var(--line)}.steps .on{background:var(--accent)}
h1{font-size:26px;line-height:1.25;font-weight:400;margin:0 0 10px;letter-spacing:-.2px}
p{margin:0 auto 8px;color:var(--muted);max-width:340px}
.halo{width:168px;height:168px;margin:26px auto 22px;border-radius:50%;background:var(--accent-soft);
display:flex;align-items:center;justify-content:center;font-size:96px;line-height:1;animation:pulse 2.4s ease-in-out infinite}
@keyframes pulse{0%,100%{box-shadow:0 0 0 0 rgba(11,87,208,.18)}50%{box-shadow:0 0 0 14px rgba(11,87,208,0)}}
.btn{display:inline-flex;align-items:center;gap:8px;margin-top:18px;padding:12px 26px;border:0;border-radius:999px;
background:var(--accent);color:var(--card);font:500 15px/1 inherit;font-family:inherit;cursor:pointer;text-decoration:none}
.btn:active{transform:scale(.98)}
.wait{margin-top:18px;font-size:14px;color:var(--muted)}
.dots::after{content:"";animation:d 1.4s steps(4) infinite}@keyframes d{0%{content:""}25%{content:"."}50%{content:".."}75%{content:"..."}}
.spin{width:44px;height:44px;margin:8px auto 22px;border-radius:50%;border:4px solid var(--accent-soft);border-top-color:var(--accent);animation:r .9s linear infinite}
@keyframes r{to{transform:rotate(360deg)}}
.badge{width:76px;height:76px;margin:4px auto 20px;border-radius:50%;display:flex;align-items:center;justify-content:center}
.badge.ok{background:var(--ok-soft);color:var(--ok)}.badge.bad{background:var(--bad-soft);color:var(--bad)}
.badge svg{width:40px;height:40px}
.check{stroke-dasharray:30;stroke-dashoffset:30;animation:draw .5s .15s ease-out forwards}@keyframes draw{to{stroke-dashoffset:0}}
.foot{margin-top:26px;font-size:12.5px;color:var(--muted);opacity:.8}
</style></head><body><main class="card"><div class="brand"><svg viewBox="0 0 32 32" aria-hidden="true">
<defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#4285f4"/><stop offset="1" stop-color="#1ea362"/></linearGradient></defs>
<path fill="url(#g)" d="M6 4h20a4 4 0 0 1 4 4v12a4 4 0 0 1-4 4H13l-6 5v-5H6a4 4 0 0 1-4-4V8a4 4 0 0 1 4-4z"/>
<path d="M8 17c2.5-4 13.5-4 16 0M11 13.6v3.6M16 12.6v4.6M21 13.6v3.6" stroke="#fff" stroke-width="2" stroke-linecap="round" fill="none"/>
</svg>textbridge</div>` + body + `</main></body></html>`
}

func steps(n int) string {
	if n >= 2 {
		return `<div class="steps"><span class="on"></span><span class="on"></span></div>`
	}
	return `<div class="steps"><span class="on"></span><span></span></div>`
}

func pageWorking() string {
	return steps(1) + `<div class="spin"></div><h1>Signed in</h1><p>Connecting to your phone. This takes a few seconds.</p>`
}

func pageEmoji(emoji string) string {
	e := html.EscapeString(emoji)
	if runtime.GOOS == "android" {
		return steps(2) + fmt.Sprintf(`<h1>Tap this emoji in Messages</h1>
<p>Google Messages will show a few emoji. Pick the one that matches.</p>
<div class="halo">%s</div>
<button class="btn" onclick="window.textbridgeOpenMessages&&textbridgeOpenMessages('')">Open Google Messages</button>
<div class="wait">Waiting for your tap<span class="dots"></span></div>`, e)
	}
	return steps(2) + fmt.Sprintf(`<h1>Tap this emoji on your phone</h1>
<p>Open Google Messages on your phone. It will show a few emoji. Pick the one that matches.</p>
<div class="halo">%s</div>
<div class="wait">Waiting for your tap<span class="dots"></span></div>`, e)
}

func pageDone() string {
	return steps(2) + `<div class="badge ok"><svg viewBox="0 0 24 24"><path class="check" d="M5 12.5l4.5 4.5L19 7.5" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/></svg></div>
<h1>You're all set</h1><p>Google Messages is linked. Your AI agent can now read and send your texts.</p>
<div class="foot">You can close this tab.</div>`
}

func pageFailed(msg string) string {
	return `<div class="badge bad"><svg viewBox="0 0 24 24"><path d="M12 7v6M12 16.5v.5" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round"/></svg></div>
<h1>That didn't work</h1><p>` + html.EscapeString(msg) + `</p><div class="foot">Run textbridge pair to try again.</div>`
}

// emojiReminder shows the emoji as a toast on top of whatever app is open
// (Termux:API), every few seconds until stop is closed.
func emojiReminder(emoji string, stop <-chan struct{}) {
	if runtime.GOOS != "android" {
		return
	}
	if _, err := exec.LookPath("termux-toast"); err != nil {
		return
	}
	for {
		_ = exec.Command("termux-toast", "-g", "bottom", "-b", "#1a73e8", "-c", "white",
			"textbridge: tap "+emoji+" in Google Messages").Run()
		select {
		case <-stop:
			return
		case <-time.After(3 * time.Second):
		}
	}
}

// cdpSession talks to one tab through a flattened DevTools session.
type cdpSession struct {
	port, target string
}

func (s cdpSession) call(method string, params any, out any) error {
	return cdpCallSession(s.port, s.target, method, params, out)
}

func jsonUnmarshal(raw json.RawMessage, out any) error {
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

const signinURL = "https://accounts.google.com/AccountChooser?continue=https://messages.google.com/web/config"

// openSigninTab opens the Google sign-in page in a new tab and keeps a
// DevTools connection to it. When the sign-in lands on the raw
// messages.google.com/web/config response, the body is swapped for a
// friendly status page before Chrome draws it. Response headers (including
// the Set-Cookie headers that carry the Messages login) pass through.
func openSigninTab(port string) error {
	ver, err := debuggerURL(port)
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, _, err := websocket.Dial(ctx, ver, nil)
	if err != nil {
		return err
	}
	conn.SetReadLimit(32 << 20)
	var (
		mu      sync.Mutex
		nextID  = 0
		waiters = map[int]chan json.RawMessage{}
	)
	send := func(method, session string, params any) json.RawMessage {
		mu.Lock()
		nextID++
		id := nextID
		ch := make(chan json.RawMessage, 1)
		waiters[id] = ch
		mu.Unlock()
		req := map[string]any{"id": id, "method": method, "params": params}
		if session != "" {
			req["sessionId"] = session
		}
		if wsjson.Write(ctx, conn, req) != nil {
			return nil
		}
		select {
		case r := <-ch:
			return r
		case <-time.After(10 * time.Second):
			return nil
		}
	}
	go func() {
		defer conn.CloseNow()
		for {
			var msg struct {
				ID        int             `json:"id"`
				Method    string          `json:"method"`
				SessionID string          `json:"sessionId"`
				Result    json.RawMessage `json:"result"`
				Params    json.RawMessage `json:"params"`
			}
			if wsjson.Read(ctx, conn, &msg) != nil {
				return
			}
			if msg.ID != 0 {
				mu.Lock()
				if ch, ok := waiters[msg.ID]; ok {
					ch <- msg.Result
					delete(waiters, msg.ID)
				}
				mu.Unlock()
				continue
			}
			if msg.Method == "Runtime.bindingCalled" {
				go openMessagesApp()
			}
			if msg.Method == "Fetch.requestPaused" {
				go swapConfigResponse(send, msg.SessionID, msg.Params)
			}
		}
	}()

	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := jsonUnmarshal(send("Target.createTarget", "", map[string]any{"url": "about:blank"}), &created); err != nil || created.TargetID == "" {
		return errors.New("could not open a browser tab")
	}
	var att struct {
		SessionID string `json:"sessionId"`
	}
	if err := jsonUnmarshal(send("Target.attachToTarget", "", map[string]any{"targetId": created.TargetID, "flatten": true}), &att); err != nil || att.SessionID == "" {
		return errors.New("could not attach to the browser tab")
	}
	signinTab.Lock()
	signinTab.port, signinTab.targetID = port, created.TargetID
	signinTab.Unlock()
	send("Runtime.enable", att.SessionID, map[string]any{})
	send("Runtime.addBinding", att.SessionID, map[string]any{"name": "textbridgeOpenMessages"})
	send("Fetch.enable", att.SessionID, map[string]any{"patterns": []map[string]any{{
		"urlPattern": "https://messages.google.com/web/config*", "requestStage": "Response",
		// The browser check fetches this URL too and needs the real reply.
		"resourceType": "Document",
	}}})
	// A Messages login left over from an earlier link would look like a
	// finished sign-in, so clear it and wait for a new one.
	for _, name := range []string{"OSID", "__Secure-OSID"} {
		send("Network.deleteCookies", att.SessionID, map[string]any{"name": name, "url": "https://messages.google.com/"})
	}
	send("Page.navigate", att.SessionID, map[string]any{"url": signinURL})
	return nil
}

func swapConfigResponse(send func(string, string, any) json.RawMessage, session string, raw json.RawMessage) {
	var p struct {
		RequestID       string `json:"requestId"`
		ResponseStatus  int    `json:"responseStatusCode"`
		ResponseHeaders []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"responseHeaders"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	if p.ResponseStatus >= 300 && p.ResponseStatus < 400 {
		send("Fetch.continueResponse", session, map[string]any{"requestId": p.RequestID})
		return
	}
	headers := []map[string]string{{"name": "Content-Type", "value": "text/html; charset=utf-8"}}
	for _, h := range p.ResponseHeaders {
		switch strings.ToLower(h.Name) {
		case "content-type", "content-length", "content-encoding", "content-security-policy",
			"x-content-type-options", "transfer-encoding":
			continue
		}
		headers = append(headers, map[string]string{"name": h.Name, "value": h.Value})
	}
	send("Fetch.fulfillRequest", session, map[string]any{
		"requestId":       p.RequestID,
		"responseCode":    200,
		"responseHeaders": headers,
		"body":            base64.StdEncoding.EncodeToString([]byte(pageHTML(pageWorking()))),
	})
}

func debuggerURL(port string) (string, error) {
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/json/version")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var ver struct {
		WS string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&ver); err != nil || ver.WS == "" {
		return "", errors.New("no debugger url")
	}
	return ver.WS, nil
}

// openMessagesApp brings Google Messages to the front (Android only).
func openMessagesApp() {
	if runtime.GOOS != "android" {
		return
	}
	// adb's shell user may start activities from the background; Termux may not.
	adbShell("am start -p com.google.android.apps.messaging -a android.intent.action.MAIN -c android.intent.category.LAUNCHER")
}
