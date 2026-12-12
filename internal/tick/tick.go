// Package tick is the once-a-minute endpoint Cloud Scheduler calls: it drains
// the outbox (retries, notifications from the panel) and reports a heartbeat.
// Reminders and escalations hook in here as they're built.
package tick

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/heartbeat"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
)

// Header carries the shared secret.
const Header = "X-Tick-Secret"

// Handler runs one tick per request.
type Handler struct {
	Secret     string
	Dispatcher *notify.Dispatcher
	Heartbeat  *heartbeat.Pinger
	Log        *slog.Logger
	Timeout    time.Duration // default 50s, under Cloud Scheduler's deadline
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.Secret == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get(Header)), []byte(h.Secret)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	timeout := h.Timeout
	if timeout == 0 {
		timeout = 50 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), timeout)
	defer cancel()
	st, err := h.Dispatcher.Drain(ctx)
	out := map[string]any{"sent": st.Sent, "retried": st.Retried, "dead": st.Dead}
	if err != nil {
		h.Log.Error("tick drain", "err", err)
		h.Heartbeat.Failure(ctx, err.Error())
		out["error"] = err.Error()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(out)
		return
	}
	h.Heartbeat.Success(ctx)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
