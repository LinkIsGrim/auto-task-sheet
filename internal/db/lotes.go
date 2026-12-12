package db

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Lote is a batch delivered together by Fechamento.
type Lote struct {
	GincanaID       string
	Number          int
	At              *time.Time
	Place           string
	LiderGeralID    *int64
	LiderGeralName  string
	ResponsavelID   *int64
	ResponsavelName string
	State           string // aberto, entregue, com_resultado
	FichaState      string // rascunho, transcrita, assinada
}

const loteCols = `l.gincana_id, l.number, l.at, l.place, l.lider_geral_id, coalesce(lg.name, ''), l.responsavel_id, coalesce(rp.name, ''), l.state, l.ficha_state
	FROM lote l LEFT JOIN person lg ON lg.id = l.lider_geral_id LEFT JOIN person rp ON rp.id = l.responsavel_id`

func scanLote(r pgx.Row) (Lote, error) {
	var l Lote
	err := r.Scan(&l.GincanaID, &l.Number, &l.At, &l.Place, &l.LiderGeralID, &l.LiderGeralName, &l.ResponsavelID, &l.ResponsavelName, &l.State, &l.FichaState)
	return l, err
}

// Lotes lists every lote that has a row or at least one task, by number.
// Lotes known only from tasks are returned with defaults.
func (s *Store) Lotes(ctx context.Context, gincanaID string) ([]Lote, error) {
	// Make sure every lote referenced by a task has a row.
	if _, err := s.Pool.Exec(ctx, `INSERT INTO lote (gincana_id, number)
		SELECT DISTINCT gincana_id, lote FROM task WHERE gincana_id = $1 AND lote > 0 ON CONFLICT DO NOTHING`, gincanaID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+loteCols+` WHERE l.gincana_id = $1 ORDER BY l.number`, gincanaID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Lote, error) { return scanLote(r) })
}

// GetLote loads a lote, creating its row if it doesn't exist yet.
func (s *Store) GetLote(ctx context.Context, gincanaID string, number int) (Lote, error) {
	if number <= 0 {
		return Lote{}, ErrNotFound
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO lote (gincana_id, number) VALUES ($1, $2) ON CONFLICT DO NOTHING`, gincanaID, number); err != nil {
		return Lote{}, err
	}
	return scanLote(s.Pool.QueryRow(ctx, `SELECT `+loteCols+` WHERE l.gincana_id = $1 AND l.number = $2`, gincanaID, number))
}

// SaveLote writes a lote's editable fields.
func (s *Store) SaveLote(ctx context.Context, l Lote, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO lote (gincana_id, number, at, place, lider_geral_id, responsavel_id, state, ficha_state, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (gincana_id, number) DO UPDATE SET at = excluded.at, place = excluded.place, lider_geral_id = excluded.lider_geral_id,
			responsavel_id = excluded.responsavel_id, state = excluded.state, ficha_state = excluded.ficha_state, updated_at = excluded.updated_at`,
		l.GincanaID, l.Number, l.At, l.Place, l.LiderGeralID, l.ResponsavelID, l.State, l.FichaState, now)
	return err
}

