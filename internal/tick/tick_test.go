package tick

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/db/dbtest"
	"github.com/linkisgrim/auto-task-sheet/internal/heartbeat"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
)

func TestTick(t *testing.T) {
	ctx := context.Background()
	c, _ := config.Load("../../config/liberato-2027.yaml")
	s := dbtest.New(t)
	s.SyncConfig(ctx, c)
	s.Enqueue(ctx, []db.OutboxItem{{GincanaID: c.Gincana.ID, Channel: "telegram", Target: "-1", Kind: "alert", Payload: []byte(`{"text":"x"}`), DedupKey: "k"}}, time.Now())

	var mu sync.Mutex
	var pings []string
	hb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		pings = append(pings, r.URL.Path)
		mu.Unlock()
	}))
	defer hb.Close()
	sent := 0
	sender := notify.SenderFunc(func(context.Context, string, notify.Message, string) (string, error) { sent++; return "1", nil })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reminded := 0
	h := &Handler{Secret: "tick", Log: log, Heartbeat: heartbeat.New(hb.URL + "/hb"),
		Reminders:  func(context.Context) (int, error) { reminded++; return 2, nil },
		Dispatcher: &notify.Dispatcher{Store: s, Senders: map[string]notify.Sender{"telegram": sender}, Log: log, Now: time.Now}}
	srv := httptest.NewServer(h)
	defer srv.Close()

	call := func(secret string) (*http.Response, map[string]any) {
		req, _ := http.NewRequest("POST", srv.URL, nil)
		req.Header.Set(Header, secret)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var out map[string]any
		json.NewDecoder(r.Body).Decode(&out)
		return r, out
	}
	if r, _ := call("wrong"); r.StatusCode != 403 {
		t.Errorf("wrong secret: %d", r.StatusCode)
	}
	r, out := call("tick")
	if r.StatusCode != 200 || out["sent"] != float64(1) || sent != 1 || out["reminders"] != float64(2) || reminded != 1 {
		t.Fatalf("tick: %d %v", r.StatusCode, out)
	}
	// A failing reminder pass is reported but delivery still runs.
	h.Reminders = func(context.Context) (int, error) { return 0, errors.New("boom") }
	r, out = call("tick")
	if r.StatusCode != 200 || out["reminders_error"] != "boom" {
		t.Errorf("reminder failure: %d %v", r.StatusCode, out)
	}
	mu.Lock()
	if len(pings) != 2 || pings[0] != "/hb" || pings[1] != "/hb" {
		t.Errorf("heartbeat: %v", pings)
	}
	mu.Unlock()

	s.Close() // database down: the tick fails loudly
	r, out = call("tick")
	if r.StatusCode != 500 || !strings.Contains(out["error"].(string), "closed") {
		t.Errorf("db down: %d %v", r.StatusCode, out)
	}
	mu.Lock()
	if pings[len(pings)-1] != "/hb/fail" {
		t.Errorf("failure heartbeat: %v", pings)
	}
	mu.Unlock()

	h.Secret = ""
	if r, _ := call(""); r.StatusCode != 403 {
		t.Errorf("no secret configured: %d", r.StatusCode)
	}
}
