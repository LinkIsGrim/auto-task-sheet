package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/source"
)

// SyncConfig writes the config's gincana, setores and subsetores, and seeds
// categorias that don't exist yet. A categoria already in the database keeps
// its setor: during the gincana the database mapping is the live one.
func (s *Store) SyncConfig(ctx context.Context, c *config.Config) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		g := c.Gincana.ID
		if _, err := tx.Exec(ctx, `INSERT INTO gincana (id, name) VALUES ($1, $2)
			ON CONFLICT (id) DO UPDATE SET name = excluded.name`, g, c.Gincana.Name); err != nil {
			return err
		}
		for id, st := range c.Setores {
			if _, err := tx.Exec(ctx, `INSERT INTO setor (gincana_id, id, name, color, telegram_chat) VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (gincana_id, id) DO UPDATE SET name = excluded.name, color = excluded.color, telegram_chat = excluded.telegram_chat`,
				g, id, st.Name, st.Color, st.TelegramChat); err != nil {
				return err
			}
			for _, sub := range st.Subsetores {
				if _, err := tx.Exec(ctx, `INSERT INTO subsetor (gincana_id, setor_id, id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, g, id, sub); err != nil {
					return err
				}
			}
		}
		for id, cat := range c.Source.Categorias {
			if _, err := tx.Exec(ctx, `INSERT INTO categoria (gincana_id, id, name, setor_id, subsetor_id) VALUES ($1, $2, $3, $4, NULLIF($5, ''))
				ON CONFLICT (gincana_id, id) DO UPDATE SET name = excluded.name`, g, id, cat.Name, cat.Setor, cat.Subsetor); err != nil {
				return err
			}
		}
		return nil
	})
}

// Categoria is a row of the live categoria mapping.
type Categoria struct {
	ID       string
	Name     string
	Setor    string
	Subsetor string
}

// Categoria returns the live mapping for an organizer categoria.
func (s *Store) Categoria(ctx context.Context, gincanaID, id string) (Categoria, error) {
	var c Categoria
	err := s.Pool.QueryRow(ctx, `SELECT id, name, setor_id, coalesce(subsetor_id, '') FROM categoria WHERE gincana_id = $1 AND id = $2`,
		gincanaID, id).Scan(&c.ID, &c.Name, &c.Setor, &c.Subsetor)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// SetCategoriaSetor remaps a categoria on the spot.
func (s *Store) SetCategoriaSetor(ctx context.Context, gincanaID, id, setor, subsetor string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE categoria SET setor_id = $3, subsetor_id = NULLIF($4, ''), updated_at = now()
		WHERE gincana_id = $1 AND id = $2`, gincanaID, id, setor, subsetor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListingKind says what a listing meant for the database.
type ListingKind int

const (
	// Known: this exact posting was already recorded.
	Known ListingKind = iota
	// NewTask: first time this task number is seen.
	NewTask
	// NewRevision: a known task number was posted again with a new organizer ID.
	NewRevision
)

func (k ListingKind) String() string {
	return [...]string{"known", "new_task", "new_revision"}[k]
}

// Recorded is the result of recording a listing.
type Recorded struct {
	Kind       ListingKind
	TaskID     int64
	RevisionID int64
	Seq        int
}

// Placement is where a new task goes.
type Placement struct {
	CategoriaID string // "" = unmapped
	Setor       string
	Subsetor    string
}

// RecordListing records a task listing. It is idempotent: recording the same
// posting again returns Known. Placement is only used for new tasks; a
// revision stays where the task already is.
func (s *Store) RecordListing(ctx context.Context, gincanaID string, l source.Listing, place Placement, now time.Time) (Recorded, error) {
	if l.Number <= 0 {
		return Recorded{}, fmt.Errorf("listing %s has no task number", l.OrganizerID)
	}
	var rec Recorded
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// Serialize concurrent recorders of the same task number.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext(current_schema() || ':task:' || $1), $2::int)`, gincanaID, l.Number); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT r.task_id, r.id, r.seq FROM task_revision r JOIN task t ON t.id = r.task_id
			WHERE t.gincana_id = $1 AND r.organizer_id = $2`, gincanaID, l.OrganizerID).Scan(&rec.TaskID, &rec.RevisionID, &rec.Seq)
		if err == nil {
			rec.Kind = Known
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		var posted *time.Time
		if !l.PostedAt.IsZero() {
			posted = &l.PostedAt
		}
		err = tx.QueryRow(ctx, `SELECT id FROM task WHERE gincana_id = $1 AND number = $2`, gincanaID, l.Number).Scan(&rec.TaskID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			rec.Kind, rec.Seq = NewTask, 1
			var cat *string
			if place.CategoriaID != "" {
				cat = &place.CategoriaID
			}
			err = tx.QueryRow(ctx, `INSERT INTO task (gincana_id, number, number_label, title, categoria_id, setor_id, subsetor_id, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $8) RETURNING id`,
				gincanaID, l.Number, l.NumberLabel, l.Title, cat, place.Setor, place.Subsetor, now).Scan(&rec.TaskID)
		case err == nil:
			rec.Kind = NewRevision
			err = tx.QueryRow(ctx, `SELECT coalesce(max(seq), 0) + 1 FROM task_revision WHERE task_id = $1`, rec.TaskID).Scan(&rec.Seq)
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO task_revision (task_id, seq, organizer_id, link, title, posted_at, discovered_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			rec.TaskID, rec.Seq, l.OrganizerID, l.Link, l.Title, posted, now).Scan(&rec.RevisionID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE task SET current_revision_id = $2, title = $3, number_label = $4, updated_at = $5 WHERE id = $1`,
			rec.TaskID, rec.RevisionID, l.Title, l.NumberLabel, now)
		return err
	})
	return rec, err
}

