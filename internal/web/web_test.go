package web

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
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

const catArt = "d81abdbc46a5f2c4484509cc1e92890d"

type env struct {
	t     *testing.T
	srv   *httptest.Server
	app   *app.App
	store *db.Store
	cfg   *config.Config
	hub   *Hub
}

func newEnv(t *testing.T) *env {
	t.Helper()
	c, err := config.Load("../../config/liberato-2027.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := dbtest.New(t)
	if err := s.SyncConfig(ctx, c); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := app.New(c, s, notify.ChannelTelegram, log)
	hub := &Hub{Pool: s.Pool, GincanaID: c.Gincana.ID, Log: log}
	hctx, cancel := context.WithCancel(ctx)
	go hub.Run(hctx)
	ws := &Server{App: a, Hub: hub, Log: log, Extra: map[string]http.Handler{
		"POST /hook": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "hooked") }),
	}}
	srv := httptest.NewServer(ws.Handler())
	t.Cleanup(func() { srv.Close(); cancel() })
	return &env{t: t, srv: srv, app: a, store: s, cfg: c, hub: hub}
}

func (e *env) person(name string, grants ...domain.Grant) db.Person {
	e.t.Helper()
	id, err := e.store.CreatePerson(ctx, e.cfg.Gincana.ID, name, grants)
	if err != nil {
		e.t.Fatal(err)
	}
	p, _ := e.store.GetPerson(ctx, id)
	return p
}

func (e *env) task(n, lote int) int64 {
	e.t.Helper()
	r, err := e.store.RecordListing(ctx, e.cfg.Gincana.ID, source.Listing{OrganizerID: fmt.Sprint("o", n), Number: n, NumberLabel: fmt.Sprintf("%03d", n),
		Title: fmt.Sprintf("TAREFA %d", n), CategoriaID: catArt, Link: "https://b/x"}, db.Placement{CategoriaID: catArt, Setor: "artistica"}, time.Now())
	if err != nil {
		e.t.Fatal(err)
	}
	pts := 400
	e.store.RecordParse(ctx, r.RevisionID, source.Parsed{Body: "Façam <b>isso</b>.", DeliveryText: "Lote", MaxPoints: &pts, Lote: lote}, source.ParseOK, "", time.Now())
	return r.TaskID
}

