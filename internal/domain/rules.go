// Package domain holds the gincana's rules: who may change what, and whether
// a change applies directly or needs Fechamento's confirmation.
//
// Every channel (web panel, Android app, Telegram) goes through these rules,
// so they're pure functions over the config, easy to test exhaustively.
// See docs/design.md §4 and §5.5.
package domain

import (
	"errors"
	"fmt"
	"slices"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
)

// Decision is the outcome of asking whether an actor may make a change.
type Decision int

const (
	// Forbidden: the actor may not make this change.
	Forbidden Decision = iota
	// Report: the change is recorded as a pending report until Fechamento confirms it.
	Report
	// Direct: the change applies immediately.
	Direct
)

func (d Decision) String() string {
	switch d {
	case Direct:
		return "direct"
	case Report:
		return "report"
	default:
		return "forbidden"
	}
}

// Grant is one role held by a person. Setor-scoped roles (Líder de Setor,
// Fechamento de Setor) carry the setor; global roles leave it empty.
type Grant struct {
	Role  string
	Setor string
}

// Actor is whoever is making a change.
type Actor struct {
	PersonID int64
	Grants   []Grant
}

// Has reports whether the actor holds a role (in any setor).
func (a Actor) Has(role string) bool {
	return slices.ContainsFunc(a.Grants, func(g Grant) bool { return g.Role == role })
}

// TaskRef is the part of a task the rules need.
type TaskRef struct {
	Setor  string
	Lote   int // 0 = Fora de Lote
	Status string
}

// IsLote reports whether the task is delivered in a lote.
func (t TaskRef) IsLote() bool { return t.Lote > 0 }

// Rules evaluates permissions for one gincana's config.
type Rules struct {
	cfg *config.Config
}

// NewRules returns the rules for a config.
func NewRules(cfg *config.Config) *Rules { return &Rules{cfg: cfg} }

// Errors returned with a Forbidden decision, so callers can explain why.
var (
	ErrUnknownStatus  = errors.New("status desconhecido")
	ErrSameStatus     = errors.New("a tarefa já está nesse status")
	ErrLoteOnly       = errors.New("esse status só vale para tarefas de lote")
	ErrFechamentoOnly = errors.New("só a Fechamento pode definir esse status")
	ErrNotAllowed     = errors.New("sem permissão para essa mudança")
	ErrNotFechamento  = errors.New("só a Fechamento pode fazer isso")
)

// StatusChange decides whether an actor may move a task to status `to`.
// A Forbidden decision always comes with a non-nil error saying why.
func (r *Rules) StatusChange(a Actor, t TaskRef, to string) (Decision, error) {
	st, ok := r.cfg.Status(to)
	if !ok {
		return Forbidden, fmt.Errorf("%w: %q", ErrUnknownStatus, to)
	}
	if t.Status == to {
		return Forbidden, ErrSameStatus
	}
	if st.LoteOnly && !t.IsLote() {
		return Forbidden, ErrLoteOnly
	}
	if a.Has(config.RoleFechamento) {
		return Direct, nil
	}
	if st.FechamentoOnly || to == config.StatusPendente {
		return Forbidden, ErrFechamentoOnly
	}

	best := Forbidden
	for _, g := range a.Grants {
		if !r.inScope(g, t) {
			continue
		}
		p := r.cfg.Permission(g.Role)
		if p.All {
			return Direct, nil
		}
		allowed := slices.Contains(p.SetStatus, to) ||
			(!t.IsLote() && slices.Contains(p.ReportFora, to)) ||
			(t.IsLote() && slices.Contains(p.ReportLote, to))
		if !allowed {
			continue
		}
		d := Direct
		if st.Confirm {
			d = Report
		}
		if d > best {
			best = d
		}
	}
	if best == Forbidden {
		return Forbidden, ErrNotAllowed
	}
	return best, nil
}

