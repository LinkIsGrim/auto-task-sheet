// Package heartbeat pings a dead-man service (healthchecks.io style) so an
// outside monitor notices when a run stops happening or starts failing.
//
// Convention: GET <url> on success, POST <url>/fail with a short body on
// failure. An empty URL disables pinging.
package heartbeat

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Pinger sends heartbeats.
type Pinger struct {
	URL    string
	Client *http.Client
}

// New returns a Pinger with a short timeout: a slow monitor must never slow
// down the poller.
func New(url string) *Pinger {
	return &Pinger{URL: strings.TrimRight(url, "/"), Client: &http.Client{Timeout: 10 * time.Second}}
}

// Success reports a successful run.
func (p *Pinger) Success(ctx context.Context) error {
	if p == nil || p.URL == "" {
		return nil
	}
	return p.do(ctx, http.MethodGet, p.URL, "")
}

// Failure reports a failed run with a short description.
func (p *Pinger) Failure(ctx context.Context, msg string) error {
	if p == nil || p.URL == "" {
		return nil
	}
	if len(msg) > 10_000 {
		msg = msg[:10_000]
	}
	return p.do(ctx, http.MethodPost, p.URL+"/fail", msg)
}

func (p *Pinger) do(ctx context.Context, method, url, body string) error {
	req, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		return err
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return fmt.Errorf("heartbeat: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("heartbeat: HTTP %d", resp.StatusCode)
	}
	return nil
}