// SetPacking records whether a Lote task is packed and checked.
func (s *Store) SetPacking(ctx context.Context, taskID int64, embalada, conferida bool, now time.Time) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE task SET embalada = $2, conferida = $3, version = version + 1, updated_at = $4 WHERE id = $1`,
		taskID, embalada, conferida, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// --- entregas ---

// Entrega is a delivery of a Fora de Lote task, with a Líder Geral.
type Entrega struct {
	ID            int64
	TaskID        int64
	TaskNumber    string
	TaskTitle     string
	TaskSetor     string
	TaskLote      int
	State         string
	Place         string
	Earliest      *time.Time
	Notes         string
	RequestedBy   *int64
	RequesterName string
	LiderID       *int64
	LiderName     string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Active reports whether the delivery is still in progress.
func (e Entrega) Active() bool { return e.State != "realizada" && e.State != "cancelada" }

// ErrActiveEntrega is returned when a task already has a delivery in progress.
var ErrActiveEntrega = errors.New("essa tarefa já tem uma entrega em andamento")

const entregaCols = `e.id, e.task_id, t.number_label, t.title, t.setor_id, t.lote, e.state, e.place, e.earliest, e.notes,
	e.requested_by, coalesce(rq.name, ''), e.lider_id, coalesce(ld.name, ''), e.created_at, e.updated_at
	FROM entrega e JOIN task t ON t.id = e.task_id
	LEFT JOIN person rq ON rq.id = e.requested_by LEFT JOIN person ld ON ld.id = e.lider_id`

func scanEntrega(r pgx.Row) (Entrega, error) {
	var e Entrega
	err := r.Scan(&e.ID, &e.TaskID, &e.TaskNumber, &e.TaskTitle, &e.TaskSetor, &e.TaskLote, &e.State, &e.Place, &e.Earliest, &e.Notes,
		&e.RequestedBy, &e.RequesterName, &e.LiderID, &e.LiderName, &e.CreatedAt, &e.UpdatedAt)
	return e, err
}

// CreateEntrega requests a delivery.
func (s *Store) CreateEntrega(ctx context.Context, gincanaID string, taskID int64, place string, earliest *time.Time, notes string, requestedBy int64, now time.Time) (Entrega, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `INSERT INTO entrega (gincana_id, task_id, place, earliest, notes, requested_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7) RETURNING id`, gincanaID, taskID, place, earliest, notes, requestedBy, now).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Entrega{}, ErrActiveEntrega
	}
	if err != nil {
		return Entrega{}, err
	}
	return s.GetEntrega(ctx, id)
}

// GetEntrega loads a delivery.
func (s *Store) GetEntrega(ctx context.Context, id int64) (Entrega, error) {
	e, err := scanEntrega(s.Pool.QueryRow(ctx, `SELECT `+entregaCols+` WHERE e.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

// EntregaFilter narrows Entregas.
type EntregaFilter struct {
	ActiveOnly bool
	LiderID    int64
	TaskID     int64
	Setores    []string
}

// Entregas lists deliveries, oldest first.
func (s *Store) Entregas(ctx context.Context, gincanaID string, f EntregaFilter) ([]Entrega, error) {
	q := `SELECT ` + entregaCols + ` WHERE e.gincana_id = $1`
	args := []any{gincanaID}
	if f.ActiveOnly {
		q += ` AND e.state NOT IN ('realizada', 'cancelada')`
	}
	if f.LiderID != 0 {
		args = append(args, f.LiderID)
		q += ` AND e.lider_id = $` + strconv.Itoa(len(args))
	}
	if f.TaskID != 0 {
		args = append(args, f.TaskID)
		q += ` AND e.task_id = $` + strconv.Itoa(len(args))
	}
	if f.Setores != nil {
		args = append(args, f.Setores)
		q += ` AND t.setor_id = ANY($` + strconv.Itoa(len(args)) + `)`
	}
	rows, err := s.Pool.Query(ctx, q+` ORDER BY e.id`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Entrega, error) { return scanEntrega(r) })
}

// MoveEntrega changes a delivery's state if it's currently in one of from.
// liderID/assignedBy are set when non-nil.
func (s *Store) MoveEntrega(ctx context.Context, id int64, from []string, to string, liderID, assignedBy *int64, now time.Time) (Entrega, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE entrega SET state = $3, lider_id = coalesce($4, lider_id), assigned_by = coalesce($5, assigned_by), updated_at = $6
		WHERE id = $1 AND state = ANY($2)`, id, from, to, liderID, assignedBy, now)
	if err != nil {
		return Entrega{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, gerr := s.GetEntrega(ctx, id); gerr != nil {
			return Entrega{}, gerr
		}
		return Entrega{}, ErrConflict
	}
	return s.GetEntrega(ctx, id)
}

// SetAvailable records whether a Líder Geral / de Rua can take deliveries.
func (s *Store) SetAvailable(ctx context.Context, personID int64, available bool, now time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO lider_availability (person_id, available, updated_at) VALUES ($1, $2, $3)
		ON CONFLICT (person_id) DO UPDATE SET available = excluded.available, updated_at = excluded.updated_at`, personID, available, now)
	return err
}

