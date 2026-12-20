// textbridge links to Google Messages as a web device and lets Claude
// list, read and send SMS/RCS texts from this phone.
//
// Usage:
//
//	textbridge pair            link using cookies in ~/.textbridge/cookies.json
//	textbridge chats [n]       list recent conversations
//	textbridge read ID [n]     show the last n messages in a conversation
//	textbridge send ID TEXT    send TEXT to a conversation
//	textbridge status          JSON health check (linked, connected, can_read)
//	textbridge unlink          remove this device from Google Messages
//	textbridge mcp             run as an MCP server on stdin/stdout
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"go.mau.fi/util/exhttp"

	"go.mau.fi/mautrix-gmessages/pkg/libgm"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/events"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/gmproto"
)

const version = "0.2.1"

var (
	dataDir     = filepath.Join(homeDir(), ".textbridge")
	sessionFile = filepath.Join(dataDir, "session.json")
	cookiesFile = filepath.Join(dataDir, "cookies.json")
	logFile     = filepath.Join(dataDir, "libgm.log")
)

type bridge struct {
	cli    *libgm.Client
	auth   *libgm.AuthData
	saveMu sync.Mutex
	ready  chan struct{}
	once   sync.Once
}

func logger() zerolog.Logger {
	f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return zerolog.Nop()
	}
	return zerolog.New(f).With().Timestamp().Logger().Level(zerolog.InfoLevel)
}

func (b *bridge) save() error {
	b.saveMu.Lock()
	defer b.saveMu.Unlock()
	data, err := json.Marshal(b.auth)
	if err != nil {
		return err
	}
	tmp := sessionFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, sessionFile)
}

func (b *bridge) handle(evt any) {
	switch e := evt.(type) {
	case *events.AuthTokenRefreshed:
		_ = b.save()
	case *events.ClientReady:
		b.once.Do(func() { close(b.ready) })
	case *events.GaiaLoggedOut, *gmproto.RevokePairData:
		if b.auth.PairingID == uuid.Nil {
			return // still linking, so there is nothing to unlink yet
		}
		fmt.Fprintln(os.Stderr, "textbridge: Google Messages unlinked this device; run `textbridge pair` again")
	case *events.ListenFatalError:
		fmt.Fprintln(os.Stderr, "textbridge: connection error:", e.Error)
	}
}

func newBridge(auth *libgm.AuthData) *bridge {
	b := &bridge{auth: auth, ready: make(chan struct{})}
	b.cli = libgm.NewClient(auth, nil, logger(), exhttp.ClientSettings{}.WithGlobalTimeout(60*time.Second))
	b.cli.SetEventHandler(b.handle)
	return b
}

func connect(ctx context.Context) (*bridge, error) {
	data, err := os.ReadFile(sessionFile)
	if err != nil {
		return nil, errors.New("not linked yet; run `textbridge pair` first")
	}
	auth := libgm.NewAuthData()
	if err := json.Unmarshal(data, auth); err != nil {
		return nil, fmt.Errorf("bad session file: %w", err)
	}
	b := newBridge(auth)
	if err := b.cli.Connect(ctx); err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	_ = b.save()
	select {
	case <-b.ready:
	case <-time.After(15 * time.Second):
	}
	return b, nil
}

func pair(ctx context.Context) error {
	if _, err := os.Stat(cookiesFile); err != nil {
		if err := browserCookies(); err != nil {
			return err
		}
	}
	raw, err := os.ReadFile(cookiesFile)
	if err != nil {
		return err
	}
	cookies, err := parseCookies(raw)
	if err != nil {
		return err
	}
	auth := libgm.NewAuthData()
	auth.SetCookies(cookies)
	b := newBridge(auth)
	if err := b.cli.FetchConfig(ctx); err != nil {
		return fmt.Errorf("Google did not accept the cookies: %w", err)
	}
	fmt.Println("  Asking your phone to link...")
	fmt.Println()
	defer stopBrowser()
	stopReminder := make(chan struct{})
	reminding := false
	err = pairGoogle(ctx, b.cli, func(emoji string) {
		showPage(pageEmoji(emoji))
		reminding = true
		go emojiReminder(emoji, stopReminder)
		fmt.Println("Step 2 of 2: Confirm on your phone")
		fmt.Println("  Google Messages will ask you to pick an emoji. Tap this one:")
		fmt.Println()
		fmt.Println("        " + emoji)
		fmt.Println()
		showEmoji(emoji)
		_ = os.WriteFile(filepath.Join(dataDir, "emoji.txt"), []byte(emoji+"\n"), 0600)
	})
	if reminding {
		close(stopReminder)
	}
	if _, lerr := exec.LookPath("termux-notification-remove"); lerr == nil {
		runQuick("termux-notification-remove", "textbridge-pair")
	}
	if err != nil {
		// Make the next attempt sign in again instead of reusing this login.
		_ = os.Remove(cookiesFile)
		showPage(pageFailed(err.Error()))
		return fmt.Errorf("pairing failed: %w", err)
	}
	showPage(pageDone())
	if err := b.save(); err != nil {
		return err
	}
	_ = os.Remove(cookiesFile + ".used")
	_ = os.Rename(cookiesFile, cookiesFile+".used")
	if runtime.GOOS == "android" {
		time.Sleep(3 * time.Second)
		closeSigninTab()
		_ = exec.Command("am", "start", "-n", "com.termux/.app.TermuxActivity").Run()
	}
	fmt.Println("  Done! Google Messages is linked.")
	fmt.Println()
	fmt.Println("Try it: textbridge chats")
	fmt.Println("Or ask your AI agent: \"what are my latest texts?\"")
	return nil
}

