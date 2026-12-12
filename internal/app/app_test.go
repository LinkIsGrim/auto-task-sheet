package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/db/dbtest"
	"github.com/linkisgrim/auto-task-sheet/internal/domain"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
	"github.com/linkisgrim/auto-task-sheet/internal/source"
)

var ctx = context.Background()

const (
	catArt   = "d81abdbc46a5f2c4484509cc1e92890d"
	catCacas = "0094e9a3bd9ce1038f9c009b6e31b24b"
)

type fixture struct {
	a                          *App
	s                          *db.Store
	cfg                        *config.Config
	fech, lider, lgeral, outro db.Person
}

func setup(t *testing.T) *fixture {
	t.Helper()
	c, err := config.Load("../../config/liberato-2027.yaml")
	if err != nil {
		t.Fatal(err)
	}
	art := c.Setores["artistica"]
	art.TelegramChat = -1001
	c.Setores["artistica"] = art
	c.Telegram.FechamentoChat = -1900
	s := dbtest.New(t)
	if err := s.SyncConfig(ctx, c); err != nil {
		t.Fatal(err)
	}
	a := New(c, s, notify.ChannelTelegram, slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := time.Date(2027, 4, 10, 12, 0, 0, 0, time.UTC)
	a.Now = func() time.Time { return now }
	mk := func(name string, tg int64, grants ...domain.Grant) db.Person {
		id, err := s.CreatePerson(ctx, c.Gincana.ID, name, grants)
		if err != nil {
			t.Fatal(err)
		}
		if tg != 0 {
			s.Pool.Exec(ctx, `UPDATE person SET telegram_user_id = $2 WHERE id = $1`, id, tg)
		}
		p, _ := s.GetPerson(ctx, id)
		return p
	}
	return &fixture{
		a: a, s: s, cfg: c,
		fech:   mk("Fê", 900, domain.Grant{Role: config.RoleFechamento}),
		lider:  mk("Leo", 100, domain.Grant{Role: config.RoleLiderSetor, Setor: "artistica"}),
		lgeral: mk("Gui", 0, domain.Grant{Role: config.RoleLiderGeral}),
		outro:  mk("Rui", 0, domain.Grant{Role: config.RoleLiderSetor, Setor: "rua"}),
	}
}

func (f *fixture) task(t *testing.T, n, lote int, cat string) int64 {
	t.Helper()
	r, err := f.s.RecordListing(ctx, f.cfg.Gincana.ID, source.Listing{OrganizerID: fmt.Sprint("o", n), Number: n, NumberLabel: fmt.Sprintf("%03d", n),
		Title: "DANÇA", CategoriaID: cat, Link: "l"}, db.Placement{CategoriaID: cat, Setor: "artistica"}, f.a.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.s.Pool.Exec(ctx, `UPDATE task SET lote = $2 WHERE id = $1`, r.TaskID, lote)
	return r.TaskID
}

type queued struct {
	target, kind string
	msg          notify.Message
}

func (f *fixture) outbox(t *testing.T) []queued {
	t.Helper()
	rows, err := f.s.Pool.Query(ctx, `SELECT target, kind, payload FROM outbox ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	var out []queued
	for rows.Next() {
		var q queued
		var payload []byte
		rows.Scan(&q.target, &q.kind, &payload)
		json.Unmarshal(payload, &q.msg)
		out = append(out, q)
	}
	return out
}

func pts(v int) *int { return &v }

func TestDirectChangeNotifiesFechamento(t *testing.T) {
	f := setup(t)
	id := f.task(t, 41, 0, catArt)
	res, err := f.a.ChangeStatus(ctx, f.lider, id, "pendente", "andamento", nil, "começamos")
	if err != nil || res.Decision != domain.Direct {
		t.Fatalf("change: %+v %v", res, err)
	}
	c, _ := f.s.Card(ctx, f.cfg.Gincana.ID, id)
	if c.Status != "andamento" {
		t.Errorf("status = %s", c.Status)
	}
	q := f.outbox(t)
	if len(q) != 1 || q[0].target != "-1900" || !strings.Contains(q[0].msg.Text, "🔁 Leo: Pendente → <b>Em andamento</b>") ||
		!strings.Contains(q[0].msg.Text, "“começamos”") || !q[0].msg.ReplyToTask || len(q[0].msg.Buttons) != 0 {
		t.Errorf("fechamento notification: %+v", q)
	}
}

func TestReportConfirmFlow(t *testing.T) {
	f := setup(t)
	id := f.task(t, 41, 0, catArt)
	res, err := f.a.ChangeStatus(ctx, f.lgeral, id, "", "pontuada", pts(350), "")
	if err != nil || res.Decision != domain.Report {
		t.Fatalf("report: %+v %v", res, err)
	}
	q := f.outbox(t)
	if len(q) != 1 || !strings.Contains(q[0].msg.Text, "⏳ Gui reporta") || !strings.Contains(q[0].msg.Text, "(350 pts)") {
		t.Fatalf("report notification: %+v", q)
	}
	btns := q[0].msg.Buttons
	if len(btns) != 1 || btns[0][0].Data != fmt.Sprint(CallbackConfirm, res.Change.ID) || btns[0][1].Data != fmt.Sprint(CallbackReject, res.Change.ID) {
		t.Errorf("buttons: %+v", btns)
	}

	// Only Fechamento confirms.
	if _, err := f.a.Resolve(ctx, f.lider, res.Change.ID, true, ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("líder confirming: %v", err)
	}
	ch, err := f.a.Resolve(ctx, f.fech, res.Change.ID, true, "")
	if err != nil || ch.Resolution != "confirmed" {
		t.Fatalf("confirm: %+v %v", ch, err)
	}
	c, _ := f.s.Card(ctx, f.cfg.Gincana.ID, id)
	if c.Status != "pontuada" || *c.Points != 350 {
		t.Errorf("after confirm: %+v", c)
	}
	// The Líder Geral has no Telegram linked: no DM, just the Fechamento line.
	q = f.outbox(t)
	if len(q) != 2 || !strings.Contains(q[1].msg.Text, "✅ Fê confirmou") {
		t.Errorf("after confirm: %+v", q)
	}
}

func TestRejectDMsReporter(t *testing.T) {
	f := setup(t)
	id := f.task(t, 42, 0, catArt)
	res, _ := f.a.ChangeStatus(ctx, f.lider, id, "", "entregue", nil, "")
	if _, err := f.a.Resolve(ctx, f.fech, res.Change.ID, false, "  ainda não entregaram "); err != nil {
		t.Fatal(err)
	}
	q := f.outbox(t)
	var dm *queued
	for i := range q {
		if q[i].kind == "dm" {
			dm = &q[i]
		}
	}
	if dm == nil || dm.target != "100" || !strings.Contains(dm.msg.Text, "❌ Fê rejeitou") || !strings.Contains(dm.msg.Text, "Motivo: ainda não entregaram") {
		t.Errorf("reporter DM: %+v", dm)
	}
	c, _ := f.s.Card(ctx, f.cfg.Gincana.ID, id)
	if c.Status != "pendente" || c.HasPending() {
		t.Errorf("rejected: %+v", c)
	}
	if _, err := f.a.Resolve(ctx, f.fech, 99999, true, ""); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("unknown report: %v", err)
	}
}

func TestChangeStatusErrors(t *testing.T) {
	f := setup(t)
	id := f.task(t, 43, 0, catArt)
	if _, err := f.a.ChangeStatus(ctx, f.outro, id, "", "andamento", nil, ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("other setor: %v", err)
	}
	if _, err := f.a.ChangeStatus(ctx, f.lider, id, "", "pontuada", nil, ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("score without points: %v", err)
	}
	if _, err := f.a.ChangeStatus(ctx, f.lider, 99999, "", "andamento", nil, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	if _, err := f.a.ChangeStatus(ctx, f.lider, id, "busca_item", "andamento", nil, ""); !errors.Is(err, db.ErrConflict) {
		t.Errorf("stale view: %v", err)
	}
	if len(f.outbox(t)) != 0 {
		t.Error("failed changes must not notify")
	}
}

func TestOptions(t *testing.T) {
	f := setup(t)
	fora := f.task(t, 44, 0, catArt)
	lote := f.task(t, 45, 2, catArt)
	cf, _ := f.s.Card(ctx, f.cfg.Gincana.ID, fora)
	cl, _ := f.s.Card(ctx, f.cfg.Gincana.ID, lote)

	ids := func(opts []Option) string {
		var s []string
		for _, o := range opts {
			s = append(s, o.ID+"/"+o.Decision.String())
		}
		return strings.Join(s, ",")
	}
	if got := ids(f.a.Options(f.lider, cf)); got != "andamento/direct,busca_item/direct,entregue/report,pontuada/report,nao_pont/report" {
		t.Errorf("líder on fora: %s", got)
	}
	if got := ids(f.a.Options(f.lider, cl)); got != "andamento/direct,busca_item/direct,com_fech/report" {
		t.Errorf("líder on lote: %s", got)
	}
	if got := f.a.Options(f.outro, cf); len(got) != 0 {
		t.Errorf("other setor: %+v", got)
	}
	opts := f.a.Options(f.fech, cl)
	if len(opts) != 7 { // everything except the current status
		t.Errorf("fechamento: %s", ids(opts))
	}
}

func TestVisibleSetores(t *testing.T) {
	f := setup(t)
	if f.a.VisibleSetores(f.fech) != nil || f.a.VisibleSetores(f.lgeral) != nil {
		t.Error("fechamento and líderes gerais see everything")
	}
	if got := f.a.VisibleSetores(f.lider); len(got) != 1 || got[0] != "artistica" {
		t.Errorf("líder: %v", got)
	}
	mesa := db.Person{Grants: []domain.Grant{{Role: config.RoleMesa}}}
	if got := f.a.VisibleSetores(mesa); len(got) != 1 || got[0] != "rua" {
		t.Errorf("mesa: %v", got)
	}
	if got := f.a.VisibleSetores(db.Person{}); got == nil || len(got) != 0 {
		t.Errorf("nobody sees nothing (not everything): %v", got)
	}
}

func TestConteudoAndSubsetor(t *testing.T) {
	f := setup(t)
	lote := f.task(t, 46, 1, catArt)
	fora := f.task(t, 47, 0, catArt)
	if err := f.a.SetConteudo(ctx, f.lider, lote, "  1 vídeo em pendrive "); err != nil {
		t.Fatal(err)
	}
	c, _ := f.s.Card(ctx, f.cfg.Gincana.ID, lote)
	if c.Conteudo != "1 vídeo em pendrive" {
		t.Errorf("conteúdo = %q", c.Conteudo)
	}
	if err := f.a.SetConteudo(ctx, f.lider, fora, "x"); !errors.Is(err, ErrForbidden) {
		t.Errorf("fora: %v", err)
	}
	if err := f.a.SetConteudo(ctx, f.lider, lote, strings.Repeat("x", 2001)); !errors.Is(err, ErrInvalid) {
		t.Errorf("too long: %v", err)
	}
	if err := f.a.SetConteudo(ctx, f.lider, 99999, "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}

	if err := f.a.AssignSubsetor(ctx, f.lider, fora, "midias"); err != nil {
		t.Fatal(err)
	}
	c, _ = f.s.Card(ctx, f.cfg.Gincana.ID, fora)
	if c.Subsetor != "midias" {
		t.Errorf("subsetor = %q", c.Subsetor)
	}
	if err := f.a.AssignSubsetor(ctx, f.lider, fora, "massa"); !errors.Is(err, ErrInvalid) {
		t.Errorf("subsetor of another setor: %v", err)
	}
	if err := f.a.AssignSubsetor(ctx, f.outro, fora, ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("other setor: %v", err)
	}
	if err := f.a.AssignSubsetor(ctx, f.lider, 99999, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
}

func TestMoveSetor(t *testing.T) {
	f := setup(t)
	id := f.task(t, 48, 0, catArt)
	if err := f.a.MoveSetor(ctx, f.lider, id, "rua"); !errors.Is(err, ErrForbidden) {
		t.Errorf("líder moving: %v", err)
	}
	if err := f.a.MoveSetor(ctx, f.fech, id, "teatro"); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown setor: %v", err)
	}
	if err := f.a.MoveSetor(ctx, f.fech, id, "artistica"); err != nil || len(f.outbox(t)) != 0 {
		t.Errorf("same setor is a no-op: %v", err)
	}
	if err := f.a.MoveSetor(ctx, f.fech, 99999, "rua"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	f.a.PublicURL = "https://painel.example/"
	if err := f.a.MoveSetor(ctx, f.fech, id, "rua"); err != nil {
		t.Fatal(err)
	}
	c, _ := f.s.Card(ctx, f.cfg.Gincana.ID, id)
	if c.Setor != "rua" {
		t.Errorf("setor = %s", c.Setor)
	}
	q := f.outbox(t)
	if len(q) != 1 || !strings.Contains(q[0].msg.Text, "↪️ Fê moveu para Rua (antes: Artística)") {
		t.Errorf("notifications: %+v", q) // Rua has no chat configured in this fixture
	}
	if f.a.TaskURL(7) != "https://painel.example/tarefas/7" {
		t.Errorf("task url = %q", f.a.TaskURL(7))
	}
}

func TestRemapCategoria(t *testing.T) {
	f := setup(t)
	open := f.task(t, 50, 0, catCacas)
	done := f.task(t, 51, 0, catCacas)
	f.s.Pool.Exec(ctx, `UPDATE task SET status = 'pontuada' WHERE id = $1`, done)

	if _, err := f.a.RemapCategoria(ctx, f.lider, catCacas, "diversas", "", false); !errors.Is(err, ErrForbidden) {
		t.Errorf("líder remapping: %v", err)
	}
	if _, err := f.a.RemapCategoria(ctx, f.fech, catCacas, "nope", "", false); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad setor: %v", err)
	}
	if _, err := f.a.RemapCategoria(ctx, f.fech, catCacas, "diversas", "massa", false); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad subsetor: %v", err)
	}
	if _, err := f.a.RemapCategoria(ctx, f.fech, "nope", "diversas", "", false); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("unknown categoria: %v", err)
	}
	moved, err := f.a.RemapCategoria(ctx, f.fech, catCacas, "diversas", "objetos", true)
	if err != nil || moved != 1 {
		t.Fatalf("remap: %d %v", moved, err)
	}
	co, _ := f.s.Card(ctx, f.cfg.Gincana.ID, open)
	cd, _ := f.s.Card(ctx, f.cfg.Gincana.ID, done)
	if co.Setor != "diversas" || co.Subsetor != "objetos" || cd.Setor != "artistica" {
		t.Errorf("open moved, finished stays: %s/%s %s", co.Setor, co.Subsetor, cd.Setor)
	}
	cat, _ := f.s.Categoria(ctx, f.cfg.Gincana.ID, catCacas)
	if cat.Setor != "diversas" {
		t.Errorf("mapping = %+v", cat)
	}
}

func TestStatusName(t *testing.T) {
	f := setup(t)
	if f.a.StatusName("com_fech") != "Entregue à Fechamento" || f.a.StatusName("zzz") != "zzz" {
		t.Error("status names")
	}
}
