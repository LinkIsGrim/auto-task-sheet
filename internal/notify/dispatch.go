package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/db"
)

// Channel names.
const (
	ChannelTelegram = "telegram"
	ChannelLog      = "log" // dry runs
)

// Outbox kinds.
const (
	OutboxTask  = "task"  // anything about a task; the first one is replied to
	OutboxAlert = "alert" // operational alerts for the admin chat
)

// Sender delivers one message to one target on one channel.
type Sender interface {
	Send(ctx context.Context, target string, msg Message, replyTo string) (externalID string, err error)
}

// SenderFunc adapts a function to Sender.
type SenderFunc func(ctx context.Context, target string, msg Message, replyTo string) (string, error)

// Send implements Sender.
func (f SenderFunc) Send(ctx context.Context, target string, msg Message, replyTo string) (string, error) {
	return f(ctx, target, msg, replyTo)
}

// LogSender "delivers" by logging, for dry runs.
func LogSender(log *slog.Logger) Sender {
	var mu sync.Mutex
	var n int64
	return SenderFunc(func(_ context.Context, target string, msg Message, replyTo string) (string, error) {
		mu.Lock()
		n++
		id := n
		mu.Unlock()
		log.Info("dry-run message", "target", target, "reply_to", replyTo, "text", msg.Text, "buttons", len(msg.Buttons))
		return "dry-" + strconv.FormatInt(id, 10), nil
	})
}

// Dispatcher drains the outbox.
type Dispatcher struct {
	Store   *db.Store
	Senders map[string]Sender
	Log     *slog.Logger
	Now     func() time.Time

	// AdminTarget receives an alert when a notification is given up on.
	AdminChannel, AdminTarget string

	Lease       time.Duration // how long a claimed row is hidden from other dispatchers
	MaxAttempts int
	Batch       int
	SendTimeout time.Duration
}

// Defaults for zero-valued dispatcher fields.
const (
	DefaultLease       = 2 * time.Minute
	DefaultMaxAttempts = 8
	DefaultBatch       = 50
	DefaultSendTimeout = 20 * time.Second
)

// Backoff returns how long to wait before attempt n+1 after n failures:
// 10s, 20s, 40s, … capped at 10 minutes.
func Backoff(attempts int) time.Duration {
	d := 10 * time.Second
	for i := 1; i < attempts && d < 10*time.Minute; i++ {
		d *= 2
	}
	return min(d, 10*time.Minute)
}

// DrainStats summarizes a drain.
type DrainStats struct {
	Sent, Retried, Dead int
}

// Drain sends due notifications until none are left or ctx is done. Every
// row is either sent, rescheduled or marked dead; one failing chat never
// blocks the others.
func (d *Dispatcher) Drain(ctx context.Context) (DrainStats, error) {
	var st DrainStats
	lease, maxAttempts, batch, timeout := d.Lease, d.MaxAttempts, d.Batch, d.SendTimeout
	if lease == 0 {
		lease = DefaultLease
	}
	if maxAttempts == 0 {
		maxAttempts = DefaultMaxAttempts
	}
	if batch == 0 {
		batch = DefaultBatch
	}
	if timeout == 0 {
		timeout = DefaultSendTimeout
	}
	for ctx.Err() == nil {
		items, err := d.Store.ClaimDue(ctx, d.Now(), lease, batch)
		if err != nil {
			return st, err
		}
		if len(items) == 0 {
			return st, nil
		}
		for _, it := range items {
			if ctx.Err() != nil {
				return st, ctx.Err() // unsent rows come back after the lease
			}
			d.deliver(ctx, it, maxAttempts, timeout, &st)
		}
	}
	return st, ctx.Err()
}

func (d *Dispatcher) deliver(ctx context.Context, it db.OutboxItem, maxAttempts int, timeout time.Duration, st *DrainStats) {
	log := d.Log.With("outbox_id", it.ID, "channel", it.Channel, "target", it.Target, "kind", it.Kind, "attempt", it.Attempts)
	var msg Message
	if err := json.Unmarshal(it.Payload, &msg); err != nil {
		d.giveUp(ctx, it, fmt.Errorf("bad payload: %w", err), st, log)
		return
	}
	sender, ok := d.Senders[it.Channel]
	if !ok {
		d.giveUp(ctx, it, fmt.Errorf("no sender for channel %q", it.Channel), st, log)
		return
	}
	replyTo := ""
	if msg.ReplyToTask && it.TaskID != nil {
		id, err := d.Store.SentExternalID(ctx, *it.TaskID, it.Channel, it.Target, OutboxTask)
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			log.Warn("lookup reply target", "err", err)
		}
		replyTo = id
	}

	sendCtx, cancel := context.WithTimeout(ctx, timeout)
	extID, err := sender.Send(sendCtx, it.Target, msg, replyTo)
	cancel()
	if err == nil {
		if err := d.Store.MarkSent(ctx, it.ID, extID, d.Now()); err != nil {
			log.Error("mark sent", "err", err)
		}
		st.Sent++
		return
	}

	var se *SendError
	permanent := errors.As(err, &se) && se.Permanent
	if permanent || it.Attempts >= maxAttempts {
		d.giveUp(ctx, it, err, st, log)
		return
	}
	wait := Backoff(it.Attempts)
	if se != nil && se.RetryAfter > wait {
		wait = se.RetryAfter
	}
	if err := d.Store.MarkRetry(ctx, it.ID, err, d.Now().Add(wait)); err != nil {
		log.Error("mark retry", "err", err)
	}
	log.Warn("send failed, will retry", "err", err, "wait", wait)
	st.Retried++
}

func (d *Dispatcher) giveUp(ctx context.Context, it db.OutboxItem, cause error, st *DrainStats, log *slog.Logger) {
	st.Dead++
	log.Error("giving up on notification", "err", cause)
	if err := d.Store.MarkDead(ctx, it.ID, cause); err != nil {
		log.Error("mark dead", "err", err)
	}
	// Tell the admin, unless the dead message was itself an alert (no loops).
	if it.Kind == OutboxAlert || d.AdminTarget == "" {
		return
	}
	alert := AlertMessage("Notificação não entregue",
		fmt.Sprintf("canal %s, destino %s", it.Channel, it.Target),
		fmt.Sprintf("tentativas: %d", it.Attempts),
		cause.Error())
	if _, err := EnqueueAlert(ctx, d.Store, it.GincanaID, d.AdminChannel, d.AdminTarget, fmt.Sprintf("dead:%d", it.ID), alert, d.Now()); err != nil {
		log.Error("enqueue dead-letter alert", "err", err)
	}
}

// EnqueueAlert queues an operational alert, deduplicated by key.
func EnqueueAlert(ctx context.Context, s *db.Store, gincanaID, channel, target, key, text string, now time.Time) (bool, error) {
	if target == "" {
		return false, nil
	}
	payload, _ := json.Marshal(Message{Text: text})
	n, err := s.Enqueue(ctx, []db.OutboxItem{{
		GincanaID: gincanaID, Channel: channel, Target: target, Kind: OutboxAlert,
		Payload: payload, DedupKey: "alert:" + key,
	}}, now)
	return n > 0, err
}
