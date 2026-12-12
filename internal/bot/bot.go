// Package bot handles the Telegram webhook: onboarding (/start with an
// invite), web login links (/painel), the placar, and Fechamento's
// Confirmar / Rejeitar buttons.
package bot

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/app"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
)

// Telegram is what the bot needs from the Bot API.
type Telegram interface {
	Send(ctx context.Context, chatID string, msg notify.Message, replyTo string) (string, error)
	EditMessage(ctx context.Context, chatID, messageID, text string, buttons [][]notify.Button) error
	AnswerCallback(ctx context.Context, callbackID, text string) error
}

// Bot is the webhook handler.
type Bot struct {
	App       *app.App
	TG        Telegram
	Secret    string // X-Telegram-Bot-Api-Secret-Token
	PublicURL string // panel URL, for login links
	LoginTTL  time.Duration
	Log       *slog.Logger
}

// Update is the subset of a Telegram update we use.
type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message"`
	Callback *struct {
		ID      string   `json:"id"`
		From    User     `json:"from"`
		Message *Message `json:"message"`
		Data    string   `json:"data"`
	} `json:"callback_query"`
}

// Message is a Telegram message.
type Message struct {
	MessageID int64 `json:"message_id"`
	From      *User `json:"from"`
	Chat      struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	Text string `json:"text"`
}

// User is a Telegram user.
type User struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
}

func (b *Bot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	got := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if b.Secret == "" || subtle.ConstantTimeCompare([]byte(got), []byte(b.Secret)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var u Update
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&u); err != nil {
		http.Error(w, "bad update", http.StatusBadRequest)
		return
	}
	// Answer Telegram quickly and never ask for a retry: every action here is
	// either idempotent or reports its own outcome to the person.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 25*time.Second)
	defer cancel()
	switch {
	case u.Callback != nil:
		b.callback(ctx, u)
	case u.Message != nil && strings.HasPrefix(u.Message.Text, "/"):
		b.command(ctx, u.Message)
	}
	w.WriteHeader(http.StatusOK)
}

func (b *Bot) reply(ctx context.Context, m *Message, text string) {
	if _, err := b.TG.Send(ctx, strconv.FormatInt(m.Chat.ID, 10), notify.Message{Text: text}, ""); err != nil {
		b.Log.Warn("bot reply failed", "err", err)
	}
}

func (b *Bot) command(ctx context.Context, m *Message) {
	fields := strings.Fields(m.Text)
	cmd, _, _ := strings.Cut(fields[0], "@") // /cmd@BotName in groups
	arg := ""
	if len(fields) > 1 {
		arg = fields[1]
	}
	private := m.Chat.Type == "private"
	switch cmd {
	case "/start":
		if private {
			b.start(ctx, m, arg)
		}
	case "/painel":
		if private {
			b.painel(ctx, m)
		} else {
			b.reply(ctx, m, "Mande /painel para mim no privado: o link de acesso é pessoal.")
		}
	case "/placar":
		b.placar(ctx, m)
	case "/ajuda", "/help":
		b.reply(ctx, m, helpText)
	default:
		if private {
			b.reply(ctx, m, helpText)
		}
	}
}

const helpText = `Comandos:
/painel — link para entrar no painel (só no privado)
/placar — pontuação por setor
/ajuda — esta mensagem`

func (b *Bot) start(ctx context.Context, m *Message, code string) {
	if code == "" || m.From == nil {
		b.reply(ctx, m, "Olá! Para usar o bot, abra o link do convite que a Fechamento mandou para você.")
		return
	}
	p, err := b.App.Store.RedeemInvite(ctx, code, &m.From.ID, b.App.Now())
	switch {
	case errors.Is(err, db.ErrTGInUse):
		b.reply(ctx, m, "Esta conta do Telegram já está ligada a outra pessoa. Fale com a Fechamento.")
		return
	case errors.Is(err, db.ErrUsed), errors.Is(err, db.ErrExpired), errors.Is(err, db.ErrNotFound):
		b.reply(ctx, m, "Este convite não vale mais (já usado ou expirado). Peça outro para a Fechamento.")
		return
	case err != nil:
		b.Log.Error("redeem invite", "err", err)
		b.reply(ctx, m, "Deu erro aqui. Tente de novo em instantes.")
		return
	}
	b.Log.Info("telegram linked", "person", p.Name)
	b.reply(ctx, m, fmt.Sprintf("Olá, <b>%s</b>! Sua conta está ligada. Você vai receber aqui o que for só seu (confirmações, entregas).\n\n%s",
		html.EscapeString(p.Name), helpText))
}