// client is a browser with a cookie jar, sending same-origin headers.
type client struct {
	e  *env
	hc *http.Client
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, hc: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// login creates a session for p through an invite, like a real person would.
func (e *env) login(p db.Person) *client {
	e.t.Helper()
	c := e.client()
	code, err := e.store.CreateInvite(ctx, p.ID, time.Now().Add(time.Hour))
	if err != nil {
		e.t.Fatal(err)
	}
	resp := c.do("POST", "/convite/"+code, nil, false)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/quadro" {
		e.t.Fatalf("login: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	return c
}

type resp struct {
	*http.Response
	body string
}

func (c *client) do(method, path string, form url.Values, hx bool) resp {
	c.e.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, _ := http.NewRequest(method, c.e.srv.URL+path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if method != "GET" {
		req.Header.Set("Origin", c.e.srv.URL)
	}
	if hx {
		req.Header.Set("HX-Request", "true")
	}
	r, err := c.hc.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	return resp{r, string(b)}
}

func (r resp) toast() (kind, msg string) {
	var v struct {
		Toast struct{ Kind, Msg string } `json:"toast"`
	}
	json.Unmarshal([]byte(r.Header.Get("HX-Trigger")), &v)
	return v.Toast.Kind, v.Toast.Msg
}

var (
	gFech  = domain.Grant{Role: config.RoleFechamento}
	gLider = domain.Grant{Role: config.RoleLiderSetor, Setor: "artistica"}
	gRua   = domain.Grant{Role: config.RoleLiderSetor, Setor: "rua"}
	gLG    = domain.Grant{Role: config.RoleLiderGeral}
)

func TestLoggedOut(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	if r := c.do("GET", "/quadro", nil, false); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/entrar" {
		t.Errorf("board logged out: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	if r := c.do("GET", "/quadro/colunas", nil, true); r.StatusCode != http.StatusUnauthorized || r.Header.Get("HX-Redirect") != "/entrar" {
		t.Errorf("htmx logged out: %d", r.StatusCode)
	}
	if r := c.do("GET", "/entrar", nil, false); r.StatusCode != 200 || !strings.Contains(r.body, "/painel") {
		t.Errorf("login info: %d", r.StatusCode)
	}
	// A stale cookie is just logged out.
	u, _ := url.Parse(e.srv.URL)
	c.hc.Jar.SetCookies(u, []*http.Cookie{{Name: sessionCookie, Value: "stale"}})
	if r := c.do("GET", "/quadro", nil, false); r.StatusCode != http.StatusSeeOther {
		t.Errorf("stale cookie: %d", r.StatusCode)
	}
}

func TestInviteFlowSurvivesLinkPreviews(t *testing.T) {
	e := newEnv(t)
	p := e.person("Ana", gFech)
	code, _ := e.store.CreateInvite(ctx, p.ID, time.Now().Add(time.Hour))
	c := e.client()
	// Telegram fetches the link for a preview: GET must not use the invite.
	for range 2 {
		r := c.do("GET", "/convite/"+code, nil, false)
		if r.StatusCode != 200 || !strings.Contains(r.body, "Entrar como <strong>Ana</strong>") {
			t.Fatalf("invite page: %d %s", r.StatusCode, r.body)
		}
	}
	if r := c.do("POST", "/convite/"+code, nil, false); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("redeem: %d", r.StatusCode)
	}
	if r := c.do("GET", "/quadro", nil, false); r.StatusCode != 200 || !strings.Contains(r.body, "Ana") {
		t.Errorf("logged in board: %d", r.StatusCode)
	}
	// Used up.
	if r := e.client().do("GET", "/convite/"+code, nil, false); r.StatusCode != 404 || !strings.Contains(r.body, "já foi usado") {
		t.Errorf("used invite page: %d", r.StatusCode)
	}
	if r := e.client().do("POST", "/convite/"+code, nil, false); r.StatusCode != 404 {
		t.Errorf("used invite redeem: %d", r.StatusCode)
	}
	// Logout ends the session.
	if r := c.do("POST", "/sair", nil, false); r.StatusCode != http.StatusSeeOther {
		t.Errorf("logout: %d", r.StatusCode)
	}
	if r := c.do("GET", "/quadro", nil, false); r.StatusCode != http.StatusSeeOther {
		t.Errorf("after logout: %d", r.StatusCode)
	}
}

func TestLoginTokenFlow(t *testing.T) {
	e := newEnv(t)
	p := e.person("Bia", gLider)
	tok, _ := e.store.CreateLoginToken(ctx, p.ID, time.Now().Add(10*time.Minute))
	c := e.client()
	if r := c.do("GET", "/entrar/"+tok, nil, false); r.StatusCode != 200 || !strings.Contains(r.body, "Bia") {
		t.Fatalf("token page: %d", r.StatusCode)
	}
	if r := c.do("POST", "/entrar/"+tok, nil, false); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("redeem: %d", r.StatusCode)
	}
	if r := e.client().do("POST", "/entrar/"+tok, nil, false); r.StatusCode != 404 {
		t.Errorf("reuse: %d", r.StatusCode)
	}
	expired, _ := e.store.CreateLoginToken(ctx, p.ID, time.Now().Add(-time.Minute))
	if r := e.client().do("GET", "/entrar/"+expired, nil, false); r.StatusCode != 404 || !strings.Contains(r.body, "expirou") {
		t.Errorf("expired: %d", r.StatusCode)
	}
	if r := e.client().do("GET", "/entrar/nope", nil, false); !strings.Contains(r.body, "Link inválido") {
		t.Errorf("invalid: %s", r.body)
	}
}

func TestBoardVisibilityAndFilters(t *testing.T) {
	e := newEnv(t)
	a := e.task(10, 0)
	b := e.task(11, 2)
	e.store.MoveTask(ctx, b, "rua", "", time.Now())

	fech := e.login(e.person("Fê", gFech))
	r := fech.do("GET", "/quadro", nil, false)
	if r.StatusCode != 200 || !strings.Contains(r.body, "TAREFA 10") || !strings.Contains(r.body, "TAREFA 11") {
		t.Fatalf("fechamento sees all: %d", r.StatusCode)
	}
	for _, col := range []string{"Pendente", "Em andamento", "Entregue à Fechamento", "Não entregue"} {
		if !strings.Contains(r.body, col) {
			t.Errorf("missing column %q", col)
		}
	}
	if !strings.Contains(r.body, `<option value="2">Lote 2</option>`) {
		t.Error("lote filter should list lote 2")
	}

	lider := e.login(e.person("Leo", gLider))
	r = lider.do("GET", "/quadro", nil, false)
	if !strings.Contains(r.body, "TAREFA 10") || strings.Contains(r.body, "TAREFA 11") {
		t.Errorf("líder sees only their setor")
	}
	if r := lider.do("GET", "/quadro/colunas?setor=rua", nil, true); strings.Contains(r.body, "TAREFA 11") {
		t.Error("filtering to another setor must not reveal it")
	}

	tests := map[string][]string{
		"lote=2":      {"TAREFA 11"},
		"lote=fora":   {"TAREFA 10"},
		"setor=rua":   {"TAREFA 11"},
		"pendentes=1": {},
	}
	for q, want := range tests {
		r := fech.do("GET", "/quadro/colunas?"+q, nil, true)
		got := strings.Count(r.body, `<article class="card`)
		if got != len(want) {
			t.Errorf("%s: %d cards, want %d", q, got, len(want))
		}
		for _, w := range want {
			if !strings.Contains(r.body, w) {
				t.Errorf("%s: missing %s", q, w)
			}
		}
		if !strings.Contains(r.body, `hx-get="/quadro/colunas?`+q) {
			t.Errorf("%s: live refresh must keep the filter", q)
		}
	}
	if r := fech.do("GET", "/quadro/colunas?lote=dois", nil, true); r.StatusCode != 400 {
		t.Errorf("bad filter: %d", r.StatusCode)
	}
	if r := fech.do("GET", "/quadro?lote=dois", nil, false); r.StatusCode != 400 {
		t.Errorf("bad filter page: %d", r.StatusCode)
	}
	if r := fech.do("GET", "/", nil, false); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/quadro" {
		t.Errorf("root redirect: %d", r.StatusCode)
	}
	// Each card says where it may be dropped.
	r = lider.do("GET", "/quadro/colunas", nil, true)
	if !strings.Contains(r.body, `data-allowed="[&#34;andamento&#34;,&#34;busca_item&#34;,&#34;entregue&#34;,&#34;pontuada&#34;,&#34;nao_pont&#34;]"`) {
		t.Errorf("allowed drops not rendered: %s", r.body[:min(len(r.body), 400)])
	}
	_ = a
}

