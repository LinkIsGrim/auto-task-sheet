package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
)

func TestLotePages(t *testing.T) {
	e := newEnv(t)
	a := e.task(10, 1)
	b := e.task(11, 1)
	lg := e.person("Gui", gLG)
	fechP := e.person("Fê", gFech)
	fech := e.login(fechP)
	lider := e.login(e.person("Leo", gLider))

	r := fech.do("GET", "/lotes", nil, false)
	if r.StatusCode != 200 || !strings.Contains(r.body, "Lote 1") || !strings.Contains(r.body, "sem horário") {
		t.Fatalf("lotes: %d", r.StatusCode)
	}

	// A Líder Geral records the time and place announced to them.
	lgc := e.login(lg)
	r = lgc.do("POST", "/lotes/1/info", url.Values{"at": {"10:30"}, "place": {"Ginásio"}}, true)
	if kind, msg := r.toast(); kind != "ok" || !strings.Contains(r.body, `value="2027-04-10T10:30"`) {
		t.Errorf("info: %s %s", kind, msg)
	}
	if r := lgc.do("POST", "/lotes/1/info", url.Values{"at": {"meio-dia"}}, true); func() string { k, _ := r.toast(); return k }() != "err" {
		t.Error("bad time")
	}
	if r := lider.do("POST", "/lotes/1/info", url.Values{"at": {"11:00"}}, false); r.StatusCode != 403 {
		t.Errorf("líder de setor: %d", r.StatusCode)
	}
	// Líder de setor sees the lote but no management controls.
	if r := lider.do("GET", "/lotes/1", nil, false); r.StatusCode != 200 || strings.Contains(r.body, "Lote entregue") || strings.Contains(r.body, `name="lider"`) {
		t.Errorf("líder view: %d", r.StatusCode)
	}

	r = fech.do("POST", "/lotes/1/atribuir", url.Values{"lider": {fmt.Sprint(lg.ID)}, "responsavel": {fmt.Sprint(fechP.ID)}}, true)
	if _, msg := r.toast(); msg != "Responsáveis salvos." {
		t.Errorf("assign: %s", msg)
	}

	// Packing toggles.
	if err := e.app.SetConteudo(ctx, mustPerson(t, e, "Leo"), a, "1 vídeo"); err != nil {
		t.Fatal(err)
	}
	r = fech.do("POST", fmt.Sprintf("/tarefas/%d/embalagem", a), url.Values{"lote": {"1"}, "embalada": {"1"}, "conferida": {"1"}}, true)
	if kind, _ := r.toast(); kind == "err" || !strings.Contains(r.body, `<tr class="ok">`) {
		t.Errorf("pack: %s", r.body[:min(300, len(r.body))])
	}
	r = fech.do("POST", fmt.Sprintf("/tarefas/%d/embalagem", b), url.Values{"lote": {"1"}, "conferida": {"1"}}, true)
	if _, msg := r.toast(); !strings.Contains(msg, "conteúdo") {
		t.Errorf("checking without conteúdo: %s", msg)
	}

	// Ficha print view: only tasks handed over and with conteúdo, flagged otherwise.
	r = fech.do("GET", "/lotes/1/ficha", nil, false)
	if !strings.Contains(r.body, "Ainda com o setor (fora da ficha): 010, 011") {
		t.Errorf("not handed over yet: %s", r.body)
	}
	e.store.Pool.Exec(ctx, `UPDATE task SET status = 'com_fech' WHERE id = ANY($1)`, []int64{a, b})
	r = fech.do("GET", "/lotes/1/ficha", nil, false)
	if r.StatusCode != 200 || !strings.Contains(r.body, "FICHA DE LOTE — Lote 1") || !strings.Contains(r.body, "1 vídeo") ||
		!strings.Contains(r.body, "Sem conteúdo (fora da ficha): 011") || !strings.Contains(r.body, "Ginásio") {
		t.Errorf("ficha: %s", r.body)
	}

	r = fech.do("POST", "/lotes/1/ficha", url.Values{"estado": {"transcrita"}}, true)
	if _, msg := r.toast(); msg != "Ficha atualizada." {
		t.Errorf("ficha state: %s", msg)
	}
	r = fech.do("POST", "/lotes/1/entregar", nil, true)
	if _, msg := r.toast(); msg != "Lote entregue: 1 entregues, 1 não entregues." {
		t.Errorf("deliver: %s", msg)
	}
	// Plain form posts redirect back to the lote.
	if r := fech.do("POST", "/lotes/1/ficha", url.Values{"estado": {"assinada"}}, false); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/lotes/1" {
		t.Errorf("plain: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	for _, path := range []string{"/lotes/x", "/lotes/0", "/lotes/x/ficha"} {
		if r := fech.do("GET", path, nil, false); r.StatusCode != 404 {
			t.Errorf("%s: %d", path, r.StatusCode)
		}
	}
	if r := fech.do("POST", "/lotes/1/voar", nil, true); r.StatusCode != 404 {
		t.Errorf("bad action: %d", r.StatusCode)
	}
	if r := fech.do("POST", "/lotes/x/info", nil, true); r.StatusCode != 404 {
		t.Errorf("bad lote: %d", r.StatusCode)
	}
	if r := fech.do("POST", "/tarefas/x/embalagem", nil, true); r.StatusCode != 404 {
		t.Errorf("bad task: %d", r.StatusCode)
	}
	if r := fech.do("GET", "/lotes/1", nil, true); strings.Contains(r.body, "<html") || !strings.Contains(r.body, `id="lote"`) {
		t.Error("htmx refresh returns the lote body")
	}
}