// Available reports whether a person is available (default: yes).
func (s *Store) Available(ctx context.Context, personID int64) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT available FROM lider_availability WHERE person_id = $1`, personID).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	return ok, err
}

// --- avisos ---

// Aviso is a notice from Fechamento.
type Aviso struct {
	ID         int64
	Text       string
	Urgent     bool
	Targets    string
	SenderName string
	CreatedAt  time.Time
	Recipients int
	Acked      int
	// For one recipient's view:
	AckedAt *time.Time
}

// Recipient is one person an aviso went to.
type Recipient struct {
	PersonID int64
	Name     string
	AckedAt  *time.Time
}

// CreateAviso stores an aviso and its recipients.
func (s *Store) CreateAviso(ctx context.Context, gincanaID, text string, urgent bool, targets string, senderID int64, recipients []int64, now time.Time) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO aviso (gincana_id, text, urgent, targets, sender_id, created_at) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			gincanaID, text, urgent, targets, senderID, now).Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO aviso_recipient (aviso_id, person_id) SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, id, recipients)
		return err
	})
	return id, err
}

const avisoSelect = `a.id, a.text, a.urgent, a.targets, coalesce(p.name, ''), a.created_at,
	(SELECT count(*) FROM aviso_recipient r WHERE r.aviso_id = a.id),
	(SELECT count(*) FROM aviso_recipient r WHERE r.aviso_id = a.id AND r.acked_at IS NOT NULL)`

const avisoCols = avisoSelect + ` FROM aviso a LEFT JOIN person p ON p.id = a.sender_id`

func scanAviso(r pgx.Row, extra ...any) (Aviso, error) {
	var a Aviso
	dest := append([]any{&a.ID, &a.Text, &a.Urgent, &a.Targets, &a.SenderName, &a.CreatedAt, &a.Recipients, &a.Acked}, extra...)
	return a, r.Scan(dest...)
}

// Avisos lists every aviso, newest first.
func (s *Store) Avisos(ctx context.Context, gincanaID string) ([]Aviso, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+avisoCols+` WHERE a.gincana_id = $1 ORDER BY a.id DESC`, gincanaID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Aviso, error) { return scanAviso(r) })
}

// AvisosFor lists the avisos a person received, newest first.
func (s *Store) AvisosFor(ctx context.Context, personID int64) ([]Aviso, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+avisoSelect+`, me.acked_at FROM aviso a
		LEFT JOIN person p ON p.id = a.sender_id
		JOIN aviso_recipient me ON me.aviso_id = a.id AND me.person_id = $1 ORDER BY a.id DESC`, personID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Aviso, error) {
		var at *time.Time
		a, err := scanAviso(r, &at)
		a.AckedAt = at
		return a, err
	})
}

// GetAviso loads one aviso.
func (s *Store) GetAviso(ctx context.Context, id int64) (Aviso, error) {
	a, err := scanAviso(s.Pool.QueryRow(ctx, `SELECT `+avisoCols+` WHERE a.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// AvisoRecipients lists who got an aviso, unacknowledged first.
func (s *Store) AvisoRecipients(ctx context.Context, avisoID int64) ([]Recipient, error) {
	rows, err := s.Pool.Query(ctx, `SELECT p.id, p.name, r.acked_at FROM aviso_recipient r JOIN person p ON p.id = r.person_id
		WHERE r.aviso_id = $1 ORDER BY r.acked_at IS NOT NULL, p.name`, avisoID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Recipient, error) {
		var x Recipient
		return x, r.Scan(&x.PersonID, &x.Name, &x.AckedAt)
	})
}

// AckAviso records that a recipient saw an aviso. Acking twice is fine.
func (s *Store) AckAviso(ctx context.Context, avisoID, personID int64, now time.Time) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE aviso_recipient SET acked_at = coalesce(acked_at, $3) WHERE aviso_id = $1 AND person_id = $2`, avisoID, personID, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	// Bump the aviso so open pages refresh their counts.
	_, err = s.Pool.Exec(ctx, `SELECT pg_notify('ats_task_' || current_schema(), gincana_id || ':0') FROM aviso WHERE id = $1`, avisoID)
	return err
}
