// Package app is the application service: every change from any channel
// (web panel, Telegram, Android app) goes through here, so the rules in
// docs/design.md §4 and §5 are enforced in one place.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/domain"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
)

// App holds what the service needs.
type App struct {
	Cfg     *config.Config
	Store   *db.Store
	Rules   *domain.Rules
	Now     func() time.Time
	Channel string // notification channel for chats and DMs
	Log     *slog.Logger
	// PublicURL is the panel's base URL, for links in messages ("" = no links).
	PublicURL string
}

// New returns an App for a config.
func New(cfg *config.Config, store *db.Store, channel string, log *slog.Logger) *App {
	return &App{Cfg: cfg, Store: store, Rules: domain.NewRules(cfg), Now: time.Now, Channel: channel, Log: log}
}

// Errors shown to people.
var (
	ErrNotFound  = errors.New("tarefa não encontrada")
	ErrForbidden = errors.New("sem permissão")
	ErrInvalid   = errors.New("dados inválidos")
)

// Callback data prefixes for Telegram buttons.
const (
	CallbackConfirm = "c:"
	CallbackReject  = "r:"
)

// StatusName returns a status's display name.
func (a *App) StatusName(id string) string {
	if s, ok := a.Cfg.Status(id); ok {
		return s.Name
	}
	return id
}

// FinishedStatuses are statuses after which a task no longer moves between setores.
func FinishedStatuses() []string {
	return []string{config.StatusEntregue, config.StatusPontuada, config.StatusNaoPontuada, config.StatusNaoEntregue}
}

