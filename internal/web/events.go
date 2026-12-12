package web

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Hub fans out task-change notifications from Postgres (LISTEN) to the
// panel's SSE streams. One database connection serves every browser.
type Hub struct {
	Pool      *pgxpool.Pool
	GincanaID string
	Log       *slog.Logger

	mu   sync.Mutex
	subs map[chan int64]struct{}
}

// Subscribe returns a channel of changed task IDs and a cancel function.
// Slow subscribers miss events rather than block others; the panel
// refreshes whole regions, so a missed event is caught by the next one.
func (h *Hub) Subscribe() (<-chan int64, func()) {
	ch := make(chan int64, 16)
	h.mu.Lock()
	if h.subs == nil {
		h.subs = map[chan int64]struct{}{}
	}
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

// Publish sends a task ID to every subscriber.
func (h *Hub) Publish(taskID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- taskID:
		default:
		}
	}
}

// Run listens until ctx ends, reconnecting with backoff if the connection drops.
func (h *Hub) Run(ctx context.Context) {
	wait := time.Second
	for ctx.Err() == nil {
		err := h.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		h.Log.Warn("event listener stopped; reconnecting", "err", err, "in", wait)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func (h *Hub) listen(ctx context.Context) error {
	pooled, err := h.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	// The connection is dedicated to LISTEN: take it out of the pool for good.
	conn := pooled.Hijack()
	defer conn.Close(context.Background())
	var channel string
	if err := conn.QueryRow(ctx, `SELECT 'ats_task_' || current_schema()`).Scan(&channel); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize()); err != nil {
		return err
	}
	prefix := h.GincanaID + ":"
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		id, ok := strings.CutPrefix(n.Payload, prefix)
		if !ok {
			continue
		}
		if v, err := strconv.ParseInt(id, 10, 64); err == nil {
			h.Publish(v)
		}
	}
}