func TestEntregaPages(t *testing.T) {
	e := newEnv(t)
	id := e.task(20, 0)
	lg := e.person("Gui", gLG)
	fech := e.login(e.person("Fê", gFech))
	lider := e.login(e.person("Leo", gLider))
	lgc := e.login(lg)

	// Request from the task page.
	r := lider.do("GET", fmt.Sprintf("/tarefas/%d", id), nil, false)
	if !strings.Contains(r.body, "Pedir Líder Geral") {
		t.Fatal("request form missing on a Fora de Lote task")
	}
	r = lider.do("POST", fmt.Sprintf("/tarefas/%d/entrega", id), url.Values{"place": {"Quadra"}, "earliest": {"14:00"}, "notes": {"fantasias"}}, true)
	if _, msg := r.toast(); msg != "Entrega pedida à Fechamento." || !strings.Contains(r.body, "aguardando a Fechamento escolher") {
		t.Fatalf("request: %s", msg)
	}
	if r := lider.do("POST", fmt.Sprintf("/tarefas/%d/entrega", id), url.Values{"place": {"x"}, "earliest": {"amanhã"}}, true); func() string { k, _ := r.toast(); return k }() != "err" {
		t.Error("bad time")
	}

	// Fechamento sees the request with the líderes to choose from.
	r = fech.do("GET", "/entregas", nil, false)
	if r.StatusCode != 200 || !strings.Contains(r.body, "📍 Quadra · a partir de 14:00") || !strings.Contains(r.body, "Gui ✓ livre") || !strings.Contains(r.body, "🟢 livre") {
		t.Fatalf("fechamento view: %s", r.body)
	}
	es, err := e.store.Entregas(ctx, e.cfg.Gincana.ID, db.EntregaFilter{TaskID: id})
	if err != nil || len(es) != 1 {
		t.Fatalf("entregas: %v %v", es, err)
	}
	ent := es[0]
	r = fech.do("POST", fmt.Sprintf("/entregas/%d/atribuir", ent.ID), url.Values{"lider": {fmt.Sprint(lg.ID)}}, true)
	if _, msg := r.toast(); msg != "Entrega atribuída." {
		t.Errorf("assign: %s", msg)
	}

	// The líder works it from their page.
	r = lgc.do("GET", "/entregas", nil, false)
	if !strings.Contains(r.body, "👍 Aceitar") || !strings.Contains(r.body, "Você está <strong>disponível</strong>") {
		t.Fatalf("líder view: %s", r.body)
	}
	lgc.do("POST", fmt.Sprintf("/entregas/%d/aceitar", ent.ID), nil, true)
	r = lgc.do("POST", fmt.Sprintf("/entregas/%d/realizada", ent.ID), url.Values{"points": {"350"}}, true)
	if _, msg := r.toast(); msg != "Entrega atualizada." || !strings.Contains(r.body, "Concluídas e canceladas (1)") {
		t.Errorf("done: %s", msg)
	}
	c, _ := e.store.Card(ctx, e.cfg.Gincana.ID, id)
	if c.PendingTo != "pontuada" || *c.PendingPoints != 350 {
		t.Errorf("score reported: %+v", c)
	}
	if r := lgc.do("POST", fmt.Sprintf("/entregas/%d/realizada", ent.ID), url.Values{"points": {"muito"}}, true); func() string { k, _ := r.toast(); return k }() != "err" {
		t.Error("bad points")
	}

	// Availability.
	r = lgc.do("POST", fmt.Sprintf("/lideres/%d/disponibilidade", lg.ID), url.Values{"available": {""}}, true)
	if !strings.Contains(r.body, "Você está <strong>indisponível</strong>") {
		t.Error("availability toggle")
	}
	if r := lider.do("POST", fmt.Sprintf("/lideres/%d/disponibilidade", lg.ID), url.Values{"available": {"1"}}, false); r.StatusCode != 403 {
		t.Errorf("líder de setor toggling a LG: %d", r.StatusCode)
	}

	// A second request, cancelled from the task page.
	lider.do("POST", fmt.Sprintf("/tarefas/%d/entrega", id), url.Values{"place": {"Pátio"}}, true)
	es2, _ := e.app.EntregasFor(ctx, mustPerson(t, e, "Leo"), true)
	r = lider.do("POST", fmt.Sprintf("/entregas/%d/cancelar", es2[0].ID), url.Values{"view": {"task"}}, true)
	if _, msg := r.toast(); msg != "Entrega cancelada." || !strings.Contains(r.body, `id="task"`) {
		t.Errorf("cancel from task: %s", msg)
	}
	for _, path := range []string{"/entregas/x/aceitar", "/entregas/1/voar", "/lideres/x/disponibilidade", "/tarefas/x/entrega"} {
		if r := fech.do("POST", path, nil, true); r.StatusCode != 404 {
			t.Errorf("%s: %d", path, r.StatusCode)
		}
	}
	if r := fech.do("GET", "/entregas", nil, true); strings.Contains(r.body, "<html") {
		t.Error("htmx refresh returns the body")
	}
	// Lote tasks don't get the request form.
	lote := e.task(21, 1)
	if r := lider.do("GET", fmt.Sprintf("/tarefas/%d", lote), nil, false); strings.Contains(r.body, "Pedir Líder Geral") {
		t.Error("lote task shouldn't offer delivery requests")
	}
}

