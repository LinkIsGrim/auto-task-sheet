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

// CallbackAviso is the prefix of the "Ciente" button.
const CallbackAviso = "av:"

// AvisoTarget says who receives an aviso. Everyone matching any field gets it.
type AvisoTarget struct {
	All     bool
	Setores []string // setor roles (and Mesa for its setor)
	Roles   []string
}

// Describe summarizes the target for people.
func (a *App) describeTarget(t AvisoTarget) string {
	if t.All {
		return "Todos"
	}
	var parts []string
	if len(t.Setores) > 0 {
		var names []string
		for _, s := range t.Setores {
			names = append(names, a.Cfg.Setores[s].Name)
		}
		parts = append(parts, "Setores: "+strings.Join(names, ", "))
	}
	if len(t.Roles) > 0 {
		var names []string
		for _, r := range t.Roles {
			names = append(names, RoleLabel(r))
		}
		parts = append(parts, strings.Join(names, ", "))
	}
	return strings.Join(parts, " · ")
}

// RoleLabel returns a role's display name (plural, for avisos).
func RoleLabel(role string) string {
	switch role {
	case config.RoleLiderSetor:
		return "Líderes de Setor"
	case config.RoleFechamentoSetor:
		return "Fechamentos de Setor"
	case config.RoleMesa:
		return "Mesa"
	case config.RoleLiderGeral:
		return "Líderes Gerais"
	case config.RoleLiderRua:
		return "Líderes de Rua"
	case config.RoleFechamento:
		return "Fechamento"
	}
	return role
}

func (a *App) matches(p db.Person, t AvisoTarget) bool {
	if t.All {
		return true
	}
	for _, g := range p.Grants {
		if slices.Contains(t.Roles, g.Role) {
			return true
		}
		setor := g.Setor
		if g.Role == config.RoleMesa {
			setor = a.Cfg.Permission(config.RoleMesa).Setor
		}
		if setor != "" && slices.Contains(t.Setores, setor) {
			return true
		}
	}
	return false
}

// SendAviso sends a notice to the tool's users (Fechamento only). Returns how
// many people got it.
func (a *App) SendAviso(ctx context.Context, p db.Person, text string, urgent bool, t AvisoTarget) (int64, int, error) {
	if err := a.Rules.CanManage(p.Actor()); err != nil {
		return 0, 0, fmt.Errorf("%w: %v", ErrForbidden, err)
	}
	text = strings.TrimSpace(text)
	if text == "" || len([]rune(text)) > 2000 {
		return 0, 0, fmt.Errorf("%w: escreva o aviso (até 2000 caracteres)", ErrInvalid)
	}
	for _, s := range t.Setores {
		if _, ok := a.Cfg.Setores[s]; !ok {
			return 0, 0, fmt.Errorf("%w: setor %q", ErrInvalid, s)
		}
	}
	for _, r := range t.Roles {
		if !slices.Contains(config.Roles, r) {
			return 0, 0, fmt.Errorf("%w: papel %q", ErrInvalid, r)
		}
	}
	people, err := a.Store.ListPeople(ctx, a.Cfg.Gincana.ID)
	if err != nil {
		return 0, 0, err
	}
	var recipients []db.Person
	for _, q := range people {
		if !q.Disabled && q.ID != p.ID && a.matches(q, t) {
			recipients = append(recipients, q)
		}
	}
	if len(recipients) == 0 {
		return 0, 0, fmt.Errorf("%w: ninguém recebe esse aviso", ErrInvalid)
	}
	ids := make([]int64, len(recipients))
	for i, r := range recipients {
		ids[i] = r.ID
	}
	id, err := a.Store.CreateAviso(ctx, a.Cfg.Gincana.ID, text, urgent, a.describeTarget(t), p.ID, ids, a.Now())
	if err != nil {
		return 0, 0, err
	}
	head := "📣 <b>Aviso da Fechamento</b>"
	if urgent {
		head = "🚨 <b>AVISO URGENTE da Fechamento</b>"
	}
	msg := notify.Message{Text: fmt.Sprintf("%s\n\n%s\n\n— %s", head, esc(text), esc(p.Name)),
		Buttons: [][]notify.Button{{{Text: "👍 Ciente", Data: CallbackAviso + strconv.FormatInt(id, 10)}}}}
	for _, r := range recipients {
		if r.TelegramUserID == nil {
			continue
		}
		target := strconv.FormatInt(*r.TelegramUserID, 10)
		a.enqueue(ctx, db.OutboxItem{GincanaID: a.Cfg.Gincana.ID, Channel: a.Channel, Target: target, Kind: "dm",
			Payload: mustMessage(msg), DedupKey: fmt.Sprintf("aviso:%d:%s", id, target)})
	}
	return id, len(recipients), nil
}

// AckAviso records that a person saw an aviso.
func (a *App) AckAviso(ctx context.Context, p db.Person, avisoID int64) error {
	return a.Store.AckAviso(ctx, avisoID, p.ID, a.Now())
}

// --- reminders, run by /tick ---