func TestDragOnBoard(t *testing.T) {
	e := newEnv(t)
	id := e.task(20, 0)
	lider := e.login(e.person("Leo", gLider))

	r := lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id), url.Values{"to": {"andamento"}, "seen": {"pendente"}, "view": {"board"}}, true)
	if kind, msg := r.toast(); r.StatusCode != 200 || kind != "ok" || msg != "Status alterado." {
		t.Fatalf("drag: %d %s %s", r.StatusCode, kind, msg)
	}
	if !strings.Contains(r.body, `id="board"`) {
		t.Error("a board drag gets the board back")
	}
	c, _ := e.store.Card(ctx, e.cfg.Gincana.ID, id)
	if c.Status != "andamento" {
		t.Errorf("status = %s", c.Status)
	}

	// Dropping into Pontuada with points: a report.
	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id), url.Values{"to": {"pontuada"}, "seen": {"andamento"}, "points": {"300"}, "view": {"board"}}, true)
	if _, msg := r.toast(); msg != "Enviado para a Fechamento confirmar." || !strings.Contains(r.body, "⏳ Leo: Pontuada (300)") {
		t.Errorf("report: %s", msg)
	}

	// A forbidden drop: error toast, board re-rendered so the card snaps back.
	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id), url.Values{"to": {"nao_entregue"}, "seen": {"andamento"}, "view": {"board"}}, true)
	if kind, msg := r.toast(); r.StatusCode != 200 || kind != "err" || !strings.Contains(msg, "Fechamento") || !strings.Contains(r.body, `id="board"`) {
		t.Errorf("forbidden drop: %d %s %s", r.StatusCode, kind, msg)
	}
	// Bad points.
	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id), url.Values{"to": {"pontuada"}, "points": {"muitos"}, "view": {"board"}}, true)
	if kind, msg := r.toast(); kind != "err" || !strings.Contains(msg, "não é um número") {
		t.Errorf("bad points: %s %s", kind, msg)
	}
	// Stale view: somebody else moved it.
	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id), url.Values{"to": {"busca_item"}, "seen": {"pendente"}, "view": {"board"}}, true)
	if kind, msg := r.toast(); kind != "err" || !strings.Contains(msg, "recarregue") {
		t.Errorf("stale: %s %s", kind, msg)
	}
	// Without htmx: plain form posts redirect, errors are plain.
	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id), url.Values{"to": {"busca_item"}}, false)
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != fmt.Sprintf("/tarefas/%d", id) {
		t.Errorf("plain post: %d", r.StatusCode)
	}
	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id), url.Values{"to": {"nao_entregue"}}, false)
	if r.StatusCode != http.StatusForbidden {
		t.Errorf("plain forbidden: %d", r.StatusCode)
	}
	if r := lider.do("POST", "/tarefas/99999/status", url.Values{"to": {"andamento"}}, true); r.StatusCode != 404 {
		t.Errorf("missing task via htmx: %d", r.StatusCode)
	}
	if r := lider.do("POST", "/tarefas/99999/status", url.Values{"to": {"andamento"}, "view": {"board"}}, true); r.StatusCode != 200 || !strings.Contains(r.body, `id="board"`) {
		t.Errorf("missing task from the board refreshes the board: %d", r.StatusCode)
	}
	if r := lider.do("POST", "/tarefas/abc/status", url.Values{}, true); r.StatusCode != 404 {
		t.Errorf("bad id: %d", r.StatusCode)
	}
}