// PendingFetch is a revision whose page hasn't been fetched successfully yet.
type PendingFetch struct {
	RevisionID int64
	TaskID     int64
	Seq        int
	Attempts   int
	Listing    source.Listing
}

// PendingFetches returns revisions that still need fetching (new ones, and
// earlier failures with attempts left), oldest first.
func (s *Store) PendingFetches(ctx context.Context, gincanaID string, maxAttempts, limit int) ([]PendingFetch, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.id, r.task_id, r.seq, r.fetch_attempts, r.organizer_id, t.number, t.number_label, r.title,
			coalesce(t.categoria_id, ''), r.link, r.posted_at
		FROM task_revision r JOIN task t ON t.id = r.task_id
		WHERE t.gincana_id = $1 AND r.fetched_at IS NULL AND r.fetch_attempts < $2
		ORDER BY r.id LIMIT $3`, gincanaID, maxAttempts, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PendingFetch, error) {
		var p PendingFetch
		var posted *time.Time
		err := row.Scan(&p.RevisionID, &p.TaskID, &p.Seq, &p.Attempts, &p.Listing.OrganizerID, &p.Listing.Number, &p.Listing.NumberLabel,
			&p.Listing.Title, &p.Listing.CategoriaID, &p.Listing.Link, &posted)
		if posted != nil {
			p.Listing.PostedAt = *posted
		}
		return p, err
	})
}

// RecordFetchFailure counts a failed fetch attempt.
func (s *Store) RecordFetchFailure(ctx context.Context, revisionID int64, fetchErr error) (attempts int, err error) {
	err = s.Pool.QueryRow(ctx, `UPDATE task_revision SET fetch_attempts = fetch_attempts + 1, fetch_error = $2 WHERE id = $1 RETURNING fetch_attempts`,
		revisionID, fetchErr.Error()).Scan(&attempts)
	return attempts, err
}

// RecordParse stores a fetched and parsed revision and updates the task's
// parsed fields (lote, max points). It never touches status or points, which
// belong to people.
func (s *Store) RecordParse(ctx context.Context, revisionID int64, p source.Parsed, st source.ParseStatus, archivePrefix string, now time.Time) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var taskID int64
		var current *int64
		if err := tx.QueryRow(ctx, `UPDATE task_revision SET fetched_at = $2, fetch_attempts = fetch_attempts + 1, fetch_error = NULL,
				parse_status = $3, parsed = $4, archive_prefix = $5 WHERE id = $1
			RETURNING task_id, (SELECT current_revision_id FROM task WHERE id = task_revision.task_id)`,
			revisionID, now, string(st), b, archivePrefix).Scan(&taskID, &current); err != nil {
			return err
		}
		// Only the current revision decides the task's parsed fields.
		if current == nil || *current != revisionID || st == source.ParseFailed {
			return nil
		}
		_, err := tx.Exec(ctx, `UPDATE task SET lote = $2, max_points = $3, updated_at = $4 WHERE id = $1`, taskID, p.Lote, p.MaxPoints, now)
		return err
	})
}

// Task is a task with the names needed to show it.
type Task struct {
	ID            int64
	GincanaID     string
	Number        int
	NumberLabel   string
	Title         string
	CategoriaID   string
	CategoriaName string
	Setor         string
	SetorName     string
	SetorChat     int64
	Subsetor      string
	Lote          int
	Status        string
	MaxPoints     *int
	Points        *int
	Revision      int
	Link          string
	PostedAt      *time.Time
	ParseStatus   string
	Parsed        *source.Parsed
}

// GetTask loads a task with its current revision.
func (s *Store) GetTask(ctx context.Context, id int64) (Task, error) {
	var t Task
	var parsed []byte
	var parseStatus *string
	err := s.Pool.QueryRow(ctx, `SELECT t.id, t.gincana_id, t.number, t.number_label, t.title, coalesce(t.categoria_id, ''), coalesce(c.name, ''),
			t.setor_id, s.name, s.telegram_chat, coalesce(t.subsetor_id, ''), t.lote, t.status, t.max_points, t.points,
			r.seq, r.link, r.posted_at, r.parse_status, r.parsed
		FROM task t
		JOIN setor s ON s.gincana_id = t.gincana_id AND s.id = t.setor_id
		LEFT JOIN categoria c ON c.gincana_id = t.gincana_id AND c.id = t.categoria_id
		JOIN task_revision r ON r.id = t.current_revision_id
		WHERE t.id = $1`, id).Scan(&t.ID, &t.GincanaID, &t.Number, &t.NumberLabel, &t.Title, &t.CategoriaID, &t.CategoriaName,
		&t.Setor, &t.SetorName, &t.SetorChat, &t.Subsetor, &t.Lote, &t.Status, &t.MaxPoints, &t.Points,
		&t.Revision, &t.Link, &t.PostedAt, &parseStatus, &parsed)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	if parseStatus != nil {
		t.ParseStatus = *parseStatus
	}
	if parsed != nil {
		t.Parsed = &source.Parsed{}
		if err := json.Unmarshal(parsed, t.Parsed); err != nil {
			return t, fmt.Errorf("task %d: parsed: %w", id, err)
		}
	}
	return t, nil
}

// ScrapeRun is one poller execution's summary.
type ScrapeRun struct {
	GincanaID  string
	StartedAt  time.Time
	FinishedAt time.Time
	Listings   int
	NewTasks   int
	Revisions  int
	Fetched    int
	Errors     []string
	OK         bool
}

// RecordScrapeRun stores a run summary.
func (s *Store) RecordScrapeRun(ctx context.Context, r ScrapeRun) error {
	errs := r.Errors
	if errs == nil {
		errs = []string{}
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO scrape_run (gincana_id, started_at, finished_at, listings, new_tasks, revisions, fetched, errors, ok)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		r.GincanaID, r.StartedAt, r.FinishedAt, r.Listings, r.NewTasks, r.Revisions, r.Fetched, errs, r.OK)
	return err
}

// LastScrapeRun returns the most recent run, for anomaly checks.
func (s *Store) LastScrapeRun(ctx context.Context, gincanaID string) (ScrapeRun, error) {
	var r ScrapeRun
	err := s.Pool.QueryRow(ctx, `SELECT gincana_id, started_at, finished_at, listings, new_tasks, revisions, fetched, errors, ok
		FROM scrape_run WHERE gincana_id = $1 ORDER BY started_at DESC, id DESC LIMIT 1`, gincanaID).
		Scan(&r.GincanaID, &r.StartedAt, &r.FinishedAt, &r.Listings, &r.NewTasks, &r.Revisions, &r.Fetched, &r.Errors, &r.OK)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}
