package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// StatusChange is one entry of a task's status history.
type StatusChange struct {
	ID           int64
	TaskID       int64
	Kind         string // direct, report, system
	From, To     string
	Points       *int
	Note         string
	PersonID     *int64
	PersonName   string
	CreatedAt    time.Time
	Resolution   string // reports: confirmed, rejected, superseded, or "" while pending
	ResolvedBy   string
	ResolvedAt   *time.Time
	RejectReason string
}

// Pending reports whether this is a report still waiting for Fechamento.
func (c StatusChange) Pending() bool { return c.Kind == "report" && c.Resolution == "" }

// ChangeInput is a status change request.
type ChangeInput struct {
	TaskID   int64
	Seen     string // the status the person saw; the change fails if it moved
	To       string
	Points   *int
	Note     string
	PersonID int64
	Score    bool // the target status carries points
}

// ApplyStatus changes a task's status directly and records it. A pending
// report on the task is marked superseded.
func (s *Store) ApplyStatus(ctx context.Context, in ChangeInput, now time.Time) (StatusChange, error) {
	var ch StatusChange
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockSeen(ctx, tx, in.TaskID, in.Seen); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE status_change SET resolution = 'superseded', resolved_by = $2, resolved_at = $3
			WHERE task_id = $1 AND kind = 'report' AND resolution IS NULL`, in.TaskID, in.PersonID, now); err != nil {
			return err
		}
		var err error
		ch, err = insertChange(ctx, tx, "direct", in, now)
		if err != nil {
			return err
		}
		return setStatus(ctx, tx, in.TaskID, in.To, in.Points, in.Score, now)
	})
	return ch, err
}

// Report records a status change that waits for Fechamento's confirmation.
// A newer report replaces an older pending one.
func (s *Store) Report(ctx context.Context, in ChangeInput, now time.Time) (StatusChange, error) {
	var ch StatusChange
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := lockSeen(ctx, tx, in.TaskID, in.Seen); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE status_change SET resolution = 'superseded', resolved_by = $2, resolved_at = $3
			WHERE task_id = $1 AND kind = 'report' AND resolution IS NULL`, in.TaskID, in.PersonID, now); err != nil {
			return err
		}
		var err error
		ch, err = insertChange(ctx, tx, "report", in, now)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE task SET pending_report_id = $2, version = version + 1, updated_at = $3 WHERE id = $1`, in.TaskID, ch.ID, now)
		return err
	})
	return ch, err
}

// Resolve confirms or rejects a pending report. Confirming applies the
// reported status (and points) to the task. scoreStatus reports whether the
// reported status carries points.
func (s *Store) Resolve(ctx context.Context, reportID int64, confirm bool, resolverID int64, reason string, scoreStatus func(string) bool, now time.Time) (StatusChange, error) {
	var ch StatusChange
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		ch, err = getChange(ctx, tx, reportID, true)
		if err != nil {
			return err
		}
		if !ch.Pending() {
			return ErrNoPending
		}
		var current string
		if err := tx.QueryRow(ctx, `SELECT status FROM task WHERE id = $1 FOR UPDATE`, ch.TaskID).Scan(&current); err != nil {
			return err
		}
		resolution := "rejected"
		if confirm {
			resolution = "confirmed"
			if current != ch.From {
				// The task moved since the report; confirming would apply a stale change.
				return ErrConflict
			}
			if err := setStatus(ctx, tx, ch.TaskID, ch.To, ch.Points, scoreStatus(ch.To), now); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE status_change SET resolution = $2, resolved_by = $3, resolved_at = $4, reject_reason = $5 WHERE id = $1`,
			reportID, resolution, resolverID, now, reason); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE task SET pending_report_id = NULL, version = version + 1, updated_at = $2 WHERE id = $1`, ch.TaskID, now)
		if err != nil {
			return err
		}
		ch, err = getChange(ctx, tx, reportID, false)
		return err
	})
	return ch, err
}

func lockSeen(ctx context.Context, tx pgx.Tx, taskID int64, seen string) error {
	var current string
	err := tx.QueryRow(ctx, `SELECT status FROM task WHERE id = $1 FOR UPDATE`, taskID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if seen != "" && current != seen {
		return ErrConflict
	}
	return nil
}

func insertChange(ctx context.Context, tx pgx.Tx, kind string, in ChangeInput, now time.Time) (StatusChange, error) {
	var from string
	if err := tx.QueryRow(ctx, `SELECT status FROM task WHERE id = $1`, in.TaskID).Scan(&from); err != nil {
		return StatusChange{}, err
	}
	var person *int64
	if in.PersonID != 0 {
		person = &in.PersonID
	}
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO status_change (task_id, kind, from_status, to_status, points, note, person_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, in.TaskID, kind, from, in.To, in.Points, in.Note, person, now).Scan(&id); err != nil {
		return StatusChange{}, err
	}
	return getChange(ctx, tx, id, false)
}

func setStatus(ctx context.Context, tx pgx.Tx, taskID int64, to string, points *int, score bool, now time.Time) error {
	if !score {
		points = nil
	}
	_, err := tx.Exec(ctx, `UPDATE task SET status = $2, points = $3, version = version + 1, updated_at = $4 WHERE id = $1`, taskID, to, points, now)
	return err
}

const changeCols = `c.id, c.task_id, c.kind, c.from_status, c.to_status, c.points, c.note, c.person_id, coalesce(p.name, ''), c.created_at,
	coalesce(c.resolution, ''), coalesce(r.name, ''), c.resolved_at, c.reject_reason
	FROM status_change c LEFT JOIN person p ON p.id = c.person_id LEFT JOIN person r ON r.id = c.resolved_by`

func scanChange(row pgx.Row) (StatusChange, error) {
	var c StatusChange
	err := row.Scan(&c.ID, &c.TaskID, &c.Kind, &c.From, &c.To, &c.Points, &c.Note, &c.PersonID, &c.PersonName, &c.CreatedAt,
		&c.Resolution, &c.ResolvedBy, &c.ResolvedAt, &c.RejectReason)
	return c, err
}

func getChange(ctx context.Context, q pgx.Tx, id int64, lock bool) (StatusChange, error) {
	query := `SELECT ` + changeCols + ` WHERE c.id = $1`
	if lock {
		query += ` FOR UPDATE OF c`
	}
	c, err := scanChange(q.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// GetChange loads one status change.
func (s *Store) GetChange(ctx context.Context, id int64) (StatusChange, error) {
	c, err := scanChange(s.Pool.QueryRow(ctx, `SELECT `+changeCols+` WHERE c.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// History returns a task's status changes, oldest first.
func (s *Store) History(ctx context.Context, taskID int64) ([]StatusChange, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+changeCols+` WHERE c.task_id = $1 ORDER BY c.id`, taskID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (StatusChange, error) { return scanChange(r) })
}