// Reminder windows.
const (
	LoteReminderBefore     = 30 * time.Minute
	EntregaEscalationAfter = 10 * time.Minute
)

// Reminders sends what's due: lotes closing soon, deliveries nobody took,
// lotes still without a time once the gincana started. Each reminder is
// deduplicated, so running this every minute is safe. Returns how many were
// newly queued.
func (a *App) Reminders(ctx context.Context) (int, error) {
	now := a.Now()
	n := 0
	lotes, err := a.Lotes(ctx)
	if err != nil {
		return 0, err
	}
	for _, l := range lotes {
		if l.State != "aberto" {
			continue
		}
		if l.At == nil {
			if !now.Before(a.Cfg.Gincana.Start) && len(l.Tasks) > 0 {
				// Once an hour until someone fills it in.
				key := fmt.Sprintf("lote-sem-hora:%d:%s", l.Number, now.UTC().Format("2006010215"))
				n += a.remind(ctx, a.Cfg.Telegram.FechamentoChat, key,
					fmt.Sprintf("⏰ O <b>Lote %d</b> ainda não tem horário. Os Líderes Gerais sabem: registre no painel.", l.Number))
			}
			continue
		}
		left := l.At.Sub(now)
		if left <= 0 || left > LoteReminderBefore {
			continue
		}
		var problems []string
		notHanded := len(l.Tasks) - l.Handed
		if notHanded > 0 {
			problems = append(problems, fmt.Sprintf("%d não entregues à Fechamento", notHanded))
		}
		if l.Missing > 0 {
			problems = append(problems, fmt.Sprintf("%d sem conteúdo", l.Missing))
		}
		if p := len(l.Tasks) - l.Packed; p > 0 {
			problems = append(problems, fmt.Sprintf("%d não embaladas", p))
		}
		if c := len(l.Tasks) - l.Checked; c > 0 {
			problems = append(problems, fmt.Sprintf("%d não conferidas", c))
		}
		if l.FichaState == "rascunho" {
			problems = append(problems, "ficha não transcrita")
		}
		status := "tudo pronto ✅"
		if len(problems) > 0 {
			status = strings.Join(problems, ", ")
		}
		text := fmt.Sprintf("⏰ <b>Lote %d</b> às %s (em %d min)%s: %s", l.Number, l.At.In(a.Cfg.Location).Format("15:04"),
			int(left.Round(time.Minute).Minutes()), placeSuffix(l.Place), status)
		key := fmt.Sprintf("lote-lembrete:%d:%d", l.Number, l.At.Unix())
		n += a.remind(ctx, a.Cfg.Telegram.FechamentoChat, key, text)
		if l.LiderGeralID != nil {
			a.dm(ctx, *l.LiderGeralID, key, text)
		}
		if l.ResponsavelID != nil {
			a.dm(ctx, *l.ResponsavelID, key, text)
		}
		// Setores with tasks not yet handed over hear about it too.
		late := map[string][]string{}
		for _, t := range l.Tasks {
			if t.Status == config.StatusPendente || t.Status == config.StatusAndamento || t.Status == config.StatusBuscaItem {
				late[t.Setor] = append(late[t.Setor], t.NumberLabel)
			}
		}
		for setor, nums := range late {
			n += a.remind(ctx, a.Cfg.Setores[setor].TelegramChat, key+":"+setor,
				fmt.Sprintf("⏰ <b>Lote %d</b> às %s: faltam entregar à Fechamento as tarefas %s.", l.Number,
					l.At.In(a.Cfg.Location).Format("15:04"), strings.Join(nums, ", ")))
		}
	}

	entregas, err := a.Store.Entregas(ctx, a.Cfg.Gincana.ID, db.EntregaFilter{ActiveOnly: true})
	if err != nil {
		return n, err
	}
	for _, e := range entregas {
		if e.State == EntregaSolicitada && now.Sub(e.CreatedAt) >= EntregaEscalationAfter {
			n += a.remind(ctx, a.Cfg.Telegram.FechamentoChat, fmt.Sprintf("entrega-sem-lider:%d", e.ID),
				fmt.Sprintf("🚚 A entrega da tarefa %s (%s) está há %d min sem Líder Geral.", esc(e.TaskNumber), esc(e.Place),
					int(now.Sub(e.CreatedAt).Minutes())))
		}
	}
	return n, nil
}

func placeSuffix(place string) string {
	if place == "" {
		return ""
	}
	return ", " + esc(place)
}

func (a *App) remind(ctx context.Context, chat int64, key, text string) int {
	if chat == 0 {
		return 0
	}
	target := strconv.FormatInt(chat, 10)
	n, err := a.Store.Enqueue(ctx, []db.OutboxItem{{GincanaID: a.Cfg.Gincana.ID, Channel: a.Channel, Target: target, Kind: "chat",
		Payload: mustMessage(notify.Message{Text: text}), DedupKey: "lembrete:" + key + ":" + target}}, a.Now())
	if err != nil {
		a.Log.Error("enqueue reminder", "err", err)
	}
	return n
}
