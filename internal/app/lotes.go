package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
)

// LoteView is a lote with its tasks and packing progress.
type LoteView struct {
	db.Lote
	Tasks     []db.Card
	Handed    int // Entregue à Fechamento (or later)
	Packed    int
	Checked   int
	Missing   int // tasks without conteúdo
	ReadyPct  int
	Delivered bool
}

// Lotes lists every lote with its tasks.
func (a *App) Lotes(ctx context.Context) ([]LoteView, error) {
	ls, err := a.Store.Lotes(ctx, a.Cfg.Gincana.ID)
	if err != nil {
		return nil, err
	}
	out := make([]LoteView, 0, len(ls))
	for _, l := range ls {
		v, err := a.loteView(ctx, l)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// Lote loads one lote with its tasks.
func (a *App) Lote(ctx context.Context, number int) (LoteView, error) {
	l, err := a.Store.GetLote(ctx, a.Cfg.Gincana.ID, number)
	if err != nil {
		return LoteView{}, err
	}
	return a.loteView(ctx, l)
}

func (a *App) loteView(ctx context.Context, l db.Lote) (LoteView, error) {
	tasks, err := a.Store.Cards(ctx, a.Cfg.Gincana.ID, db.BoardFilter{Lote: strconv.Itoa(l.Number)})
	if err != nil {
		return LoteView{}, err
	}
	v := LoteView{Lote: l, Tasks: tasks, Delivered: l.State != "aberto"}
	for _, t := range tasks {
		if t.Status != config.StatusPendente && t.Status != config.StatusAndamento && t.Status != config.StatusBuscaItem {
			v.Handed++
		}
		if t.Embalada {
			v.Packed++
		}
		if t.Conferida {
			v.Checked++
		}
		if strings.TrimSpace(t.Conteudo) == "" {
			v.Missing++
		}
	}
	if len(tasks) > 0 {
		v.ReadyPct = v.Checked * 100 / len(tasks)
	}
	return v, nil
}

// SetLoteInfo records a lote's time and place, announced in person to the
// Líderes Gerais right before the gincana. Fechamento or a Líder Geral may.
func (a *App) SetLoteInfo(ctx context.Context, p db.Person, number int, at *time.Time, place string) error {
	act := p.Actor()
	if !act.Has(config.RoleFechamento) && !act.Has(config.RoleLiderGeral) {
		return fmt.Errorf("%w: só a Fechamento ou um Líder Geral", ErrForbidden)
	}
	l, err := a.Store.GetLote(ctx, a.Cfg.Gincana.ID, number)
	if err != nil {
		return err
	}
	l.At, l.Place = at, strings.TrimSpace(place)
	return a.Store.SaveLote(ctx, l, a.Now())
}

// AssignLote sets who delivers the lote (one Líder Geral) and who transcribes
// its ficha (a Fechamento member). 0 clears.
func (a *App) AssignLote(ctx context.Context, p db.Person, number int, liderGeralID, responsavelID int64) error {
	if err := a.Rules.CanManage(p.Actor()); err != nil {
		return fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	l, err := a.Store.GetLote(ctx, a.Cfg.Gincana.ID, number)
	if err != nil {
		return err
	}
	l.LiderGeralID, err = a.personWithRole(ctx, liderGeralID, config.RoleLiderGeral)
	if err != nil {
		return err
	}
	l.ResponsavelID, err = a.personWithRole(ctx, responsavelID, config.RoleFechamento)
	if err != nil {
		return err
	}
	return a.Store.SaveLote(ctx, l, a.Now())
}

func (a *App) personWithRole(ctx context.Context, id int64, role string) (*int64, error) {
	if id == 0 {
		return nil, nil
	}
	p, err := a.Store.GetPerson(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("%w: pessoa %d", ErrInvalid, id)
	}
	if !p.Actor().Has(role) {
		return nil, fmt.Errorf("%w: %s não é %s", ErrInvalid, p.Name, roleName(role))
	}
	return &p.ID, nil
}

func roleName(role string) string {
	switch role {
	case config.RoleLiderGeral:
		return "Líder Geral"
	case config.RoleLiderRua:
		return "Líder de Rua"
	case config.RoleFechamento:
		return "da Fechamento"
	}
	return role
}

// SetPacking marks a Lote task packed and/or checked (Fechamento only).
// Checked implies packed.
func (a *App) SetPacking(ctx context.Context, p db.Person, taskID int64, embalada, conferida bool) error {
	if err := a.Rules.CanManage(p.Actor()); err != nil {
		return fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	c, err := a.card(ctx, taskID)
	if err != nil {
		return err
	}
	if c.Lote == 0 {
		return fmt.Errorf("%w: só tarefas de lote são embaladas", ErrInvalid)
	}
	if conferida && strings.TrimSpace(c.Conteudo) == "" {
		return fmt.Errorf("%w: preencha o conteúdo antes de conferir", ErrInvalid)
	}
	return a.Store.SetPacking(ctx, taskID, embalada || conferida, conferida, a.Now())
}

// FichaStates in order.
var FichaStates = []string{"rascunho", "transcrita", "assinada"}

// SetFichaState records where the Ficha de Lote is (Fechamento only).
func (a *App) SetFichaState(ctx context.Context, p db.Person, number int, state string) error {
	if err := a.Rules.CanManage(p.Actor()); err != nil {
		return fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	if !slices.Contains(FichaStates, state) {
		return fmt.Errorf("%w: estado da ficha %q", ErrInvalid, state)
	}
	l, err := a.Store.GetLote(ctx, a.Cfg.Gincana.ID, number)
	if err != nil {
		return err
	}
	l.FichaState = state
	return a.Store.SaveLote(ctx, l, a.Now())
}

// DeliverLote records that the lote was delivered: checked tasks become
// Entregue, the rest Não entregue (Fechamento only). Returns the counts.
func (a *App) DeliverLote(ctx context.Context, p db.Person, number int) (delivered, missed int, err error) {
	if err := a.Rules.CanManage(p.Actor()); err != nil {
		return 0, 0, fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	v, err := a.Lote(ctx, number)
	if err != nil {
		return 0, 0, err
	}
	if v.State != "aberto" {
		return 0, 0, fmt.Errorf("%w: o lote %d já foi entregue", ErrInvalid, number)
	}
	for _, t := range v.Tasks {
		if slices.Contains(FinishedStatuses(), t.Status) {
			continue
		}
		to := config.StatusNaoEntregue
		if t.Conferida {
			to = config.StatusEntregue
		}
		if _, err := a.Store.ApplyStatus(ctx, db.ChangeInput{TaskID: t.ID, To: to, PersonID: p.ID, Note: fmt.Sprintf("entrega do lote %d", number)}, a.Now()); err != nil {
			return delivered, missed, err
		}
		if to == config.StatusEntregue {
			delivered++
		} else {
			missed++
		}
	}
	v.Lote.State = "entregue"
	if err := a.Store.SaveLote(ctx, v.Lote, a.Now()); err != nil {
		return delivered, missed, err
	}
	a.toChatPlain(ctx, a.Cfg.Telegram.FechamentoChat, fmt.Sprintf("lote-entregue:%d", number),
		fmt.Sprintf("📦 <b>Lote %d entregue</b> por %s: %d tarefas entregues, %d não entregues.", number, esc(p.Name), delivered, missed))
	return delivered, missed, nil
}

// fichaChanged alerts the ficha's responsável and Fechamento when a lote's
// content changes after its ficha was transcribed: with "sem rasura", that
// means rewriting it.
func (a *App) fichaChanged(ctx context.Context, c db.Card, what string) {
	if c.Lote == 0 {
		return
	}
	l, err := a.Store.GetLote(ctx, a.Cfg.Gincana.ID, c.Lote)
	if err != nil || l.FichaState == "rascunho" {
		return
	}
	text := fmt.Sprintf("⚠️ <b>Ficha do Lote %d precisa ser refeita</b>: tarefa %s %s.", c.Lote, esc(c.NumberLabel), esc(what))
	key := fmt.Sprintf("ficha:%d:%d:%d", c.Lote, c.ID, a.Now().UnixNano())
	a.toChatPlain(ctx, a.Cfg.Telegram.FechamentoChat, key, text)
	if l.ResponsavelID != nil {
		a.dm(ctx, *l.ResponsavelID, key, text)
	}
}

// toChatPlain posts a message not threaded under any task.
func (a *App) toChatPlain(ctx context.Context, chat int64, key, text string) {
	if chat == 0 {
		return
	}
	target := strconv.FormatInt(chat, 10)
	a.enqueue(ctx, db.OutboxItem{GincanaID: a.Cfg.Gincana.ID, Channel: a.Channel, Target: target, Kind: "chat",
		Payload: mustMessage(notify.Message{Text: text}), DedupKey: key + ":" + a.Channel + ":" + target})
}