func (b *Bot) person(ctx context.Context, telegramID int64) (db.Person, error) {
	return b.App.Store.PersonByTelegram(ctx, telegramID)
}

func (b *Bot) painel(ctx context.Context, m *Message) {
	if m.From == nil {
		return
	}
	p, err := b.person(ctx, m.From.ID)
	if err != nil {
		b.reply(ctx, m, "Não te conheço ainda. Abra o link do seu convite primeiro.")
		return
	}
	if b.PublicURL == "" {
		b.reply(ctx, m, "O painel ainda não tem endereço configurado.")
		return
	}
	ttl := b.LoginTTL
	if ttl == 0 {
		ttl = 15 * time.Minute
	}
	tok, err := b.App.Store.CreateLoginToken(ctx, p.ID, b.App.Now().Add(ttl))
	if err != nil {
		b.Log.Error("login token", "err", err)
		b.reply(ctx, m, "Deu erro aqui. Tente de novo em instantes.")
		return
	}
	link := strings.TrimRight(b.PublicURL, "/") + "/entrar/" + tok
	b.reply(ctx, m, fmt.Sprintf("Seu link de acesso (vale por %d minutos, uma vez):\n%s", int(ttl.Minutes()), html.EscapeString(link)))
}

func (b *Bot) placar(ctx context.Context, m *Message) {
	rows, err := b.App.Store.Placar(ctx, b.App.Cfg.Gincana.ID)
	if err != nil {
		b.Log.Error("placar", "err", err)
		return
	}
	b.reply(ctx, m, PlacarText(rows))
}

// PlacarText renders the scoreboard.
func PlacarText(rows []db.PlacarRow) string {
	var sb strings.Builder
	sb.WriteString("🏆 <b>Placar</b>\n")
	total, max, waiting := 0, 0, 0
	for _, r := range rows {
		fmt.Fprintf(&sb, "%s: <b>%d</b>", html.EscapeString(r.SetorName), r.Obtained)
		if r.Max > 0 {
			fmt.Fprintf(&sb, " / %d (%d%%)", r.Max, r.Obtained*100/r.Max)
		}
		if r.Waiting > 0 {
			fmt.Fprintf(&sb, " · %d aguardando nota", r.Waiting)
		}
		sb.WriteString("\n")
		total, max, waiting = total+r.Obtained, max+r.Max, waiting+r.Waiting
	}
	fmt.Fprintf(&sb, "\nTotal: <b>%d</b>", total)
	if max > 0 {
		fmt.Fprintf(&sb, " / %d", max)
	}
	if waiting > 0 {
		fmt.Fprintf(&sb, " · %d tarefas aguardando nota", waiting)
	}
	return sb.String()
}

func (b *Bot) callback(ctx context.Context, u Update) {
	cb := u.Callback
	answer := func(text string) {
		if err := b.TG.AnswerCallback(ctx, cb.ID, text); err != nil {
			b.Log.Warn("answer callback", "err", err)
		}
	}
	var confirm bool
	var rest string
	switch {
	case strings.HasPrefix(cb.Data, app.CallbackAviso):
		b.ackAviso(ctx, u, answer)
		return
	case strings.HasPrefix(cb.Data, app.CallbackEntregaAceitar), strings.HasPrefix(cb.Data, app.CallbackEntregaACaminho),
		strings.HasPrefix(cb.Data, app.CallbackEntregaRealizada):
		b.entregaAction(ctx, u, answer)
		return
	case strings.HasPrefix(cb.Data, app.CallbackConfirm):
		confirm, rest = true, strings.TrimPrefix(cb.Data, app.CallbackConfirm)
	case strings.HasPrefix(cb.Data, app.CallbackReject):
		rest = strings.TrimPrefix(cb.Data, app.CallbackReject)
	default:
		answer("Botão desconhecido.")
		return
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		answer("Botão inválido.")
		return
	}
	p, err := b.person(ctx, cb.From.ID)
	if err != nil {
		answer("Não te conheço. Abra o link do seu convite primeiro.")
		return
	}
	reason := ""
	if !confirm {
		reason = "rejeitado pelo Telegram"
	}
	ch, err := b.App.Resolve(ctx, p, id, confirm, reason)
	switch {
	case errors.Is(err, app.ErrForbidden):
		answer("Só a Fechamento confirma relatos.")
		return
	case errors.Is(err, db.ErrNoPending):
		answer("Esse relato já foi resolvido.")
	case errors.Is(err, db.ErrConflict):
		answer("A tarefa mudou desde o relato. Veja no painel.")
		return
	case err != nil:
		b.Log.Error("resolve from telegram", "err", err)
		answer("Deu erro aqui. Tente pelo painel.")
		return
	default:
		if confirm {
			answer("Confirmado ✅")
		} else {
			answer("Rejeitado ❌")
		}
	}
	// Remove the buttons so nobody taps them again, keeping the text.
	if cb.Message != nil {
		line := "\n\n✅ Resolvido."
		if ch.Resolution == "confirmed" {
			line = "\n\n✅ Confirmado por " + html.EscapeString(p.Name)
		} else if ch.Resolution == "rejected" {
			line = "\n\n❌ Rejeitado por " + html.EscapeString(p.Name)
		}
		chat := strconv.FormatInt(cb.Message.Chat.ID, 10)
		msgID := strconv.FormatInt(cb.Message.MessageID, 10)
		if err := b.TG.EditMessage(ctx, chat, msgID, html.EscapeString(cb.Message.Text)+line, nil); err != nil {
			b.Log.Warn("edit message", "err", err)
		}
	}
}

