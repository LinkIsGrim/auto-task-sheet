package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Card is a task as shown on the board.
type Card struct {
	ID            int64
	Number        int
	NumberLabel   string
	Title         string
	Setor         string
	SetorName     string
	SetorColor    string
	Subsetor      string
	CategoriaName string
	Lote          int
	Status        string
	Points        *int
	MaxPoints     *int
	PostedAt      *time.Time
	Conteudo      string
	Embalada      bool
	Conferida     bool
	ParseStatus   string
	Version       int
	// Pending report, if any.
	PendingID     int64
	PendingTo     string
	PendingPoints *int
	PendingBy     string
}

// HasPending reports whether the card has a report waiting for Fechamento.
func (c Card) HasPending() bool { return c.PendingID != 0 }

// BoardFilter narrows the board.
type BoardFilter struct {
	Setores     []string // only these setores (nil = all)
	Lote        string   // "" all, "lote", "fora", or a lote number
	PendingOnly bool
	TaskID      int64 // a single task
}

const cardCols = `t.id, t.number, t.number_label, t.title, t.setor_id, s.name, s.color, coalesce(t.subsetor_id, ''), coalesce(c.name, ''),
	t.lote, t.status, t.points, t.max_points, r.posted_at, t.conteudo, t.embalada, t.conferida, coalesce(r.parse_status, ''), t.version,
	coalesce(pr.id, 0), coalesce(pr.to_status, ''), pr.points, coalesce(pp.name, '')
	FROM task t
	JOIN setor s ON s.gincana_id = t.gincana_id AND s.id = t.setor_id
	LEFT JOIN categoria c ON c.gincana_id = t.gincana_id AND c.id = t.categoria_id
	LEFT JOIN task_revision r ON r.id = t.current_revision_id
	LEFT JOIN status_change pr ON pr.id = t.pending_report_id
	LEFT JOIN person pp ON pp.id = pr.person_id`

// Cards lists tasks for the board, by number.
func (s *Store) Cards(ctx context.Context, gincanaID string, f BoardFilter) ([]Card, error) {
	where := []string{"t.gincana_id = $1"}
	args := []any{gincanaID}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}
	if f.Setores != nil {
		add("t.setor_id = ANY(?)", f.Setores)
	}
	switch f.Lote {
	case "":
	case "lote":
		where = append(where, "t.lote > 0")
	case "fora":
		where = append(where, "t.lote = 0")
	default:
		var n int
		if _, err := fmt.Sscanf(f.Lote, "%d", &n); err != nil {
			return nil, fmt.Errorf("filtro de lote inválido %q", f.Lote)
		}
		add("t.lote = ?", n)
	}
	if f.PendingOnly {
		where = append(where, "t.pending_report_id IS NOT NULL")
	}
	if f.TaskID != 0 {
		add("t.id = ?", f.TaskID)
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+cardCols+` WHERE `+strings.Join(where, " AND ")+` ORDER BY t.number, t.id`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Card, error) {
		var c Card
		err := r.Scan(&c.ID, &c.Number, &c.NumberLabel, &c.Title, &c.Setor, &c.SetorName, &c.SetorColor, &c.Subsetor, &c.CategoriaName,
			&c.Lote, &c.Status, &c.Points, &c.MaxPoints, &c.PostedAt, &c.Conteudo, &c.Embalada, &c.Conferida, &c.ParseStatus, &c.Version,
			&c.PendingID, &c.PendingTo, &c.PendingPoints, &c.PendingBy)
		return c, err
	})
}

// Card loads a single card.
func (s *Store) Card(ctx context.Context, gincanaID string, taskID int64) (Card, error) {
	cs, err := s.Cards(ctx, gincanaID, BoardFilter{TaskID: taskID})
	if err != nil {
		return Card{}, err
	}
	if len(cs) == 0 {
		return Card{}, ErrNotFound
	}
	return cs[0], nil
}

// SetConteudo sets what a Lote task delivers. A change un-confers the task,
// since the box no longer matches what was checked.
func (s *Store) SetConteudo(ctx context.Context, taskID int64, conteudo string, now time.Time) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE task SET conteudo = $2,
			conferida = CASE WHEN conteudo = $2 THEN conferida ELSE false END,
			version = version + 1, updated_at = $3
		WHERE id = $1`, taskID, conteudo, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MoveTask moves a task to another setor and/or subsetor.
func (s *Store) MoveTask(ctx context.Context, taskID int64, setor, subsetor string, now time.Time) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE task SET setor_id = $2, subsetor_id = NULLIF($3, ''), version = version + 1, updated_at = $4 WHERE id = $1`,
		taskID, setor, subsetor, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Categorias lists the live categoria mapping.
func (s *Store) Categorias(ctx context.Context, gincanaID string) ([]Categoria, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, name, setor_id, coalesce(subsetor_id, '') FROM categoria WHERE gincana_id = $1 ORDER BY name`, gincanaID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Categoria, error) {
		var c Categoria
		return c, r.Scan(&c.ID, &c.Name, &c.Setor, &c.Subsetor)
	})
}

// TaskGincana returns the gincana a task belongs to.
func (s *Store) TaskGincana(ctx context.Context, taskID int64) (string, error) {
	var g string
	err := s.Pool.QueryRow(ctx, `SELECT gincana_id FROM task WHERE id = $1`, taskID).Scan(&g)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return g, err
}

// MoveOpenTasks moves a categoria's tasks that aren't finished yet to
// another setor, after a remap. Returns how many moved.
func (s *Store) MoveOpenTasks(ctx context.Context, gincanaID, categoriaID, setor, subsetor string, finished []string, now time.Time) (int, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE task SET setor_id = $3, subsetor_id = NULLIF($4, ''), version = version + 1, updated_at = $6
		WHERE gincana_id = $1 AND categoria_id = $2 AND NOT (status = ANY($5))`, gincanaID, categoriaID, setor, subsetor, finished, now)
	return int(tag.RowsAffected()), err
}

// PlacarRow is one line of the scoreboard.
type PlacarRow struct {
	Setor     string
	SetorName string
	Obtained  int // confirmed points
	Max       int // max points of scored tasks
	Scored    int // tasks with a final score
	Waiting   int // delivered, score not known yet
}

// Placar sums confirmed scores per setor, like the 2015 sheet's Pontuação tab.
func (s *Store) Placar(ctx context.Context, gincanaID string) ([]PlacarRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT s.id, s.name,
			coalesce(sum(t.points) FILTER (WHERE t.status = 'pontuada'), 0),
			coalesce(sum(t.max_points) FILTER (WHERE t.status IN ('pontuada', 'nao_pont')), 0),
			count(t.id) FILTER (WHERE t.status IN ('pontuada', 'nao_pont')),
			count(t.id) FILTER (WHERE t.status = 'entregue')
		FROM setor s LEFT JOIN task t ON t.gincana_id = s.gincana_id AND t.setor_id = s.id
		WHERE s.gincana_id = $1 GROUP BY s.id, s.name ORDER BY s.name`, gincanaID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PlacarRow, error) {
		var p PlacarRow
		return p, r.Scan(&p.Setor, &p.SetorName, &p.Obtained, &p.Max, &p.Scored, &p.Waiting)
	})
}