// VisibleSetores returns the setores a person sees on the board, or nil for
// all. Fechamento and Líderes Gerais see everything; setor roles see theirs.
func (a *App) VisibleSetores(p db.Person) []string {
	act := p.Actor()
	if act.Has(config.RoleFechamento) || act.Has(config.RoleLiderGeral) || act.Has(config.RoleLiderRua) {
		return nil
	}
	out := []string{}
	for _, g := range p.Grants {
		s := g.Setor
		if g.Role == config.RoleMesa {
			s = a.Cfg.Permission(config.RoleMesa).Setor
		}
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func (a *App) card(ctx context.Context, taskID int64) (db.Card, error) {
	c, err := a.Store.Card(ctx, a.Cfg.Gincana.ID, taskID)
	if errors.Is(err, db.ErrNotFound) {
		return c, ErrNotFound
	}
	return c, err
}

func ref(c db.Card) domain.TaskRef {
	return domain.TaskRef{Setor: c.Setor, Lote: c.Lote, Status: c.Status}
}

// Option is a status someone may move a task to, and how.
type Option struct {
	ID, Name string
	Decision domain.Decision
	Score    bool
}

// Options lists the statuses a person may move a task to.
func (a *App) Options(p db.Person, c db.Card) []Option {
	var out []Option
	for _, s := range a.Cfg.Statuses {
		d, err := a.Rules.StatusChange(p.Actor(), ref(c), s.ID)
		if err == nil {
			out = append(out, Option{ID: s.ID, Name: s.Name, Decision: d, Score: s.Score})
		}
	}
	return out
}

// ChangeResult says what happened to a status change.
type ChangeResult struct {
	Decision domain.Decision
	Change   db.StatusChange
}

// ChangeStatus moves a task to `to`, directly or as a report, per the rules.
// seen is the status the person was looking at ("" to skip the check).
func (a *App) ChangeStatus(ctx context.Context, p db.Person, taskID int64, seen, to string, points *int, note string) (ChangeResult, error) {
	c, err := a.card(ctx, taskID)
	if err != nil {
		return ChangeResult{}, err
	}
	d, err := a.Rules.StatusChange(p.Actor(), ref(c), to)
	if err != nil {
		return ChangeResult{Decision: d}, fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	if err := a.Rules.ValidateScore(to, points); err != nil {
		return ChangeResult{Decision: d}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	st, _ := a.Cfg.Status(to)
	in := db.ChangeInput{TaskID: taskID, Seen: seen, To: to, Points: points, Note: strings.TrimSpace(note), PersonID: p.ID, Score: st.Score}

	var ch db.StatusChange
	if d == domain.Direct {
		ch, err = a.Store.ApplyStatus(ctx, in, a.Now())
	} else {
		ch, err = a.Store.Report(ctx, in, a.Now())
	}
	if err != nil {
		return ChangeResult{Decision: d}, err
	}
	a.notifyChange(ctx, c, ch, p, d)
	return ChangeResult{Decision: d, Change: ch}, nil
}

// Resolve confirms or rejects a pending report. Only Fechamento may.
func (a *App) Resolve(ctx context.Context, p db.Person, reportID int64, confirm bool, reason string) (db.StatusChange, error) {
	if err := a.Rules.CanConfirm(p.Actor()); err != nil {
		return db.StatusChange{}, fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	rep, err := a.Store.GetChange(ctx, reportID)
	if err != nil {
		return rep, err
	}
	c, err := a.card(ctx, rep.TaskID)
	if err != nil {
		return rep, err
	}
	reason = strings.TrimSpace(reason)
	ch, err := a.Store.Resolve(ctx, reportID, confirm, p.ID, reason, func(st string) bool {
		s, _ := a.Cfg.Status(st)
		return s.Score
	}, a.Now())
	if err != nil {
		return ch, err
	}

	verb, icon := "rejeitou", "❌"
	if confirm {
		verb, icon = "confirmou", "✅"
	}
	line := fmt.Sprintf("%s %s %s: %s", icon, esc(p.Name), verb, a.describe(ch))
	if !confirm && reason != "" {
		line += "\nMotivo: " + esc(reason)
	}
	a.toFechamento(ctx, c, fmt.Sprintf("res:%d", ch.ID), line, nil)
	if ch.PersonID != nil && *ch.PersonID != p.ID {
		a.dm(ctx, *ch.PersonID, fmt.Sprintf("res:%d", ch.ID), fmt.Sprintf("%s\n%s", taskTitle(c), line))
	}
	return ch, nil
}

// SetConteudo sets what a Lote task delivers.
func (a *App) SetConteudo(ctx context.Context, p db.Person, taskID int64, conteudo string) error {
	c, err := a.card(ctx, taskID)
	if err != nil {
		return err
	}
	if err := a.Rules.CanFillConteudo(p.Actor(), ref(c)); err != nil {
		return fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	conteudo = strings.TrimSpace(conteudo)
	if len([]rune(conteudo)) > 2000 {
		return fmt.Errorf("%w: conteúdo longo demais", ErrInvalid)
	}
	if conteudo == c.Conteudo {
		return nil
	}
	if err := a.Store.SetConteudo(ctx, taskID, conteudo, a.Now()); err != nil {
		return err
	}
	a.fichaChanged(ctx, c, "mudou o conteúdo")
	return nil
}

func mustMessage(m notify.Message) json.RawMessage {
	b, _ := json.Marshal(m)
	return b
}

// AssignSubsetor puts a task in a subsetor of its setor ("" to clear).
func (a *App) AssignSubsetor(ctx context.Context, p db.Person, taskID int64, subsetor string) error {
	c, err := a.card(ctx, taskID)
	if err != nil {
		return err
	}
	if err := a.Rules.CanAssignSubsetor(p.Actor(), ref(c)); err != nil {
		return fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	if subsetor != "" && !slices.Contains(a.Cfg.Setores[c.Setor].Subsetores, subsetor) {
		return fmt.Errorf("%w: %q não é subsetor de %s", ErrInvalid, subsetor, c.SetorName)
	}
	return a.Store.MoveTask(ctx, taskID, c.Setor, subsetor, a.Now())
}

// MoveSetor moves a task to another setor (Fechamento only).
func (a *App) MoveSetor(ctx context.Context, p db.Person, taskID int64, setor string) error {
	if err := a.Rules.CanManage(p.Actor()); err != nil {
		return fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	c, err := a.card(ctx, taskID)
	if err != nil {
		return err
	}
	if _, ok := a.Cfg.Setores[setor]; !ok {
		return fmt.Errorf("%w: setor %q", ErrInvalid, setor)
	}
	if setor == c.Setor {
		return nil
	}
	if err := a.Store.MoveTask(ctx, taskID, setor, "", a.Now()); err != nil {
		return err
	}
	line := fmt.Sprintf("↪️ %s moveu para %s (antes: %s)", esc(p.Name), esc(a.Cfg.Setores[setor].Name), esc(c.SetorName))
	a.toFechamento(ctx, c, fmt.Sprintf("move:%d:%d", c.ID, c.Version), line, nil)
	a.toChat(ctx, a.Cfg.Setores[setor].TelegramChat, c, fmt.Sprintf("move:%d:%d:new", c.ID, c.Version),
		fmt.Sprintf("↪️ %s\nAgora é do setor %s. %s", taskTitle(c), esc(a.Cfg.Setores[setor].Name), a.link(c)), nil)
	return nil
}

// RemapCategoria changes which setor handles a categoria from now on
// (Fechamento only). With moveOpen, the categoria's unfinished tasks move too.
func (a *App) RemapCategoria(ctx context.Context, p db.Person, categoriaID, setor, subsetor string, moveOpen bool) (moved int, err error) {
	if err := a.Rules.CanManage(p.Actor()); err != nil {
		return 0, fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	s, ok := a.Cfg.Setores[setor]
	if !ok {
		return 0, fmt.Errorf("%w: setor %q", ErrInvalid, setor)
	}
	if subsetor != "" && !slices.Contains(s.Subsetores, subsetor) {
		return 0, fmt.Errorf("%w: %q não é subsetor de %s", ErrInvalid, subsetor, s.Name)
	}
	if err := a.Store.SetCategoriaSetor(ctx, a.Cfg.Gincana.ID, categoriaID, setor, subsetor); err != nil {
		return 0, err
	}
	if moveOpen {
		moved, err = a.Store.MoveOpenTasks(ctx, a.Cfg.Gincana.ID, categoriaID, setor, subsetor, FinishedStatuses(), a.Now())
	}
	a.Log.Info("categoria remapped", "categoria", categoriaID, "setor", setor, "subsetor", subsetor, "moved", moved, "by", p.Name)
	return moved, err
}

// --- notifications ---

func (a *App) notifyChange(ctx context.Context, c db.Card, ch db.StatusChange, p db.Person, d domain.Decision) {
	if d == domain.Direct {
		a.toFechamento(ctx, c, fmt.Sprintf("chg:%d", ch.ID), fmt.Sprintf("🔁 %s: %s", esc(p.Name), a.describe(ch)), nil)
		return
	}
	buttons := [][]notify.Button{{
		{Text: "✅ Confirmar", Data: CallbackConfirm + strconv.FormatInt(ch.ID, 10)},
		{Text: "❌ Rejeitar", Data: CallbackReject + strconv.FormatInt(ch.ID, 10)},
	}}
	a.toFechamento(ctx, c, fmt.Sprintf("rep:%d", ch.ID), fmt.Sprintf("⏳ %s reporta: %s\nConfirmar?", esc(p.Name), a.describe(ch)), buttons)
}

func (a *App) describe(ch db.StatusChange) string {
	s := fmt.Sprintf("%s → <b>%s</b>", esc(a.StatusName(ch.From)), esc(a.StatusName(ch.To)))
	if ch.Points != nil {
		s += fmt.Sprintf(" (%d pts)", *ch.Points)
	}
	if ch.Note != "" {
		s += "\n“" + esc(ch.Note) + "”"
	}
	return s
}

func taskTitle(c db.Card) string {
	return fmt.Sprintf("<b>Tarefa %s — %s</b>", esc(c.NumberLabel), esc(c.Title))
}

// TaskURL is a task's page in the panel, or "" without a public URL.
func (a *App) TaskURL(taskID int64) string {
	if a.PublicURL == "" {
		return ""
	}
	return strings.TrimRight(a.PublicURL, "/") + "/tarefas/" + strconv.FormatInt(taskID, 10)
}

func (a *App) link(c db.Card) string {
	if u := a.TaskURL(c.ID); u != "" {
		return fmt.Sprintf(`<a href="%s">abrir no painel</a>`, esc(u))
	}
	return ""
}

// toFechamento posts about a task in the Fechamento chat, threaded under the
// task's original message there.
func (a *App) toFechamento(ctx context.Context, c db.Card, key, line string, buttons [][]notify.Button) {
	a.toChat(ctx, a.Cfg.Telegram.FechamentoChat, c, key, taskTitle(c)+"\n"+line, buttons)
}

func (a *App) toChat(ctx context.Context, chat int64, c db.Card, key, text string, buttons [][]notify.Button) {
	if chat == 0 {
		return
	}
	target := strconv.FormatInt(chat, 10)
	payload, _ := json.Marshal(notify.Message{Text: text, ReplyToTask: true, Buttons: buttons})
	tid := c.ID
	a.enqueue(ctx, db.OutboxItem{GincanaID: a.Cfg.Gincana.ID, Channel: a.Channel, Target: target, Kind: notify.OutboxTask, TaskID: &tid,
		Payload: payload, DedupKey: key + ":" + a.Channel + ":" + target})
}

// dm messages a person privately, if they linked Telegram.
func (a *App) dm(ctx context.Context, personID int64, key, text string) {
	p, err := a.Store.GetPerson(ctx, personID)
	if err != nil || p.TelegramUserID == nil {
		return
	}
	target := strconv.FormatInt(*p.TelegramUserID, 10)
	payload, _ := json.Marshal(notify.Message{Text: text})
	a.enqueue(ctx, db.OutboxItem{GincanaID: a.Cfg.Gincana.ID, Channel: a.Channel, Target: target, Kind: "dm",
		Payload: payload, DedupKey: "dm:" + key + ":" + target})
}

func (a *App) enqueue(ctx context.Context, it db.OutboxItem) {
	if _, err := a.Store.Enqueue(ctx, []db.OutboxItem{it}, a.Now()); err != nil {
		a.Log.Error("enqueue notification", "err", err, "key", it.DedupKey)
	}
}

func esc(s string) string { return html.EscapeString(s) }
