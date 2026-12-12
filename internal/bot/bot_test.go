package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/app"
	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/db/dbtest"
	"github.com/linkisgrim/auto-task-sheet/internal/domain"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
	"github.com/linkisgrim/auto-task-sheet/internal/source"
)

var ctx = context.Background()

type fakeTG struct {
	mu          sync.Mutex
	sent        []string // "chat: text"
	edits       []string
	answers     []string
	editButtons [][][]notify.Button
	failSend    bool
}

func (f *fakeTG) Send(_ context.Context, chat string, m notify.Message, _ string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, chat+": "+m.Text)
	if f.failSend {
		return "", errors.New("down")
	}
	return "1", nil
}
func (f *fakeTG) EditMessage(_ context.Context, chat, id, text string, buttons [][]notify.Button) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.edits = append(f.edits, chat+"/"+id+": "+text)
	f.editButtons = append(f.editButtons, buttons)
	return nil
}
func (f *fakeTG) AnswerCallback(_ context.Context, id, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers = append(f.answers, text)
	return nil
}
func (f *fakeTG) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sent) == 0 {
		return ""
	}
	return f.sent[len(f.sent)-1]
}

type env struct {
	t     *testing.T
	b     *Bot
	tg    *fakeTG
	store *db.Store
	cfg   *config.Config
	srv   *httptest.Server
}

