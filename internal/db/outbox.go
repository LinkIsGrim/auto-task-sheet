package db

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// OutboxItem is one pending notification.
type OutboxItem struct {
	ID        int64
	GincanaID string
	Channel   string
	Target    string
	Kind      string
	TaskID    *int64
	Payload   json.RawMessage
	DedupKey  string
	Attempts  int
}

// Enqueue inserts notifications. Items whose dedup key already exists are
// skipped, so enqueuing is idempotent. Returns how many were new.
func (s *Store) Enqueue(ctx context.Context, items []OutboxItem, now time.Time) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		for _, it := range items {
			tag, err := tx.Exec(ctx, `INSERT INTO outbox (gincana_id, channel, target, kind, task_id, payload, dedup_key, next_attempt_at, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8) ON CONFLICT (dedup_key) DO NOTHING`,
				it.GincanaID, it.Channel, it.Target, it.Kind, it.TaskID, []byte(it.Payload), it.DedupKey, now)
			if err != nil {
				return err
			}
			n += int(tag.RowsAffected())
		}
		return nil
	})
	return n, err
}

// ClaimDue claims up to limit due notifications for lease. Claimed rows are
// invisible to other dispatchers until the lease expires, so a crashed
// dispatcher's rows are retried later.
func (s *Store) ClaimDue(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]OutboxItem, error) {
	rows, err := s.Pool.Query(ctx, `UPDATE outbox SET next_attempt_at = $2, attempts = attempts + 1
		WHERE id IN (SELECT id FROM outbox WHERE status = 'pending' AND next_attempt_at <= $1
			ORDER BY id FOR UPDATE SKIP LOCKED LIMIT $3)
		RETURNING id, gincana_id, channel, target, kind, task_id, payload, dedup_key, attempts`,
		now, now.Add(lease), limit)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (OutboxItem, error) {
		var it OutboxItem
		var payload []byte
		err := row.Scan(&it.ID, &it.GincanaID, &it.Channel, &it.Target, &it.Kind, &it.TaskID, &payload, &it.DedupKey, &it.Attempts)
		it.Payload = payload
		return it, err
	})
	if err != nil {
		return nil, err
	}
	// RETURNING order isn't guaranteed; keep sends in creation order.
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

// MarkSent records a successful delivery.
func (s *Store) MarkSent(ctx context.Context, id int64, externalID string, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE outbox SET status = 'sent', external_id = $2, sent_at = $3, last_error = NULL WHERE id = $1`, id, externalID, now)
	return err
}

// MarkRetry records a failed attempt and when to try again.
func (s *Store) MarkRetry(ctx context.Context, id int64, cause error, next time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE outbox SET last_error = $2, next_attempt_at = $3 WHERE id = $1`, id, cause.Error(), next)
	return err
}

// MarkDead gives up on a notification.
func (s *Store) MarkDead(ctx context.Context, id int64, cause error) error {
	_, err := s.Pool.Exec(ctx, `UPDATE outbox SET status = 'dead', last_error = $2 WHERE id = $1`, id, cause.Error())
	return err
}

// SentExternalID returns the external ID (e.g. Telegram message_id) of the
// first message of a given kind sent about a task to a target, so later
// messages can reply to it.
func (s *Store) SentExternalID(ctx context.Context, taskID int64, channel, target, kind string) (string, error) {
	var id string
	err := s.Pool.QueryRow(ctx, `SELECT external_id FROM outbox
		WHERE task_id = $1 AND channel = $2 AND target = $3 AND kind = $4 AND status = 'sent' AND external_id IS NOT NULL
		ORDER BY id LIMIT 1`, taskID, channel, target, kind).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// OutboxStats counts notifications by status.
func (s *Store) OutboxStats(ctx context.Context, gincanaID string) (map[string]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT status, count(*) FROM outbox WHERE gincana_id = $1 GROUP BY status`, gincanaID)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}