// inScope reports whether a grant applies to a task at all.
func (r *Rules) inScope(g Grant, t TaskRef) bool {
	p := r.cfg.Permission(g.Role)
	switch g.Role {
	case config.RoleLiderSetor, config.RoleFechamentoSetor:
		return g.Setor != "" && g.Setor == t.Setor
	case config.RoleMesa:
		// Mesa is bound to its configured setor (Rua), whatever the grant says.
		return p.Setor != "" && p.Setor == t.Setor
	case config.RoleLiderRua:
		// A Líder de Rua may replace a Líder Geral only for the configured
		// kind of task (Fora de Lote Rua by default).
		rep := r.cfg.LideresGerais.LiderDeRuaCanReplace
		if rep.Setor != "" && rep.Setor != t.Setor {
			return false
		}
		switch rep.Lote {
		case "fora":
			return !t.IsLote()
		case "lote":
			return t.IsLote()
		}
		return true
	default:
		return true
	}
}

// CanConfirm reports whether an actor may confirm or reject pending reports.
func (r *Rules) CanConfirm(a Actor) error {
	if a.Has(config.RoleFechamento) {
		return nil
	}
	return ErrNotFechamento
}

// CanFillConteudo reports whether an actor may set the conteúdo of a Lote task.
func (r *Rules) CanFillConteudo(a Actor, t TaskRef) error {
	if !t.IsLote() {
		return ErrLoteOnly
	}
	return r.anyGrant(a, t, func(p config.PermissionDef) bool { return p.Conteudo })
}

// CanRequestEntrega reports whether an actor may request a delivery for a
// Fora de Lote task.
func (r *Rules) CanRequestEntrega(a Actor, t TaskRef) error {
	if t.IsLote() {
		return errors.New("tarefas de lote são entregues pela Fechamento no lote")
	}
	return r.anyGrant(a, t, func(p config.PermissionDef) bool { return p.RequestEntrega })
}

// CanAssignSubsetor reports whether an actor may assign a task to a subsetor.
func (r *Rules) CanAssignSubsetor(a Actor, t TaskRef) error {
	return r.anyGrant(a, t, func(p config.PermissionDef) bool { return p.AssignSubsetor })
}

// CanManage reports whether an actor may do Fechamento-only operations:
// assigning líderes gerais, managing lotes, sending avisos, remapping categorias.
func (r *Rules) CanManage(a Actor) error {
	return r.CanConfirm(a)
}

func (r *Rules) anyGrant(a Actor, t TaskRef, ok func(config.PermissionDef) bool) error {
	if a.Has(config.RoleFechamento) {
		return nil
	}
	for _, g := range a.Grants {
		if r.inScope(g, t) {
			p := r.cfg.Permission(g.Role)
			if p.All || ok(p) {
				return nil
			}
		}
	}
	return ErrNotAllowed
}

// ValidateScore checks the points that come with a status. Score statuses
// (Pontuada) need non-negative points; others must not carry points.
func (r *Rules) ValidateScore(to string, points *int) error {
	st, ok := r.cfg.Status(to)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownStatus, to)
	}
	switch {
	case st.Score && points == nil:
		return errors.New("informe a pontuação")
	case st.Score && *points < 0:
		return errors.New("pontuação não pode ser negativa")
	case !st.Score && points != nil:
		return fmt.Errorf("o status %q não leva pontuação", st.Name)
	}
	return nil
}

// ValidateGrant checks that a grant names a known role and, for setor-scoped
// roles, a known setor.
func (r *Rules) ValidateGrant(g Grant) error {
	if !slices.Contains(config.Roles, g.Role) {
		return fmt.Errorf("papel desconhecido %q", g.Role)
	}
	scoped := g.Role == config.RoleLiderSetor || g.Role == config.RoleFechamentoSetor
	if scoped {
		if _, ok := r.cfg.Setores[g.Setor]; !ok {
			return fmt.Errorf("setor desconhecido %q para %s", g.Setor, g.Role)
		}
	} else if g.Setor != "" {
		return fmt.Errorf("o papel %s não é por setor", g.Role)
	}
	return nil
}