func (b *Bot) edit(ctx context.Context, cbMsg *Message, line string, buttons [][]notify.Button) {
	if cbMsg == nil {
		return
	}
	chat := strconv.FormatInt(cbMsg.Chat.ID, 10)
	msgID := strconv.FormatInt(cbMsg.MessageID, 10)
	if err := b.TG.EditMessage(ctx, chat, msgID, html.EscapeString(cbMsg.Text)+"\n\n"+line, buttons); err != nil {
		b.Log.Warn("edit message", "err", err)
	}
}

func (b *Bot) ackAviso(ctx context.Context, u Update, answer func(string)) {
	cb := u.Callback
	id, err := strconv.ParseInt(strings.TrimPrefix(cb.Data, app.CallbackAviso), 10, 64)
	if err != nil {
		answer("Botão inválido.")
		return
	}
	p, err := b.person(ctx, cb.From.ID)
	if err != nil {
		answer("Não te conheço. Abra o link do seu convite primeiro.")
		return
	}
	if err := b.App.AckAviso(ctx, p, id); err != nil {
		answer("Esse aviso não é para você.")
		return
	}
	answer("Ciente 👍")
	b.edit(ctx, cb.Message, "👍 Ciente", nil)
}

func (b *Bot) entregaAction(ctx context.Context, u Update, answer func(string)) {
	cb := u.Callback
	var action app.EntregaAction
	var rest string
	switch {
	case strings.HasPrefix(cb.Data, app.CallbackEntregaAceitar):
		action, rest = app.ActionAceitar, strings.TrimPrefix(cb.Data, app.CallbackEntregaAceitar)
	case strings.HasPrefix(cb.Data, app.CallbackEntregaACaminho):
		action, rest = app.ActionACaminho, strings.TrimPrefix(cb.Data, app.CallbackEntregaACaminho)
	default:
		action, rest = app.ActionRealizada, strings.TrimPrefix(cb.Data, app.CallbackEntregaRealizada)
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		answer("Botão inválido.")
		return
	}
	p, err := b.person(ctx, cb.From.ID)
	if err != nil {
		answer("Não te conheço. Abra o link do seu convite primeiro.")
		return
	}
	e, err := b.App.LiderAction(ctx, p, id, action, nil)
	switch {
	case errors.Is(err, app.ErrForbidden):
		answer("Essa entrega não é sua.")
		return
	case errors.Is(err, db.ErrConflict):
		answer("Essa entrega já mudou. Veja no painel.")
		return
	case err != nil:
		b.Log.Error("entrega from telegram", "err", err)
		answer("Deu erro aqui. Tente pelo painel.")
		return
	}
	answer(app.EntregaStateName(e.State))
	sid := strconv.FormatInt(e.ID, 10)
	var buttons [][]notify.Button
	switch e.State {
	case app.EntregaAceita:
		buttons = [][]notify.Button{{{Text: "🚶 A caminho", Data: app.CallbackEntregaACaminho + sid}, {Text: "✅ Realizada", Data: app.CallbackEntregaRealizada + sid}}}
	case app.EntregaACaminho:
		buttons = [][]notify.Button{{{Text: "✅ Realizada", Data: app.CallbackEntregaRealizada + sid}}}
	}
	line := "Situação: <b>" + app.EntregaStateName(e.State) + "</b>"
	if e.State == app.EntregaRealizada {
		line += "\nSe já souber a nota, informe no painel ou mande para a Fechamento."
	}
	b.edit(ctx, cb.Message, line, buttons)
}
