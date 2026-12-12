package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
)

// Callback data prefixes for delivery buttons sent to Líderes Gerais.
const (
	CallbackEntregaAceitar   = "ea:"
	CallbackEntregaACaminho  = "ec:"
	CallbackEntregaRealizada = "er:"
)

// Entrega states.
const (
	EntregaSolicitada = "solicitada"
	EntregaAtribuida  = "atribuida"
	EntregaAceita     = "aceita"
	EntregaACaminho   = "a_caminho"
	EntregaRealizada  = "realizada"
	EntregaCancelada  = "cancelada"
)

// EntregaStateName returns a delivery state's display name.
func EntregaStateName(s string) string {
	switch s {
	case EntregaSolicitada:
		return "Solicitada"
	case EntregaAtribuida:
		return "Atribuída"
	case EntregaAceita:
		return "Aceita"
	case EntregaACaminho:
		return "A caminho"
	case EntregaRealizada:
		return "Realizada"
	case EntregaCancelada:
		return "Cancelada"
	}
	return s
}

// RequestEntrega asks Fechamento for a Líder Geral to deliver a Fora de Lote task.
func (a *App) RequestEntrega(ctx context.Context, p db.Person, taskID int64, place string, earliest *time.Time, notes string) (db.Entrega, error) {
	c, err := a.card(ctx, taskID)
	if err != nil {
		return db.Entrega{}, err
	}
	if err := a.Rules.CanRequestEntrega(p.Actor(), ref(c)); err != nil {
		return db.Entrega{}, fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	if slices.Contains(FinishedStatuses(), c.Status) {
		return db.Entrega{}, fmt.Errorf("%w: a tarefa já está %s", ErrInvalid, strings.ToLower(a.StatusName(c.Status)))
	}
	place = strings.TrimSpace(place)
	if place == "" {
		return db.Entrega{}, fmt.Errorf("%w: informe o local da entrega", ErrInvalid)
	}
	e, err := a.Store.CreateEntrega(ctx, a.Cfg.Gincana.ID, taskID, place, earliest, strings.TrimSpace(notes), p.ID, a.Now())
	if errors.Is(err, db.ErrActiveEntrega) {
		return e, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err != nil {
		return e, err
	}
	a.toFechamento(ctx, c, fmt.Sprintf("entrega:%d", e.ID), fmt.Sprintf("🚚 %s pede entrega: %s", esc(p.Name), a.entregaLine(e)), nil)
	return e, nil
}

func (a *App) entregaLine(e db.Entrega) string {
	s := esc(e.Place)
	if e.Earliest != nil {
		s += ", a partir de " + e.Earliest.In(a.Cfg.Location).Format("15:04")
	}
	if e.Notes != "" {
		s += "\n“" + esc(e.Notes) + "”"
	}
	return s
}

// LiderOption is a Líder Geral / de Rua that could take a delivery.
type LiderOption struct {
	Person    db.Person
	Available bool
	Active    []db.Entrega
	Lotes     []db.Lote // lotes they deliver
	Eligible  bool      // may deliver this task at all
	Warnings  []string
}

// Lideres lists the Líderes Gerais and de Rua with what they're doing. With a
// task, it also says who may deliver it and what to watch out for.
func (a *App) Lideres(ctx context.Context, forTask *db.Card) ([]LiderOption, error) {
	people, err := a.Store.ListPeople(ctx, a.Cfg.Gincana.ID)
	if err != nil {
		return nil, err
	}
	lotes, err := a.Store.Lotes(ctx, a.Cfg.Gincana.ID)
	if err != nil {
		return nil, err
	}
	var out []LiderOption
	for _, p := range people {
		act := p.Actor()
		isLG, isLR := act.Has(config.RoleLiderGeral), act.Has(config.RoleLiderRua)
		if p.Disabled || (!isLG && !isLR) {
			continue
		}
		o := LiderOption{Person: p}
		if o.Available, err = a.Store.Available(ctx, p.ID); err != nil {
			return nil, err
		}
		if o.Active, err = a.Store.Entregas(ctx, a.Cfg.Gincana.ID, db.EntregaFilter{ActiveOnly: true, LiderID: p.ID}); err != nil {
			return nil, err
		}
		for _, l := range lotes {
			if l.LiderGeralID != nil && *l.LiderGeralID == p.ID && l.State == "aberto" {
				o.Lotes = append(o.Lotes, l)
			}
		}
		if forTask != nil {
			o.Eligible = isLG || (isLR && a.liderRuaMay(*forTask))
			if !o.Available {
				o.Warnings = append(o.Warnings, "indisponível")
			}
			for _, e := range o.Active {
				if e.TaskID != forTask.ID {
					o.Warnings = append(o.Warnings, fmt.Sprintf("já com a tarefa %s (%s)", e.TaskNumber, EntregaStateName(e.State)))
				}
			}
			for _, l := range o.Lotes {
				if l.At != nil && l.At.Sub(a.Now()) < time.Hour && l.At.After(a.Now().Add(-30*time.Minute)) {
					o.Warnings = append(o.Warnings, fmt.Sprintf("entrega o lote %d às %s", l.Number, l.At.In(a.Cfg.Location).Format("15:04")))
				}
			}
		}
		out = append(out, o)
	}
	return out, nil
}

func (a *App) liderRuaMay(c db.Card) bool {
	rep := a.Cfg.LideresGerais.LiderDeRuaCanReplace
	if rep.Setor != "" && rep.Setor != c.Setor {
		return false
	}
	switch rep.Lote {
	case "fora":
		return c.Lote == 0
	case "lote":
		return c.Lote > 0
	}
	return true
}

// AssignEntrega gives a delivery to a Líder Geral (or a Líder de Rua where
// allowed). Fechamento only; it always decides. Returns warnings (conflicts)
// that didn't stop the assignment.
func (a *App) AssignEntrega(ctx context.Context, p db.Person, entregaID, liderID int64) ([]string, error) {
	if err := a.Rules.CanManage(p.Actor()); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	e, err := a.Store.GetEntrega(ctx, entregaID)
	if err != nil {
		return nil, err
	}
	c, err := a.card(ctx, e.TaskID)
	if err != nil {
		return nil, err
	}
	opts, err := a.Lideres(ctx, &c)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(opts, func(o LiderOption) bool { return o.Person.ID == liderID })
	if idx < 0 {
		return nil, fmt.Errorf("%w: essa pessoa não é Líder Geral nem de Rua", ErrInvalid)
	}
	o := opts[idx]
	if !o.Eligible {
		return nil, fmt.Errorf("%w: Líder de Rua só entrega tarefas Fora de Lote da Rua", ErrInvalid)
	}
	e, err = a.Store.MoveEntrega(ctx, entregaID, []string{EntregaSolicitada, EntregaAtribuida, EntregaAceita}, EntregaAtribuida, &liderID, &p.ID, a.Now())
	if err != nil {
		return nil, err
	}
	a.toFechamento(ctx, c, fmt.Sprintf("entrega-atrib:%d:%d", e.ID, liderID), fmt.Sprintf("🚚 %s atribuiu a entrega a %s", esc(p.Name), esc(o.Person.Name)), nil)
	a.notifyLider(ctx, e, c, liderID)
	return o.Warnings, nil
}

func (a *App) notifyLider(ctx context.Context, e db.Entrega, c db.Card, liderID int64) {
	lider, err := a.Store.GetPerson(ctx, liderID)
	if err != nil || lider.TelegramUserID == nil {
		return
	}
	id := strconv.FormatInt(e.ID, 10)
	text := fmt.Sprintf("🚚 <b>Entrega para você</b>\n%s\nLocal: %s", taskTitle(c), a.entregaLine(e))
	if l := a.link(c); l != "" {
		text += "\n" + l
	}
	msg := notify.Message{Text: text, Buttons: [][]notify.Button{{
		{Text: "👍 Aceitar", Data: CallbackEntregaAceitar + id},
		{Text: "🚶 A caminho", Data: CallbackEntregaACaminho + id},
		{Text: "✅ Realizada", Data: CallbackEntregaRealizada + id},
	}}}
	target := strconv.FormatInt(*lider.TelegramUserID, 10)
	a.enqueue(ctx, db.OutboxItem{GincanaID: a.Cfg.Gincana.ID, Channel: a.Channel, Target: target, Kind: "dm",
		Payload: mustMessage(msg), DedupKey: fmt.Sprintf("dm:entrega:%d:%d:%s", e.ID, liderID, target)})
}

// EntregaAction is what the assigned líder does with a delivery.
type EntregaAction string

const (
	ActionAceitar   EntregaAction = "aceitar"
	ActionACaminho  EntregaAction = "a_caminho"
	ActionRealizada EntregaAction = "realizada"
)

// LiderAction moves a delivery forward. Only the assigned líder (or
// Fechamento) may. When marking it done, the líder can report the outcome:
// points → Pontuada, otherwise Entregue; reported for Fechamento to confirm.
func (a *App) LiderAction(ctx context.Context, p db.Person, entregaID int64, action EntregaAction, points *int) (db.Entrega, error) {
	e, err := a.Store.GetEntrega(ctx, entregaID)
	if err != nil {
		return e, err
	}
	isFech := p.Actor().Has(config.RoleFechamento)
	if !isFech && (e.LiderID == nil || *e.LiderID != p.ID) {
		return e, fmt.Errorf("%w: essa entrega não é sua", ErrForbidden)
	}
	var from []string
	var to string
	switch action {
	case ActionAceitar:
		from, to = []string{EntregaAtribuida}, EntregaAceita
	case ActionACaminho:
		from, to = []string{EntregaAtribuida, EntregaAceita}, EntregaACaminho
	case ActionRealizada:
		from, to = []string{EntregaAtribuida, EntregaAceita, EntregaACaminho}, EntregaRealizada
	default:
		return e, fmt.Errorf("%w: ação %q", ErrInvalid, action)
	}
	if e.State == to {
		return e, nil // tapping the same button twice is harmless
	}
	e, err = a.Store.MoveEntrega(ctx, entregaID, from, to, nil, nil, a.Now())
	if err != nil {
		return e, err
	}
	c, err := a.card(ctx, e.TaskID)
	if err != nil {
		return e, err
	}
	a.toFechamento(ctx, c, fmt.Sprintf("entrega-%s:%d", to, e.ID), fmt.Sprintf("🚚 %s: entrega %s", esc(p.Name), strings.ToLower(EntregaStateName(to))), nil)
	if action == ActionRealizada {
		status := config.StatusEntregue
		if points != nil {
			status = config.StatusPontuada
		}
		// Best effort: the delivery is recorded either way, and the task may
		// already be in that status or reported by the setor.
		if _, err := a.ChangeStatus(ctx, p, e.TaskID, "", status, points, "entrega realizada"); err != nil {
			a.Log.Info("no outcome reported with the delivery", "err", err, "entrega", e.ID)
		}
	}
	return e, nil
}

// CancelEntrega cancels a delivery that hasn't happened. The setor that asked
// for it, or Fechamento, may.
func (a *App) CancelEntrega(ctx context.Context, p db.Person, entregaID int64) error {
	e, err := a.Store.GetEntrega(ctx, entregaID)
	if err != nil {
		return err
	}
	c, err := a.card(ctx, e.TaskID)
	if err != nil {
		return err
	}
	if !p.Actor().Has(config.RoleFechamento) && a.Rules.CanRequestEntrega(p.Actor(), ref(c)) != nil {
		return fmt.Errorf("%w: só o setor ou a Fechamento cancela", ErrForbidden)
	}
	if _, err := a.Store.MoveEntrega(ctx, entregaID, []string{EntregaSolicitada, EntregaAtribuida, EntregaAceita, EntregaACaminho}, EntregaCancelada, nil, nil, a.Now()); err != nil {
		return err
	}
	a.toFechamento(ctx, c, fmt.Sprintf("entrega-cancel:%d", e.ID), fmt.Sprintf("🚚 %s cancelou a entrega", esc(p.Name)), nil)
	if e.LiderID != nil && *e.LiderID != p.ID {
		a.dm(ctx, *e.LiderID, fmt.Sprintf("entrega-cancel:%d", e.ID), fmt.Sprintf("🚚 Entrega cancelada: %s", taskTitle(c)))
	}
	return nil
}

// SetAvailable records a líder's availability. Líderes set their own;
// Fechamento may set anyone's.
func (a *App) SetAvailable(ctx context.Context, p db.Person, personID int64, available bool) error {
	if personID != p.ID {
		if err := a.Rules.CanManage(p.Actor()); err != nil {
			return fmt.Errorf("%w: %v", ErrForbidden, err)
		}
	} else if !p.Actor().Has(config.RoleLiderGeral) && !p.Actor().Has(config.RoleLiderRua) {
		return fmt.Errorf("%w: só Líderes Gerais e de Rua", ErrForbidden)
	}
	return a.Store.SetAvailable(ctx, personID, available, a.Now())
}

// EntregasFor lists the deliveries a person should see: Fechamento all,
// líderes theirs, setores their setores'.
func (a *App) EntregasFor(ctx context.Context, p db.Person, activeOnly bool) ([]db.Entrega, error) {
	f := db.EntregaFilter{ActiveOnly: activeOnly}
	act := p.Actor()
	switch {
	case act.Has(config.RoleFechamento):
	case act.Has(config.RoleLiderGeral) || act.Has(config.RoleLiderRua):
		f.LiderID = p.ID
	default:
		f.Setores = a.VisibleSetores(p)
	}
	return a.Store.Entregas(ctx, a.Cfg.Gincana.ID, f)
}