// status prints a JSON health report for agents verifying setup. It never
// prints secrets.
func status(ctx context.Context) {
	st := map[string]any{"version": version, "data_dir": dataDir, "linked": false, "connected": false}
	if _, err := os.Stat(sessionFile); err == nil {
		st["linked"] = true
		cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		if b, err := connect(cctx); err != nil {
			st["error"] = err.Error()
		} else {
			st["connected"] = b.cli.IsConnected()
			if chats, err := b.chats(cctx, 1); err != nil {
				st["error"] = err.Error()
			} else {
				st["can_read"] = len(chats) > 0
			}
			b.cli.Disconnect()
		}
	} else {
		st["next_step"] = "run: textbridge pair"
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(st)
}

// unlink removes this device from Google Messages and deletes the local session.
func unlink(ctx context.Context) error {
	data, err := os.ReadFile(sessionFile)
	if err != nil {
		return errors.New("not linked")
	}
	auth := libgm.NewAuthData()
	if err := json.Unmarshal(data, auth); err != nil {
		return err
	}
	b := newBridge(auth)
	if err := b.cli.UnpairGaia(ctx); err != nil {
		return fmt.Errorf("unlink: %w", err)
	}
	_ = os.Remove(sessionFile)
	_ = os.Remove(cookiesFile + ".used")
	fmt.Println("Unlinked and deleted the local session.")
	return nil
}

// parseCookies accepts {"NAME":"value"} or a Cookie-Editor style
// [{"name":...,"value":...}] export.
func parseCookies(raw []byte) (map[string]string, error) {
	flat := map[string]string{}
	if json.Unmarshal(raw, &flat) == nil && len(flat) > 0 {
		return flat, nil
	}
	var list []struct {
		Name   string `json:"name"`
		Value  string `json:"value"`
		Domain string `json:"domain"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("cookies file is not valid JSON: %w", err)
	}
	for _, c := range list {
		if c.Domain == "" || strings.HasSuffix(c.Domain, "google.com") {
			flat[c.Name] = c.Value
		}
	}
	if flat["SAPISID"] == "" {
		return nil, errors.New("cookies are missing SAPISID; export them from google.com while signed in")
	}
	return flat, nil
}

// ---- data shapes returned to Claude ----

type chat struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Numbers  []string `json:"numbers,omitempty"`
	Group    bool     `json:"group,omitempty"`
	Unread   bool     `json:"unread,omitempty"`
	Type     string   `json:"type"`
	LastTime string   `json:"last_time"`
	Preview  string   `json:"preview,omitempty"`
}

type message struct {
	Time   string `json:"time"`
	From   string `json:"from"`
	Text   string `json:"text"`
	Status string `json:"status,omitempty"`
}

func ts(micros int64) string {
	return time.UnixMicro(micros).Local().Format("Mon Jan 2 3:04 PM")
}

func toChat(c *gmproto.Conversation) chat {
	out := chat{
		ID: c.ConversationID, Name: c.Name, Group: c.IsGroupChat, Unread: c.Unread,
		Type: strings.TrimPrefix(c.Type.String(), "CONVERSATION_TYPE_"), LastTime: ts(c.LastMessageTimestamp),
	}
	for _, p := range c.Participants {
		if !p.IsMe && p.FormattedNumber != "" {
			out.Numbers = append(out.Numbers, p.FormattedNumber)
		}
	}
	if lm := c.LatestMessage; lm != nil {
		out.Preview = lm.DisplayContent
	}
	return out
}

func (b *bridge) chats(ctx context.Context, n int64) ([]chat, error) {
	resp, err := b.cli.ListConversations(ctx, &gmproto.ListConversationsRequest{
		Count: n, Folder: gmproto.ListConversationsRequest_INBOX,
	})
	if err != nil {
		return nil, err
	}
	var out []chat
	for _, c := range resp.Conversations {
		out = append(out, toChat(c))
	}
	return out, nil
}

func (b *bridge) read(ctx context.Context, convID string, n int64) ([]message, error) {
	conv, err := b.cli.GetConversation(ctx, convID)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, p := range conv.Participants {
		name := p.FullName
		if name == "" {
			name = p.FormattedNumber
		}
		if p.IsMe {
			name = "Me"
		}
		names[p.ID.GetParticipantID()] = name
	}
	resp, err := b.cli.FetchMessages(ctx, convID, n, nil)
	if err != nil {
		return nil, err
	}
	var out []message
	for _, m := range resp.Messages {
		var parts []string
		for _, info := range m.MessageInfo {
			switch d := info.Data.(type) {
			case *gmproto.MessageInfo_MessageContent:
				parts = append(parts, d.MessageContent.GetContent())
			case *gmproto.MessageInfo_MediaContent:
				parts = append(parts, "["+d.MediaContent.GetMimeType()+" attachment]")
			}
		}
		from := names[m.ParticipantID]
		if from == "" && m.SenderParticipant != nil {
			from = m.SenderParticipant.FullName
		}
		status := strings.TrimPrefix(m.GetMessageStatus().GetStatus().String(), "OUTGOING_")
		if from != "Me" {
			status = ""
		}
		out = append(out, message{Time: ts(m.Timestamp), From: from, Text: strings.Join(parts, " "), Status: status})
	}
	// The server returns newest first; show oldest first like a chat.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// chatForNumber finds or starts the conversation with a phone number.
func (b *bridge) chatForNumber(ctx context.Context, number string) (string, error) {
	resp, err := b.cli.GetOrCreateConversation(ctx, &gmproto.GetOrCreateConversationRequest{
		Numbers: []*gmproto.ContactNumber{{MysteriousInt: 2, Number: number, Number2: number}},
	})
	if err != nil {
		return "", err
	}
	if resp.GetConversation() == nil {
		return "", fmt.Errorf("could not open a chat with %s (%s)", number, resp.GetStatus())
	}
	return resp.Conversation.ConversationID, nil
}

func (b *bridge) send(ctx context.Context, convID, text string) (string, error) {
	conv, err := b.cli.GetConversation(ctx, convID)
	if err != nil {
		return "", err
	}
	tmp := fmt.Sprintf("tmp_%012d", time.Now().UnixNano()%1e12)
	req := &gmproto.SendMessageRequest{
		ConversationID: convID,
		MessagePayload: &gmproto.MessagePayload{
			TmpID:          tmp,
			TmpID2:         tmp,
			ConversationID: convID,
			ParticipantID:  conv.DefaultOutgoingID,
			MessageInfo: []*gmproto.MessageInfo{{
				Data: &gmproto.MessageInfo_MessageContent{MessageContent: &gmproto.MessageContent{Content: text}},
			}},
		},
		SIMPayload: conv.GetSimCard().GetSIMData().GetSIMPayload(),
		TmpID:      tmp,
	}
	resp, err := b.cli.SendMessage(ctx, req)
	if err != nil {
		return "", err
	}
	if resp.Status != gmproto.SendMessageResponse_SUCCESS {
		return "", fmt.Errorf("phone rejected the send: %s", resp.Status)
	}
	return "sent to " + conv.Name, nil
}

func main() {
	_ = os.MkdirAll(dataDir, 0700)
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: textbridge pair|status|chats|read|send|unlink|mcp|version")
		os.Exit(2)
	}
	ctx := context.Background()
	if os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	if os.Args[1] == "pair" {
		if err := pair(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	if os.Args[1] == "status" {
		status(ctx)
		return
	}
	if os.Args[1] == "unlink" {
		if err := unlink(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		return
	}
	b, err := connect(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	defer b.cli.Disconnect()
	if os.Args[1] == "mcp" {
		serveMCP(ctx, b)
		return
	}
	argN := func(i int, def int64) int64 {
		if len(os.Args) > i {
			if v, err := strconv.ParseInt(os.Args[i], 10, 64); err == nil {
				return v
			}
		}
		return def
	}
	var out any
	switch os.Args[1] {
	case "chats":
		out, err = b.chats(ctx, argN(2, 20))
	case "read":
		out, err = b.read(ctx, os.Args[2], argN(3, 20))
	case "send":
		if len(os.Args) < 4 {
			err = fmt.Errorf("usage: textbridge send CHAT_ID|+PHONE TEXT")
			break
		}
		id := os.Args[2]
		if strings.HasPrefix(id, "+") {
			id, err = b.chatForNumber(ctx, id)
		}
		if err == nil {
			out, err = b.send(ctx, id, strings.Join(os.Args[3:], " "))
		}
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}

func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "."
}

// showEmoji also posts the emoji as a phone notification when running in
// Termux, so it is visible from inside the Messages app.
func showEmoji(emoji string) {
	if _, err := exec.LookPath("termux-notification"); err == nil {
		runQuick("termux-notification", "--id", "textbridge-pair", "--priority", "high",
			"--title", "textbridge: tap "+emoji+" in Messages",
			"--content", "Google Messages is asking which emoji to confirm. Tap "+emoji+".")
	}
}

// runQuick runs an optional helper and gives up after 3 seconds. Termux:API
// commands can hang, and linking must not wait for them.
func runQuick(name string, args ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = time.Second
	_ = cmd.Run()
}