func TestTaskPage(t *testing.T) {
	e := newEnv(t)
	id := e.task(30, 1)
	lider := e.login(e.person("Leo", gLider))
	r := lider.do("GET", fmt.Sprintf("/tarefas/%d", id), nil, false)
	if r.StatusCode != 200 {
		t.Fatal(r.StatusCode)
	}
	for _, want := range []string{"TAREFA 30", "Lote 1", "Façam &lt;b&gt;isso&lt;/b&gt;.", "Conteúdo da entrega", "Entregue à Fechamento (vai para a Fechamento confirmar)", "Subsetor"} {
		if !strings.Contains(r.body, want) {
			t.Errorf("task page missing %q", want)
		}
	}
	if strings.Contains(r.body, `name="setor"`) {
		t.Error("only Fechamento moves tasks between setores")
	}

	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/conteudo", id), url.Values{"conteudo": {"1 vídeo em pendrive"}}, true)
	if _, msg := r.toast(); msg != "Conteúdo salvo." || !strings.Contains(r.body, "1 vídeo em pendrive") || !strings.Contains(r.body, `id="task"`) {
		t.Errorf("conteúdo: %s", msg)
	}
	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/subsetor", id), url.Values{"subsetor": {"midias"}}, true)
	if _, msg := r.toast(); msg != "Subsetor alterado." {
		t.Errorf("subsetor: %s", msg)
	}
	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/setor", id), url.Values{"setor": {"rua"}}, true)
	if kind, _ := r.toast(); kind != "err" {
		t.Error("líder can't move setor")
	}
	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id), url.Values{"to": {"andamento"}, "note": {"bora"}}, true)
	if !strings.Contains(r.body, "“bora”") {
		t.Error("history should show the note")
	}
	if r := lider.do("GET", fmt.Sprintf("/tarefas/%d?partial=1", id), nil, true); strings.Contains(r.body, "<html") || !strings.Contains(r.body, `id="task"`) {
		t.Error("partial refresh should return only the task body")
	}

	fech := e.login(e.person("Fê", gFech))
	r = fech.do("POST", fmt.Sprintf("/tarefas/%d/setor", id), url.Values{"setor": {"rua"}}, true)
	if _, msg := r.toast(); msg != "Tarefa movida." {
		t.Errorf("move: %s", msg)
	}
	for _, path := range []string{"/tarefas/99999", "/tarefas/x"} {
		if r := fech.do("GET", path, nil, false); r.StatusCode != 404 {
			t.Errorf("%s: %d", path, r.StatusCode)
		}
	}
	for _, path := range []string{"conteudo", "subsetor", "setor"} {
		if r := fech.do("POST", "/tarefas/x/"+path, url.Values{}, true); r.StatusCode != 404 {
			t.Errorf("bad id %s: %d", path, r.StatusCode)
		}
	}
}

