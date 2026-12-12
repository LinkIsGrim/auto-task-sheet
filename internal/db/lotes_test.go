package db_test

import (
	"errors"
	"testing"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/domain"
)

func TestLotes(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	a := newTask(t, s, g, 1)
	b := newTask(t, s, g, 2)
	s.Pool.Exec(ctx, `UPDATE task SET lote = 2 WHERE id = $1`, a)
	s.Pool.Exec(ctx, `UPDATE task SET lote = 1 WHERE id = $1`, b)

	// Lotes known from tasks appear with defaults.
	ls, err := s.Lotes(ctx, g)
	if err != nil || len(ls) != 2 || ls[0].Number != 1 || ls[0].State != "aberto" || ls[0].FichaState != "rascunho" || ls[0].At != nil {
		t.Fatalf("lotes: %+v %v", ls, err)
	}

	lg := person(t, s, g, "Gui", domain.Grant{Role: config.RoleLiderGeral})
	resp := person(t, s, g, "Fê", domain.Grant{Role: config.RoleFechamento})
	l, err := s.GetLote(ctx, g, 3) // a lote nobody referenced yet
	if err != nil || l.Number != 3 {
		t.Fatalf("get: %+v %v", l, err)
	}
	at := t0.Add(2 * time.Hour)
	l.At, l.Place, l.LiderGeralID, l.ResponsavelID, l.FichaState = &at, "Ginásio", &lg.ID, &resp.ID, "transcrita"
	if err := s.SaveLote(ctx, l, t0); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetLote(ctx, g, 3)
	if got.Place != "Ginásio" || got.LiderGeralName != "Gui" || got.ResponsavelName != "Fê" || !got.At.Equal(at) || got.FichaState != "transcrita" {
		t.Errorf("saved: %+v", got)
	}
	if _, err := s.GetLote(ctx, g, 0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("lote 0: %v", err)
	}
	got.State = "invalido"
	if err := s.SaveLote(ctx, got, t0); err == nil {
		t.Error("invalid state must be rejected by the database")
	}

	if err := s.SetPacking(ctx, a, true, true, t0); err != nil {
		t.Fatal(err)
	}
	ca, _ := s.Card(ctx, g, a)
	if !ca.Embalada || !ca.Conferida {
		t.Errorf("packing: %+v", ca)
	}
	if err := s.SetPacking(ctx, 99999, true, false, t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
}

func TestEntregas(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	lider := person(t, s, g, "Leo", domain.Grant{Role: config.RoleLiderSetor, Setor: "artistica"})
	lg := person(t, s, g, "Gui", domain.Grant{Role: config.RoleLiderGeral})
	fech := person(t, s, g, "Fê", domain.Grant{Role: config.RoleFechamento})
	task := newTask(t, s, g, 7)

	e, err := s.CreateEntrega(ctx, g, task, "Portão 2", nil, "levar fantasias", lider.ID, t0)
	if err != nil || e.State != "solicitada" || e.RequesterName != "Leo" || e.TaskNumber != "007" || !e.Active() {
		t.Fatalf("create: %+v %v", e, err)
	}
	if _, err := s.CreateEntrega(ctx, g, task, "x", nil, "", lider.ID, t0); !errors.Is(err, db.ErrActiveEntrega) {
		t.Errorf("second active delivery: %v", err)
	}

	e, err = s.MoveEntrega(ctx, e.ID, []string{"solicitada"}, "atribuida", &lg.ID, &fech.ID, t0)
	if err != nil || e.State != "atribuida" || e.LiderName != "Gui" {
		t.Fatalf("assign: %+v %v", e, err)
	}
	if _, err := s.MoveEntrega(ctx, e.ID, []string{"solicitada"}, "atribuida", nil, nil, t0); !errors.Is(err, db.ErrConflict) {
		t.Errorf("wrong from-state: %v", err)
	}
	if _, err := s.MoveEntrega(ctx, 99999, []string{"solicitada"}, "atribuida", nil, nil, t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	mine, _ := s.Entregas(ctx, g, db.EntregaFilter{LiderID: lg.ID, ActiveOnly: true})
	if len(mine) != 1 {
		t.Errorf("by líder: %d", len(mine))
	}
	if other, _ := s.Entregas(ctx, g, db.EntregaFilter{Setores: []string{"rua"}}); len(other) != 0 {
		t.Errorf("setor filter: %d", len(other))
	}
	if byTask, _ := s.Entregas(ctx, g, db.EntregaFilter{TaskID: task, Setores: []string{"artistica"}}); len(byTask) != 1 {
		t.Errorf("task filter: %d", len(byTask))
	}

	s.MoveEntrega(ctx, e.ID, []string{"atribuida"}, "realizada", nil, nil, t0)
	if act, _ := s.Entregas(ctx, g, db.EntregaFilter{ActiveOnly: true}); len(act) != 0 {
		t.Errorf("done deliveries aren't active: %d", len(act))
	}
	// After it's done, a new delivery for the same task is allowed.
	if _, err := s.CreateEntrega(ctx, g, task, "de novo", nil, "", lider.ID, t0); err != nil {
		t.Errorf("new delivery after the last one finished: %v", err)
	}
	if _, err := s.GetEntrega(ctx, 99999); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("get missing: %v", err)
	}

	if ok, _ := s.Available(ctx, lg.ID); !ok {
		t.Error("available by default")
	}
	s.SetAvailable(ctx, lg.ID, false, t0)
	if ok, _ := s.Available(ctx, lg.ID); ok {
		t.Error("set unavailable")
	}
	s.SetAvailable(ctx, lg.ID, true, t0)
	if ok, _ := s.Available(ctx, lg.ID); !ok {
		t.Error("set available again")
	}
}

func TestAvisos(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	fech := person(t, s, g, "Fê", domain.Grant{Role: config.RoleFechamento})
	a := person(t, s, g, "Ana", domain.Grant{Role: config.RoleLiderGeral})
	b := person(t, s, g, "Bia", domain.Grant{Role: config.RoleLiderGeral})

	id, err := s.CreateAviso(ctx, g, "Reunião às 10h", true, "Líderes Gerais", fech.ID, []int64{a.ID, b.ID, a.ID}, t0)
	if err != nil {
		t.Fatal(err)
	}
	av, err := s.GetAviso(ctx, id)
	if err != nil || av.Recipients != 2 || av.Acked != 0 || !av.Urgent || av.SenderName != "Fê" {
		t.Fatalf("aviso: %+v %v", av, err)
	}
	if err := s.AckAviso(ctx, id, a.ID, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.AckAviso(ctx, id, a.ID, t0.Add(time.Hour)); err != nil {
		t.Error("acking twice is fine")
	}
	if err := s.AckAviso(ctx, id, fech.ID, t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("non-recipient: %v", err)
	}
	rs, _ := s.AvisoRecipients(ctx, id)
	if len(rs) != 2 || rs[0].Name != "Bia" || rs[0].AckedAt != nil || !rs[1].AckedAt.Equal(t0) {
		t.Errorf("recipients (unacked first, first ack time kept): %+v", rs)
	}
	all, _ := s.Avisos(ctx, g)
	if len(all) != 1 || all[0].Acked != 1 {
		t.Errorf("avisos: %+v", all)
	}
	mine, err := s.AvisosFor(ctx, a.ID)
	if err != nil || len(mine) != 1 || mine[0].AckedAt == nil || mine[0].Recipients != 2 {
		t.Errorf("for ana: %+v %v", mine, err)
	}
	if none, _ := s.AvisosFor(ctx, fech.ID); len(none) != 0 {
		t.Errorf("sender isn't a recipient: %+v", none)
	}
	if _, err := s.GetAviso(ctx, 99999); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
}

func TestPlacar(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	a, b := newTask(t, s, g, 1), newTask(t, s, g, 2)
	s.Pool.Exec(ctx, `UPDATE task SET status = 'pontuada', points = 300, max_points = 400 WHERE id = $1`, a)
	s.Pool.Exec(ctx, `UPDATE task SET status = 'entregue', max_points = 100 WHERE id = $1`, b)
	rows, err := s.Placar(ctx, g)
	if err != nil || len(rows) != len(c.Setores) {
		t.Fatalf("placar: %v %v", rows, err)
	}
	for _, r := range rows {
		if r.Setor == "artistica" && (r.Obtained != 300 || r.Max != 400 || r.Scored != 1 || r.Waiting != 1) {
			t.Errorf("artistica: %+v", r)
		}
	}
}
