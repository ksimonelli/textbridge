package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Minimal MCP server (JSON-RPC 2.0, newline-delimited over stdio).

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func schema(props map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required}
}

var tools = []tool{
	{"list_chats", "List recent text conversations (SMS/RCS) from Google Messages on this phone, newest first. Shows name, numbers, unread flag and a preview.",
		schema(map[string]any{"count": map[string]any{"type": "integer", "description": "How many chats, default 20, max 100"}})},
	{"find_chat", "Find conversations whose name or phone number contains the query (searches the 100 most recent chats).",
		schema(map[string]any{"query": map[string]any{"type": "string"}}, "query")},
	{"read_chat", "Read the most recent messages in one conversation, oldest first.",
		schema(map[string]any{
			"chat_id": map[string]any{"type": "string"},
			"count":   map[string]any{"type": "integer", "description": "How many messages, default 20"},
		}, "chat_id")},
	{"send_text", "Send a text from this phone through Google Messages (goes as RCS or SMS, same as typing it in the app). Only call after the user has approved the exact text and recipient. Give chat_id, or phone for a new chat.",
		schema(map[string]any{
			"chat_id": map[string]any{"type": "string"},
			"phone":   map[string]any{"type": "string", "description": "Phone number, used when there is no chat_id"},
			"text":    map[string]any{"type": "string"},
		}, "text")},
}

func serveMCP(ctx context.Context, b *bridge) {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 16<<20)
	out := json.NewEncoder(os.Stdout)
	reply := func(id json.RawMessage, result any) {
		_ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}
	for in.Scan() {
		var req rpcReq
		if json.Unmarshal(in.Bytes(), &req) != nil || req.ID == nil {
			continue // notifications need no reply
		}
		switch req.Method {
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			_ = json.Unmarshal(req.Params, &p)
			if p.ProtocolVersion == "" {
				p.ProtocolVersion = "2025-06-18"
			}
			reply(req.ID, map[string]any{
				"protocolVersion": p.ProtocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "textbridge", "version": version},
			})
		case "ping":
			reply(req.ID, map[string]any{})
		case "tools/list":
			reply(req.ID, map[string]any{"tools": tools})
		case "tools/call":
			var p struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			res, err := callTool(ctx, b, p.Name, p.Arguments)
			text := ""
			if err != nil {
				text = "error: " + err.Error()
			} else {
				data, _ := json.MarshalIndent(res, "", " ")
				text = string(data)
			}
			reply(req.ID, map[string]any{
				"content": []map[string]any{{"type": "text", "text": text}},
				"isError": err != nil,
			})
		default:
			_ = out.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID,
				"error": map[string]any{"code": -32601, "message": "method not found"}})
		}
	}
}

func callTool(ctx context.Context, b *bridge, name string, raw json.RawMessage) (any, error) {
	var a struct {
		Count  int64  `json:"count"`
		Query  string `json:"query"`
		ChatID string `json:"chat_id"`
		Phone  string `json:"phone"`
		Text   string `json:"text"`
	}
	_ = json.Unmarshal(raw, &a)
	// Google Messages allows one active web session; take it back in case
	// another browser or device claimed it since the last call.
	_ = b.cli.SetActiveSession(ctx)
	if a.Count <= 0 {
		a.Count = 20
	}
	if a.Count > 100 {
		a.Count = 100
	}
	switch name {
	case "list_chats":
		return b.chats(ctx, a.Count)
	case "find_chat":
		all, err := b.chats(ctx, 100)
		if err != nil {
			return nil, err
		}
		q := strings.ToLower(a.Query)
		qDigits := digits(a.Query)
		var hits []chat
		for _, c := range all {
			match := strings.Contains(strings.ToLower(c.Name), q)
			for _, n := range c.Numbers {
				if qDigits != "" && strings.Contains(digits(n), qDigits) {
					match = true
				}
			}
			if match {
				hits = append(hits, c)
			}
		}
		return hits, nil
	case "read_chat":
		return b.read(ctx, a.ChatID, a.Count)
	case "send_text":
		if strings.TrimSpace(a.Text) == "" {
			return nil, fmt.Errorf("text is empty")
		}
		id := a.ChatID
		if id == "" {
			if a.Phone == "" {
				return nil, fmt.Errorf("give chat_id or phone")
			}
			var err error
			if id, err = b.chatForNumber(ctx, a.Phone); err != nil {
				return nil, err
			}
		}
		return b.send(ctx, id, a.Text)
	}
	return nil, fmt.Errorf("unknown tool %q", name)
}

func digits(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}