func TestConfirmPage(t *testing.T) {
	e := newEnv(t)
	id := e.task(40, 0)
	id2 := e.task(41, 0)
	lider := e.login(e.person("Leo", gLider))
	lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id), url.Values{"to": {"pontuada"}, "points": {"350"}}, true)
	lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id2), url.Values{"to": {"entregue"}}, true)

	if r := lider.do("GET", "/confirmar", nil, false); r.StatusCode != 403 {
		t.Errorf("líder on confirm page: %d", r.StatusCode)
	}
	fech := e.login(e.person("Fê", gFech))
	r := fech.do("GET", "/confirmar", nil, false)
	if r.StatusCode != 200 || !strings.Contains(r.body, "Leo reporta") || !strings.Contains(r.body, "(350 pts de 400)") || !strings.Contains(r.body, `<span class="badge">2</span>`) {
		t.Fatalf("confirm page: %d", r.StatusCode)
	}
	c, _ := e.store.Card(ctx, e.cfg.Gincana.ID, id)
	r = fech.do("POST", fmt.Sprintf("/relatos/%d/confirmar", c.PendingID), nil, true)
	if _, msg := r.toast(); msg != "Confirmado." || strings.Contains(r.body, "TAREFA 40") || !strings.Contains(r.body, "TAREFA 41") {
		t.Errorf("confirm: %s", msg)
	}
	c2, _ := e.store.Card(ctx, e.cfg.Gincana.ID, id2)
	r = fech.do("POST", fmt.Sprintf("/relatos/%d/rejeitar", c2.PendingID), url.Values{"motivo": {"ainda não"}}, true)
	if _, msg := r.toast(); msg != "Rejeitado." || !strings.Contains(r.body, "Nada para confirmar") {
		t.Errorf("reject: %s", msg)
	}
	// Already resolved.
	r = fech.do("POST", fmt.Sprintf("/relatos/%d/confirmar", c.PendingID), nil, true)
	if kind, _ := r.toast(); kind != "err" {
		t.Error("double confirm should error")
	}
	if r := fech.do("POST", fmt.Sprintf("/relatos/%d/confirmar", c.PendingID), nil, false); r.StatusCode != 409 {
		t.Errorf("double confirm plain: %d", r.StatusCode)
	}
	if r := fech.do("POST", "/relatos/1/aprovar", nil, true); r.StatusCode != 404 {
		t.Errorf("bad action: %d", r.StatusCode)
	}
	if r := lider.do("POST", "/relatos/1/confirmar", nil, true); r.StatusCode != 200 {
		t.Errorf("líder resolving gets a toast: %d", r.StatusCode)
	}
	if r := fech.do("GET", "/confirmar", nil, true); strings.Contains(r.body, "<html") {
		t.Error("htmx refresh returns only the list")
	}
	// Plain form confirm redirects.
	lider.do("POST", fmt.Sprintf("/tarefas/%d/status", id2), url.Values{"to": {"entregue"}}, true)
	c2, _ = e.store.Card(ctx, e.cfg.Gincana.ID, id2)
	if r := fech.do("POST", fmt.Sprintf("/relatos/%d/confirmar", c2.PendingID), nil, false); r.StatusCode != http.StatusSeeOther {
		t.Errorf("plain confirm: %d", r.StatusCode)
	}
}