func newEnv(t *testing.T) *env {
	c, err := config.Load("../../config/liberato-2027.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := dbtest.New(t)
	s.SyncConfig(ctx, c)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	tg := &fakeTG{}
	b := &Bot{App: app.New(c, s, notify.ChannelTelegram, log), TG: tg, Secret: "s3cret", PublicURL: "https://painel.example/", Log: log}
	srv := httptest.NewServer(b)
	t.Cleanup(srv.Close)
	return &env{t: t, b: b, tg: tg, store: s, cfg: c, srv: srv}
}

func (e *env) post(update string, secret string) int {
	req, _ := http.NewRequest("POST", e.srv.URL, strings.NewReader(update))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	r.Body.Close()
	return r.StatusCode
}

func msg(chatType string, chat, from int64, text string) string {
	b, _ := json.Marshal(map[string]any{"update_id": 1, "message": map[string]any{
		"message_id": 5, "from": map[string]any{"id": from, "first_name": "X"}, "chat": map[string]any{"id": chat, "type": chatType}, "text": text}})
	return string(b)
}

func callback(from int64, data, text string) string {
	b, _ := json.Marshal(map[string]any{"update_id": 2, "callback_query": map[string]any{
		"id": "cb1", "from": map[string]any{"id": from}, "data": data,
		"message": map[string]any{"message_id": 77, "chat": map[string]any{"id": -1900, "type": "group"}, "text": text}}})
	return string(b)
}

func (e *env) person(name string, tg int64, grants ...domain.Grant) db.Person {
	id, err := e.store.CreatePerson(ctx, e.cfg.Gincana.ID, name, grants)
	if err != nil {
		e.t.Fatal(err)
	}
	if tg != 0 {
		e.store.Pool.Exec(ctx, `UPDATE person SET telegram_user_id = $2 WHERE id = $1`, id, tg)
	}
	p, _ := e.store.GetPerson(ctx, id)
	return p
}

func TestSecretAndBadRequests(t *testing.T) {
	e := newEnv(t)
	if got := e.post(msg("private", 1, 1, "/ajuda"), "wrong"); got != 403 {
		t.Errorf("wrong secret: %d", got)
	}
	if got := e.post("{", "s3cret"); got != 400 {
		t.Errorf("bad json: %d", got)
	}
	if got := e.post(`{"update_id":1}`, "s3cret"); got != 200 {
		t.Errorf("empty update: %d", got)
	}
	e.b.Secret = ""
	if got := e.post(msg("private", 1, 1, "/ajuda"), ""); got != 403 {
		t.Errorf("no secret configured must refuse everything: %d", got)
	}
}

func TestStartLinksTelegram(t *testing.T) {
	e := newEnv(t)
	p := e.person("Ana", 0, domain.Grant{Role: config.RoleLiderSetor, Setor: "artistica"})
	code, _ := e.store.CreateInvite(ctx, p.ID, time.Now().Add(time.Hour))

	e.post(msg("private", 4242, 4242, "/start "+code), "s3cret")
	if !strings.Contains(e.tg.last(), "Olá, <b>Ana</b>") {
		t.Fatalf("welcome: %q", e.tg.last())
	}
	got, err := e.store.PersonByTelegram(ctx, 4242)
	if err != nil || got.ID != p.ID {
		t.Fatalf("not linked: %v", err)
	}
	e.post(msg("private", 4242, 4242, "/start "+code), "s3cret")
	if !strings.Contains(e.tg.last(), "não vale mais") {
		t.Errorf("reused invite: %q", e.tg.last())
	}
	e.post(msg("private", 1, 1, "/start"), "s3cret")
	if !strings.Contains(e.tg.last(), "link do convite") {
		t.Errorf("start without code: %q", e.tg.last())
	}
	// Another invite, same Telegram account.
	p2 := e.person("Bia", 0, domain.Grant{Role: config.RoleFechamento})
	code2, _ := e.store.CreateInvite(ctx, p2.ID, time.Now().Add(time.Hour))
	e.post(msg("private", 4242, 4242, "/start "+code2), "s3cret")
	if !strings.Contains(e.tg.last(), "já está ligada a outra pessoa") {
		t.Errorf("telegram reuse: %q", e.tg.last())
	}
	// /start in a group is ignored.
	n := len(e.tg.sent)
	e.post(msg("group", -5, 4242, "/start x"), "s3cret")
	if len(e.tg.sent) != n {
		t.Error("/start in a group should be ignored")
	}
}

func TestPainelSendsLoginLink(t *testing.T) {
	e := newEnv(t)
	e.person("Ana", 777, domain.Grant{Role: config.RoleFechamento})
	e.post(msg("private", 777, 777, "/painel"), "s3cret")
	last := e.tg.last()
	if !strings.HasPrefix(last, "777: ") || !strings.Contains(last, "https://painel.example/entrar/") || !strings.Contains(last, "15 minutos") {
		t.Fatalf("login link: %q", last)
	}
	tok := last[strings.LastIndex(last, "/")+1:]
	if p, err := e.store.LoginTokenPerson(ctx, tok, time.Now()); err != nil || p.Name != "Ana" {
		t.Errorf("token: %v", err)
	}

	e.post(msg("group", -9, 777, "/painel@ats_bot"), "s3cret")
	if !strings.Contains(e.tg.last(), "no privado") {
		t.Errorf("painel in group: %q", e.tg.last())
	}
	e.post(msg("private", 1, 1, "/painel"), "s3cret")
	if !strings.Contains(e.tg.last(), "Não te conheço") {
		t.Errorf("stranger: %q", e.tg.last())
	}
	e.b.PublicURL = ""
	e.post(msg("private", 777, 777, "/painel"), "s3cret")
	if !strings.Contains(e.tg.last(), "não tem endereço") {
		t.Errorf("no public url: %q", e.tg.last())
	}
}

func TestHelpAndUnknown(t *testing.T) {
	e := newEnv(t)
	e.post(msg("private", 1, 1, "/ajuda"), "s3cret")
	if !strings.Contains(e.tg.last(), "/painel") {
		t.Errorf("help: %q", e.tg.last())
	}
	e.post(msg("private", 1, 1, "/qualquer"), "s3cret")
	if !strings.Contains(e.tg.last(), "Comandos") {
		t.Errorf("unknown in private gets help: %q", e.tg.last())
	}
	n := len(e.tg.sent)
	e.post(msg("group", -1, 1, "/qualquer"), "s3cret")
	e.post(msg("group", -1, 1, "texto normal"), "s3cret")
	if len(e.tg.sent) != n {
		t.Error("groups: unknown commands and chatter are ignored")
	}
	// A failing reply doesn't break the webhook.
	e.tg.failSend = true
	if got := e.post(msg("private", 1, 1, "/ajuda"), "s3cret"); got != 200 {
		t.Errorf("reply failure: %d", got)
	}
}

func task(t *testing.T, e *env, n int) int64 {
	r, err := e.store.RecordListing(ctx, e.cfg.Gincana.ID, source.Listing{OrganizerID: fmt.Sprint("o", n), Number: n, NumberLabel: fmt.Sprint(n), Title: "T", Link: "l"},
		db.Placement{Setor: "artistica"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return r.TaskID
}

func TestPlacar(t *testing.T) {
	e := newEnv(t)
	a, b, c := task(t, e, 1), task(t, e, 2), task(t, e, 3)
	e.store.Pool.Exec(ctx, `UPDATE task SET status = 'pontuada', points = 300, max_points = 400 WHERE id = $1`, a)
	e.store.Pool.Exec(ctx, `UPDATE task SET status = 'nao_pont', max_points = 100 WHERE id = $1`, b)
	e.store.Pool.Exec(ctx, `UPDATE task SET status = 'entregue' WHERE id = $1`, c)
	e.post(msg("group", -1, 1, "/placar"), "s3cret")
	last := e.tg.last()
	for _, want := range []string{"🏆 <b>Placar</b>", "Artística: <b>300</b> / 500 (60%) · 1 aguardando nota", "Rua: <b>0</b>", "Total: <b>300</b> / 500 · 1 tarefas aguardando nota"} {
		if !strings.Contains(last, want) {
			t.Errorf("placar missing %q:\n%s", want, last)
		}
	}
}

func TestConfirmButtons(t *testing.T) {
	e := newEnv(t)
	lider := e.person("Leo", 100, domain.Grant{Role: config.RoleLiderSetor, Setor: "artistica"})
	e.person("Fê", 900, domain.Grant{Role: config.RoleFechamento})
	id := task(t, e, 10)
	res, err := e.b.App.ChangeStatus(ctx, lider, id, "", "pontuada", func() *int { v := 250; return &v }(), "")
	if err != nil {
		t.Fatal(err)
	}
	data := fmt.Sprint(app.CallbackConfirm, res.Change.ID)

	// The líder can't confirm their own report.
	e.post(callback(100, data, "Tarefa 10"), "s3cret")
	if e.tg.answers[len(e.tg.answers)-1] != "Só a Fechamento confirma relatos." {
		t.Errorf("líder: %v", e.tg.answers)
	}
	// A stranger.
	e.post(callback(5, data, "x"), "s3cret")
	if !strings.Contains(e.tg.answers[len(e.tg.answers)-1], "Não te conheço") {
		t.Errorf("stranger: %v", e.tg.answers)
	}

	e.post(callback(900, data, "Tarefa 10 <b>"), "s3cret")
	if e.tg.answers[len(e.tg.answers)-1] != "Confirmado ✅" {
		t.Fatalf("confirm: %v", e.tg.answers)
	}
	if len(e.tg.edits) != 1 || !strings.Contains(e.tg.edits[0], "-1900/77: Tarefa 10 &lt;b&gt;") || !strings.Contains(e.tg.edits[0], "✅ Confirmado por Fê") {
		t.Errorf("edit: %v", e.tg.edits)
	}
	c, _ := e.store.Card(ctx, e.cfg.Gincana.ID, id)
	if c.Status != "pontuada" || *c.Points != 250 {
		t.Errorf("task: %+v", c)
	}
	// Tapping again: already resolved, buttons removed anyway.
	e.post(callback(900, data, "Tarefa 10"), "s3cret")
	if e.tg.answers[len(e.tg.answers)-1] != "Esse relato já foi resolvido." || len(e.tg.edits) != 2 {
		t.Errorf("double tap: %v %v", e.tg.answers, e.tg.edits)
	}

	// Reject.
	res2, _ := e.b.App.ChangeStatus(ctx, lider, id, "", "nao_pont", nil, "")
	e.post(callback(900, fmt.Sprint(app.CallbackReject, res2.Change.ID), "x"), "s3cret")
	if e.tg.answers[len(e.tg.answers)-1] != "Rejeitado ❌" || !strings.Contains(e.tg.edits[len(e.tg.edits)-1], "❌ Rejeitado por Fê") {
		t.Errorf("reject: %v %v", e.tg.answers, e.tg.edits)
	}
	ch, _ := e.store.GetChange(ctx, res2.Change.ID)
	if ch.RejectReason != "rejeitado pelo Telegram" {
		t.Errorf("reason: %q", ch.RejectReason)
	}

	// Stale: the task moved after the report.
	res3, _ := e.b.App.ChangeStatus(ctx, lider, id, "", "nao_pont", nil, "")
	e.store.Pool.Exec(ctx, `UPDATE task SET status = 'entregue' WHERE id = $1`, id)
	e.post(callback(900, fmt.Sprint(app.CallbackConfirm, res3.Change.ID), "x"), "s3cret")
	if !strings.Contains(e.tg.answers[len(e.tg.answers)-1], "mudou desde o relato") {
		t.Errorf("stale: %v", e.tg.answers)
	}

	for _, d := range []string{"x:1", "c:abc"} {
		e.post(callback(900, d, "x"), "s3cret")
	}
	if a := e.tg.answers; a[len(a)-2] != "Botão desconhecido." || a[len(a)-1] != "Botão inválido." {
		t.Errorf("bad buttons: %v", a[len(a)-2:])
	}
	// Unknown report id.
	e.post(callback(900, "c:999999", "x"), "s3cret")
	if a := e.tg.answers; a[len(a)-1] != "Deu erro aqui. Tente pelo painel." {
		t.Errorf("unknown report: %v", a[len(a)-1])
	}
}

func TestAvisoButton(t *testing.T) {
	e := newEnv(t)
	fech := e.person("Fê", 900, domain.Grant{Role: config.RoleFechamento})
	e.person("Gui", 300, domain.Grant{Role: config.RoleLiderGeral})
	id, _, err := e.b.App.SendAviso(ctx, fech, "Reunião", false, app.AvisoTarget{All: true})
	if err != nil {
		t.Fatal(err)
	}
	e.post(callback(300, fmt.Sprint(app.CallbackAviso, id), "Reunião"), "s3cret")
	if e.tg.answers[len(e.tg.answers)-1] != "Ciente 👍" || !strings.Contains(e.tg.edits[0], "👍 Ciente") {
		t.Errorf("ack: %v %v", e.tg.answers, e.tg.edits)
	}
	rs, _ := e.store.AvisoRecipients(ctx, id)
	if rs[0].AckedAt == nil {
		t.Error("not recorded")
	}
	// Not a recipient (the sender), stranger, bad id.
	e.post(callback(900, fmt.Sprint(app.CallbackAviso, id), "x"), "s3cret")
	e.post(callback(5, fmt.Sprint(app.CallbackAviso, id), "x"), "s3cret")
	e.post(callback(300, app.CallbackAviso+"x", "x"), "s3cret")
	a := e.tg.answers
	if a[len(a)-3] != "Esse aviso não é para você." || !strings.Contains(a[len(a)-2], "Não te conheço") || a[len(a)-1] != "Botão inválido." {
		t.Errorf("errors: %v", a[len(a)-3:])
	}
}

func TestEntregaButtons(t *testing.T) {
	e := newEnv(t)
	fech := e.person("Fê", 900, domain.Grant{Role: config.RoleFechamento})
	lider := e.person("Leo", 100, domain.Grant{Role: config.RoleLiderSetor, Setor: "artistica"})
	lg := e.person("Gui", 300, domain.Grant{Role: config.RoleLiderGeral})
	e.person("Gabi", 301, domain.Grant{Role: config.RoleLiderGeral})
	id := task(t, e, 20)
	ent, err := e.b.App.RequestEntrega(ctx, lider, id, "Quadra", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.b.App.AssignEntrega(ctx, fech, ent.ID, lg.ID); err != nil {
		t.Fatal(err)
	}
	press := func(from int64, data string) string {
		e.post(callback(from, data, "Entrega para você"), "s3cret")
		return e.tg.answers[len(e.tg.answers)-1]
	}
	if got := press(301, fmt.Sprint(app.CallbackEntregaAceitar, ent.ID)); got != "Essa entrega não é sua." {
		t.Errorf("other LG: %q", got)
	}
	if got := press(300, fmt.Sprint(app.CallbackEntregaAceitar, ent.ID)); got != "Aceita" {
		t.Fatalf("accept: %q", got)
	}
	// After accepting, the remaining steps stay as buttons.
	last := e.tg.editButtons[len(e.tg.editButtons)-1]
	if len(last) != 1 || len(last[0]) != 2 || !strings.Contains(e.tg.edits[len(e.tg.edits)-1], "Situação: <b>Aceita</b>") {
		t.Errorf("buttons after accept: %v", last)
	}
	press(300, fmt.Sprint(app.CallbackEntregaACaminho, ent.ID))
	if last := e.tg.editButtons[len(e.tg.editButtons)-1]; len(last[0]) != 1 {
		t.Errorf("buttons a caminho: %v", last)
	}
	if got := press(300, fmt.Sprint(app.CallbackEntregaRealizada, ent.ID)); got != "Realizada" {
		t.Errorf("done: %q", got)
	}
	if last := e.tg.editButtons[len(e.tg.editButtons)-1]; last != nil {
		t.Errorf("no buttons once done: %v", last)
	}
	if got := press(300, fmt.Sprint(app.CallbackEntregaACaminho, ent.ID)); got != "Essa entrega já mudou. Veja no painel." {
		t.Errorf("stale: %q", got)
	}
	if got := press(5, fmt.Sprint(app.CallbackEntregaAceitar, ent.ID)); !strings.Contains(got, "Não te conheço") {
		t.Errorf("stranger: %q", got)
	}
	if got := press(300, app.CallbackEntregaAceitar+"x"); got != "Botão inválido." {
		t.Errorf("bad id: %q", got)
	}
	if got := press(300, app.CallbackEntregaAceitar+"99999"); got != "Deu erro aqui. Tente pelo painel." {
		t.Errorf("unknown: %q", got)
	}
	// The delivery reported "Entregue" for Fechamento to confirm.
	c, _ := e.store.Card(ctx, e.cfg.Gincana.ID, id)
	if c.PendingTo != "entregue" {
		t.Errorf("report: %+v", c)
	}
}

func TestPlacarText(t *testing.T) {
	got := PlacarText(nil)
	if !strings.Contains(got, "Total: <b>0</b>") || strings.Contains(got, "aguardando") {
		t.Errorf("empty placar: %q", got)
	}
}
