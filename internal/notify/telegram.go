// Package notify delivers notifications: channel clients (Telegram, later
// FCM), message templates, and the outbox dispatcher.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Message is what the outbox stores as payload.
type Message struct {
	Text string `json:"text"`
	// ReplyToTask asks the sender to reply to the first message sent about
	// the same task to the same target, so a task's history stays threaded.
	ReplyToTask bool `json:"reply_to_task,omitempty"`
}

// SendError is a delivery failure with enough detail to decide what to do.
type SendError struct {
	Permanent  bool          // retrying won't help (chat not found, bot blocked)
	RetryAfter time.Duration // the server asked us to wait this long
	Err        error
}

func (e *SendError) Error() string { return e.Err.Error() }
func (e *SendError) Unwrap() error { return e.Err }

// Telegram sends messages through the Bot API.
type Telegram struct {
	Token   string
	BaseURL string // default https://api.telegram.org
	Client  *http.Client
}

// NewTelegram returns a client with a sane timeout.
func NewTelegram(token string) *Telegram {
	return &Telegram{Token: token, BaseURL: "https://api.telegram.org", Client: &http.Client{Timeout: 15 * time.Second}}
}

// MaxMessageLen is Telegram's limit for a message's text.
const MaxMessageLen = 4096

type tgResponse struct {
	OK          bool   `json:"ok"`
	ErrorCode   int    `json:"error_code"`
	Description string `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
	Result struct {
		MessageID int64 `json:"message_id"`
	} `json:"result"`
}

// Send posts an HTML-formatted message to a chat, optionally as a reply.
// It returns the new message's ID.
func (t *Telegram) Send(ctx context.Context, chatID string, text string, replyTo string) (string, error) {
	body := map[string]any{
		"chat_id":              chatID,
		"text":                 Truncate(text, MaxMessageLen),
		"parse_mode":           "HTML",
		"link_preview_options": map[string]any{"is_disabled": true},
	}
	if replyTo != "" {
		id, err := strconv.ParseInt(replyTo, 10, 64)
		if err == nil {
			body["reply_parameters"] = map[string]any{"message_id": id, "allow_sending_without_reply": true}
		}
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.BaseURL+"/bot"+t.Token+"/sendMessage", bytes.NewReader(b))
	if err != nil {
		return "", &SendError{Permanent: true, Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.Client.Do(req)
	if err != nil {
		// Network errors are worth retrying. Never include the URL: it has the token.
		return "", &SendError{Err: fmt.Errorf("telegram: %w", redact(err, t.Token))}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var r tgResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", &SendError{Err: fmt.Errorf("telegram: HTTP %d, unreadable response", resp.StatusCode)}
	}
	if r.OK {
		return strconv.FormatInt(r.Result.MessageID, 10), nil
	}
	se := &SendError{Err: fmt.Errorf("telegram %d: %s", r.ErrorCode, r.Description)}
	switch {
	case r.ErrorCode == http.StatusTooManyRequests:
		se.RetryAfter = time.Duration(r.Parameters.RetryAfter) * time.Second
	case r.ErrorCode >= 500:
		// transient
	case r.ErrorCode == http.StatusBadRequest, r.ErrorCode == http.StatusForbidden, r.ErrorCode == http.StatusNotFound, r.ErrorCode == http.StatusUnauthorized:
		se.Permanent = true
	}
	return "", se
}

// redact removes the bot token from an error message.
func redact(err error, token string) error {
	if token == "" {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), token, "<token>"))
}

// Truncate cuts s to at most n runes, ending with an ellipsis if cut.
func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
