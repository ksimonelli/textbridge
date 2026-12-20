package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"go.mau.fi/mautrix-gmessages/pkg/libgm"
	"go.mau.fi/mautrix-gmessages/pkg/libgm/events"
)

// pairGoogle runs Google account pairing. Google sometimes asks for a browser
// check (BotGuard) first. Only then does textbridge run that check in the
// sign-in tab and repeat the request with the result.
func pairGoogle(ctx context.Context, c *libgm.Client, showEmoji func(string)) error {
	emoji, ps, err := c.StartGaiaPairing(ctx, ctx, nil)
	if errors.Is(err, events.ErrAttestationRequired) {
		fmt.Println("  Google asked for a browser check. Running it in the sign-in tab...")
		fmt.Println()
		token, terr := browserCheck()
		if terr != nil {
			return fmt.Errorf("Google's browser check did not finish: %w", terr)
		}
		token.Token.IsRetry = 1
		emoji, ps, err = c.StartGaiaPairing(ctx, ctx, token)
	}
	if err != nil {
		return err
	}
	showEmoji(emoji)
	if _, err = c.FinishGaiaPairing(ctx, ps); err != nil {
		return err
	}
	// The link is already valid here, so a failed first connection must not
	// stop the session from being saved.
	if err := c.Reconnect(context.Background()); err != nil {
		fmt.Println("  Linked, but the first connection failed:", err)
	}
	return nil
}

// browserCheck runs libgm's BotGuard script in the signed-in
// messages.google.com tab.
func browserCheck() (*libgm.BotGuardToken, error) {
	signinTab.Lock()
	sess := cdpSession{port: signinTab.port, target: signinTab.targetID}
	signinTab.Unlock()
	if sess.target == "" {
		return nil, errors.New("the sign-in tab is closed")
	}
	var res struct {
		Result struct {
			Value struct {
				Token string `json:"botguard_token"`
			} `json:"value"`
		} `json:"result"`
		ExceptionDetails json.RawMessage `json:"exceptionDetails"`
	}
	err := sess.call("Runtime.evaluate", map[string]any{
		"expression":    libgm.BotGuardExtractJS,
		"awaitPromise":  true,
		"returnByValue": true,
	}, &res)
	if err != nil {
		return nil, err
	}
	if len(res.ExceptionDetails) > 0 {
		return nil, errors.New("the check script failed in the browser")
	}
	token, err := libgm.ParseBotGuardToken(res.Result.Value.Token)
	if err != nil {
		return nil, err
	}
	if token == nil {
		return nil, errors.New("the browser returned no result")
	}
	return token, nil
}