func mustPerson(t *testing.T, e *env, name string) db.Person {
	t.Helper()
	people, _ := e.store.ListPeople(ctx, e.cfg.Gincana.ID)
	for _, q := range people {
		if q.Name == name {
			return q
		}
	}
	t.Fatalf("no %s", name)
	return db.Person{}
}

func TestAvisoPages(t *testing.T) {
	e := newEnv(t)
	fech := e.login(e.person("Fê", gFech))
	lgc := e.login(e.person("Gui", gLG))
	lider := e.login(e.person("Leo", gLider))

	if r := lider.do("POST", "/avisos", url.Values{"texto": {"x"}, "todos": {"1"}}, false); r.StatusCode != 403 {
		t.Errorf("líder sending: %d", r.StatusCode)
	}
	r := fech.do("POST", "/avisos", url.Values{"texto": {"Reunião às 10h"}, "papel": {config.RoleLiderGeral}, "urgente": {"1"}}, true)
	if _, msg := r.toast(); msg != "Aviso enviado para 1 pessoa." || !strings.Contains(r.body, "0 de 1 cientes") {
		t.Fatalf("send: %s\n%s", msg, r.body)
	}
	// The líder geral sees it with a badge and acknowledges it.
	r = lgc.do("GET", "/avisos", nil, false)
	if !strings.Contains(r.body, "Reunião às 10h") || !strings.Contains(r.body, `Avisos <span class="badge">1</span>`) {
		t.Fatalf("received: %s", r.body)
	}
	av, _ := e.store.Avisos(ctx, e.cfg.Gincana.ID)
	r = lgc.do("POST", fmt.Sprintf("/avisos/%d/ciente", av[0].ID), nil, true)
	if _, msg := r.toast(); msg != "Ciente." || !strings.Contains(r.body, "👍 ciente às") {
		t.Errorf("ack: %s", msg)
	}
	if r := lider.do("POST", fmt.Sprintf("/avisos/%d/ciente", av[0].ID), nil, false); r.StatusCode != 403 {
		t.Errorf("non-recipient ack: %d", r.StatusCode)
	}
	if r := fech.do("GET", "/avisos", nil, false); !strings.Contains(r.body, "1 de 1 cientes") {
		t.Error("sender sees acknowledgments")
	}
	if r := lider.do("GET", "/avisos", nil, false); !strings.Contains(r.body, "Nenhum aviso para você") {
		t.Error("empty state")
	}
	if r := fech.do("POST", "/avisos", url.Values{"texto": {""}, "todos": {"1"}}, true); func() string { k, _ := r.toast(); return k }() != "err" {
		t.Error("empty aviso")
	}
	if r := fech.do("POST", "/avisos/x/ciente", nil, true); r.StatusCode != 404 {
		t.Errorf("bad id: %d", r.StatusCode)
	}
	if r := lgc.do("GET", "/avisos", nil, true); strings.Contains(r.body, "<html") {
		t.Error("htmx refresh")
	}
}

func TestPlacarPage(t *testing.T) {
	e := newEnv(t)
	id := e.task(1, 0)
	e.store.Pool.Exec(ctx, `UPDATE task SET status = 'pontuada', points = 300 WHERE id = $1`, id)
	c := e.login(e.person("Leo", gLider))
	r := c.do("GET", "/placar", nil, false)
	if r.StatusCode != 200 || !strings.Contains(r.body, "<strong>300</strong> pontos de 400 (75%)") || !strings.Contains(r.body, "Artística") {
		t.Errorf("placar: %s", r.body)
	}
	if r := c.do("GET", "/placar", nil, true); strings.Contains(r.body, "<html") {
		t.Error("htmx refresh")
	}
}