func TestCategoriasAdmin(t *testing.T) {
	e := newEnv(t)
	lider := e.login(e.person("Leo", gLider))
	if r := lider.do("GET", "/admin/categorias", nil, false); r.StatusCode != 403 {
		t.Errorf("líder: %d", r.StatusCode)
	}
	fech := e.login(e.person("Fê", gFech))
	r := fech.do("GET", "/admin/categorias", nil, false)
	if r.StatusCode != 200 || !strings.Contains(r.body, "Caças (Objetos)") || !strings.Contains(r.body, `value="diversas/objetos"`) {
		t.Fatalf("categorias: %d", r.StatusCode)
	}
	const cacas = "0094e9a3bd9ce1038f9c009b6e31b24b"
	r = fech.do("POST", "/admin/categorias/"+cacas, url.Values{"destino": {"diversas/objetos"}, "mover": {"1"}}, false)
	if r.StatusCode != http.StatusSeeOther || !strings.HasPrefix(r.Header.Get("Location"), "/admin/categorias?ok=") {
		t.Errorf("remap: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	cat, _ := e.store.Categoria(ctx, e.cfg.Gincana.ID, cacas)
	if cat.Setor != "diversas" || cat.Subsetor != "objetos" {
		t.Errorf("mapping: %+v", cat)
	}
	if r := fech.do("POST", "/admin/categorias/"+cacas, url.Values{"destino": {"teatro"}}, false); r.StatusCode != 422 {
		t.Errorf("bad setor: %d", r.StatusCode)
	}
	if r := lider.do("POST", "/admin/categorias/"+cacas, url.Values{"destino": {"rua"}}, false); r.StatusCode != 403 {
		t.Errorf("líder remap: %d", r.StatusCode)
	}
}

func TestCrossSiteRequestsAreBlocked(t *testing.T) {
	e := newEnv(t)
	id := e.task(50, 0)
	fech := e.login(e.person("Fê", gFech))
	// blocked reports whether the origin check stopped the request (the
	// handler itself may still refuse it for other reasons).
	blocked := func(headers map[string]string) bool {
		req, _ := http.NewRequest("POST", fmt.Sprintf("%s/tarefas/%d/status", e.srv.URL, id), strings.NewReader("to=andamento"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		r, err := fech.hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		return r.StatusCode == http.StatusForbidden && strings.Contains(string(b), "outra origem")
	}
	cases := []struct {
		name    string
		headers map[string]string
		blocked bool
	}{
		{"no origin info", nil, true},
		{"foreign origin", map[string]string{"Origin": "https://evil.example"}, true},
		{"cross-site fetch", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": e.srv.URL}, true},
		{"same-site fetch", map[string]string{"Sec-Fetch-Site": "same-site"}, true},
		{"same-origin fetch", map[string]string{"Sec-Fetch-Site": "same-origin"}, false},
		{"matching origin", map[string]string{"Origin": e.srv.URL}, false},
	}
	for _, c := range cases {
		if got := blocked(c.headers); got != c.blocked {
			t.Errorf("%s: blocked = %v", c.name, got)
		}
	}
	// Extra routes (webhooks) aren't browser forms and skip the check.
	r, _ := http.Post(e.srv.URL+"/hook", "text/plain", nil)
	b, _ := io.ReadAll(r.Body)
	if string(b) != "hooked" {
		t.Errorf("extra route: %d %s", r.StatusCode, b)
	}
}

func TestLiveEvents(t *testing.T) {
	e := newEnv(t)
	id := e.task(60, 0)
	fech := e.login(e.person("Fê", gFech))

	req, _ := http.NewRequest("GET", e.srv.URL+"/eventos", nil)
	sctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req = req.WithContext(sctx)
	r, err := fech.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content type %q", r.Header.Get("Content-Type"))
	}
	lines := bufio.NewScanner(r.Body)
	lines.Scan() // retry:
	// Give the hub a moment to LISTEN, then change the task in the database.
	got := make(chan string, 1)
	go func() {
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), "data: ") {
				got <- strings.TrimPrefix(lines.Text(), "data: ")
				return
			}
		}
	}()
	deadline := time.After(8 * time.Second)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case v := <-got:
			if v != fmt.Sprint(id) {
				t.Errorf("event for task %s, want %d", v, id)
			}
			return
		case <-tick.C:
			e.store.Pool.Exec(ctx, `UPDATE task SET version = version + 1 WHERE id = $1`, id)
		case <-deadline:
			t.Fatal("no live event received")
		}
	}
}

func TestHubDropsSlowSubscribersAndUnsubscribes(t *testing.T) {
	h := &Hub{}
	ch, cancel := h.Subscribe()
	for i := range 100 { // more than the buffer: must not block
		h.Publish(int64(i))
	}
	if len(ch) != cap(ch) {
		t.Errorf("buffer %d/%d", len(ch), cap(ch))
	}
	cancel()
	h.Publish(1)
	if len(h.subs) != 0 {
		t.Error("unsubscribe")
	}
}

func TestHubReconnects(t *testing.T) {
	s := dbtest.New(t)
	h := &Hub{Pool: s.Pool, GincanaID: "g", Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	hctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { h.Run(hctx); close(done) }()
	time.Sleep(100 * time.Millisecond)
	// Kill the listening connection: the hub must survive and stop cleanly.
	s.Pool.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE query LIKE 'LISTEN%' AND pid <> pg_backend_pid()`)
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("hub didn't stop")
	}
}

func TestHealthAndStatic(t *testing.T) {
	e := newEnv(t)
	r, _ := http.Get(e.srv.URL + "/healthz")
	if r.StatusCode != 200 {
		t.Errorf("healthz: %d", r.StatusCode)
	}
	r, _ = http.Get(e.srv.URL + "/static/vendor/htmx-2.0.4.min.js")
	if r.StatusCode != 200 || !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("vendor: %d %s", r.StatusCode, r.Header.Get("Cache-Control"))
	}
	r, _ = http.Get(e.srv.URL + "/static/app.js")
	if r.StatusCode != 200 || r.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("app.js: %d %s", r.StatusCode, r.Header.Get("Cache-Control"))
	}
	e.store.Close()
	r, _ = http.Get(e.srv.URL + "/healthz")
	if r.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("healthz with database down: %d", r.StatusCode)
	}
}

func TestEventsWithoutHub(t *testing.T) {
	e := newEnv(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ws := &Server{App: e.app, Log: log}
	srv := httptest.NewServer(ws.Handler())
	defer srv.Close()
	p := e.person("Fê", gFech)
	tok, _ := e.store.CreateSession(ctx, p.ID, time.Now(), time.Hour)
	req, _ := http.NewRequest("GET", srv.URL+"/eventos", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: tok})
	r, _ := http.DefaultClient.Do(req)
	if r.StatusCode != http.StatusNotImplemented {
		t.Errorf("no hub: %d", r.StatusCode)
	}
}
