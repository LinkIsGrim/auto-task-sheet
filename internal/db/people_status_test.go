package db_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/domain"
)

func person(t *testing.T, s *db.Store, g, name string, grants ...domain.Grant) db.Person {
	t.Helper()
	id, err := s.CreatePerson(ctx, g, name, grants)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.GetPerson(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPeopleAndInvites(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	ana := person(t, s, g, "Ana", domain.Grant{Role: config.RoleLiderSetor, Setor: "artistica"}, domain.Grant{Role: config.RoleLiderGeral})
	if len(ana.Grants) != 2 || ana.Actor().PersonID != ana.ID || !ana.Actor().Has(config.RoleLiderGeral) {
		t.Fatalf("person: %+v", ana)
	}

	code, err := s.CreateInvite(ctx, ana.ID, t0.Add(time.Hour))
	if err != nil || len(code) < 20 {
		t.Fatalf("invite: %q %v", code, err)
	}
	// Peeking doesn't use it (Telegram link previews must not burn invites).
	if p, err := s.InvitePerson(ctx, code, t0); err != nil || p.ID != ana.ID {
		t.Fatalf("peek: %+v %v", p, err)
	}
	tg := int64(555)
	p, err := s.RedeemInvite(ctx, code, &tg, t0)
	if err != nil || p.TelegramUserID == nil || *p.TelegramUserID != 555 {
		t.Fatalf("redeem: %+v %v", p, err)
	}
	if _, err := s.RedeemInvite(ctx, code, nil, t0); !errors.Is(err, db.ErrUsed) {
		t.Errorf("reuse: %v", err)
	}
	if _, err := s.InvitePerson(ctx, code, t0); !errors.Is(err, db.ErrUsed) {
		t.Errorf("peek used: %v", err)
	}
	if got, err := s.PersonByTelegram(ctx, 555); err != nil || got.ID != ana.ID {
		t.Errorf("by telegram: %+v %v", got, err)
	}
	if _, err := s.PersonByTelegram(ctx, 1); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("unknown telegram: %v", err)
	}

	// Another person can't claim the same Telegram account.
	bia := person(t, s, g, "Bia", domain.Grant{Role: config.RoleFechamento})
	code2, _ := s.CreateInvite(ctx, bia.ID, t0.Add(time.Hour))
	if _, err := s.RedeemInvite(ctx, code2, &tg, t0); !errors.Is(err, db.ErrTGInUse) {
		t.Errorf("telegram reuse: %v", err)
	}
	// Expired and unknown invites.
	if _, err := s.RedeemInvite(ctx, code2, nil, t0.Add(2*time.Hour)); !errors.Is(err, db.ErrExpired) {
		t.Errorf("expired: %v", err)
	}
	if _, err := s.RedeemInvite(ctx, "nope", nil, t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
	if _, err := s.GetPerson(ctx, 99999); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("missing person: %v", err)
	}
	people, err := s.ListPeople(ctx, g)
	if err != nil || len(people) != 2 || people[0].Name != "Ana" {
		t.Errorf("list: %+v %v", people, err)
	}
}

func TestLoginTokensAndSessions(t *testing.T) {
	s, c := store(t)
	ana := person(t, s, c.Gincana.ID, "Ana", domain.Grant{Role: config.RoleFechamento})

	tok, err := s.CreateLoginToken(ctx, ana.ID, t0.Add(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := s.LoginTokenPerson(ctx, tok, t0); err != nil || p.ID != ana.ID {
		t.Fatalf("peek: %v", err)
	}
	if _, err := s.RedeemLoginToken(ctx, tok, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RedeemLoginToken(ctx, tok, t0); !errors.Is(err, db.ErrUsed) {
		t.Errorf("reuse: %v", err)
	}
	if _, err := s.LoginTokenPerson(ctx, "x", t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
	if _, err := s.RedeemLoginToken(ctx, "x", t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("unknown redeem: %v", err)
	}

	sess, err := s.CreateSession(ctx, ana.ID, t0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := s.SessionPerson(ctx, sess, t0.Add(time.Minute)); err != nil || p.Name != "Ana" {
		t.Errorf("session: %+v %v", p, err)
	}
	if _, err := s.SessionPerson(ctx, sess, t0.Add(2*time.Hour)); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("expired session: %v", err)
	}
	s.DeleteSession(ctx, sess)
	if _, err := s.SessionPerson(ctx, sess, t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("deleted session: %v", err)
	}
	// A disabled person's sessions stop working.
	sess2, _ := s.CreateSession(ctx, ana.ID, t0, time.Hour)
	s.Pool.Exec(ctx, `UPDATE person SET disabled = true WHERE id = $1`, ana.ID)
	if _, err := s.SessionPerson(ctx, sess2, t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("disabled person: %v", err)
	}
}

func newTask(t *testing.T, s *db.Store, g string, n int) int64 {
	t.Helper()
	r, err := s.RecordListing(ctx, g, listing(string(rune('a'+n))+"x", n, "TAREFA"), art, t0)
	if err != nil {
		t.Fatal(err)
	}
	return r.TaskID
}

func intp(v int) *int { return &v }

func isScore(st string) bool { return st == config.StatusPontuada }

func TestApplyStatusAndHistory(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	ana := person(t, s, g, "Ana", domain.Grant{Role: config.RoleFechamento})
	id := newTask(t, s, g, 1)

	ch, err := s.ApplyStatus(ctx, db.ChangeInput{TaskID: id, Seen: "pendente", To: "andamento", PersonID: ana.ID, Note: "bora"}, t0)
	if err != nil || ch.From != "pendente" || ch.To != "andamento" || ch.PersonName != "Ana" || ch.Kind != "direct" {
		t.Fatalf("apply: %+v %v", ch, err)
	}
	// Stale view: the person saw "pendente" but it's "andamento" now.
	if _, err := s.ApplyStatus(ctx, db.ChangeInput{TaskID: id, Seen: "pendente", To: "busca_item", PersonID: ana.ID}, t0); !errors.Is(err, db.ErrConflict) {
		t.Errorf("stale: %v", err)
	}
	// Points only stick to score statuses.
	s.ApplyStatus(ctx, db.ChangeInput{TaskID: id, To: "entregue", Points: intp(10), PersonID: ana.ID}, t0)
	card, _ := s.Card(ctx, g, id)
	if card.Points != nil || card.Status != "entregue" {
		t.Errorf("points on a non-score status: %+v", card)
	}
	s.ApplyStatus(ctx, db.ChangeInput{TaskID: id, To: "pontuada", Points: intp(350), Score: true, PersonID: ana.ID}, t0)
	card, _ = s.Card(ctx, g, id)
	if card.Points == nil || *card.Points != 350 || card.Version < 3 {
		t.Errorf("score: %+v", card)
	}

	h, err := s.History(ctx, id)
	if err != nil || len(h) != 3 || h[0].Note != "bora" || h[2].To != "pontuada" {
		t.Errorf("history: %+v %v", h, err)
	}
	if _, err := s.ApplyStatus(ctx, db.ChangeInput{TaskID: 424242, To: "x"}, t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("missing task: %v", err)
	}
}

func TestReportConfirmReject(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	lider := person(t, s, g, "Leo", domain.Grant{Role: config.RoleLiderSetor, Setor: "artistica"})
	fech := person(t, s, g, "Fê", domain.Grant{Role: config.RoleFechamento})
	id := newTask(t, s, g, 2)

	rep, err := s.Report(ctx, db.ChangeInput{TaskID: id, Seen: "pendente", To: "pontuada", Points: intp(300), PersonID: lider.ID}, t0)
	if err != nil || !rep.Pending() {
		t.Fatalf("report: %+v %v", rep, err)
	}
	card, _ := s.Card(ctx, g, id)
	if card.Status != "pendente" || !card.HasPending() || card.PendingTo != "pontuada" || *card.PendingPoints != 300 || card.PendingBy != "Leo" {
		t.Fatalf("card with pending report: %+v", card)
	}
	pend, _ := s.Cards(ctx, g, db.BoardFilter{PendingOnly: true})
	if len(pend) != 1 {
		t.Errorf("pending filter: %d", len(pend))
	}

	// A newer report supersedes the old one.
	rep2, _ := s.Report(ctx, db.ChangeInput{TaskID: id, To: "pontuada", Points: intp(280), PersonID: lider.ID}, t0)
	old, _ := s.GetChange(ctx, rep.ID)
	if old.Resolution != "superseded" {
		t.Errorf("old report: %+v", old)
	}
	if _, err := s.Resolve(ctx, rep.ID, true, fech.ID, "", isScore, t0); !errors.Is(err, db.ErrNoPending) {
		t.Errorf("resolving a superseded report: %v", err)
	}

	got, err := s.Resolve(ctx, rep2.ID, true, fech.ID, "", isScore, t0)
	if err != nil || got.Resolution != "confirmed" || got.ResolvedBy != "Fê" {
		t.Fatalf("confirm: %+v %v", got, err)
	}
	card, _ = s.Card(ctx, g, id)
	if card.Status != "pontuada" || *card.Points != 280 || card.HasPending() {
		t.Errorf("after confirm: %+v", card)
	}
	if _, err := s.Resolve(ctx, rep2.ID, true, fech.ID, "", isScore, t0); !errors.Is(err, db.ErrNoPending) {
		t.Errorf("double confirm: %v", err)
	}

	// Reject keeps the status and records the reason.
	rep3, _ := s.Report(ctx, db.ChangeInput{TaskID: id, To: "nao_pont", PersonID: lider.ID}, t0)
	got, err = s.Resolve(ctx, rep3.ID, false, fech.ID, "foi pontuada sim", isScore, t0)
	if err != nil || got.Resolution != "rejected" || got.RejectReason != "foi pontuada sim" {
		t.Fatalf("reject: %+v %v", got, err)
	}
	card, _ = s.Card(ctx, g, id)
	if card.Status != "pontuada" || card.HasPending() {
		t.Errorf("after reject: %+v", card)
	}

	// Confirming a report after the task moved on is refused.
	rep4, _ := s.Report(ctx, db.ChangeInput{TaskID: id, To: "nao_pont", PersonID: lider.ID}, t0)
	s.Pool.Exec(ctx, `UPDATE task SET status = 'entregue' WHERE id = $1`, id)
	if _, err := s.Resolve(ctx, rep4.ID, true, fech.ID, "", isScore, t0); !errors.Is(err, db.ErrConflict) {
		t.Errorf("stale confirm: %v", err)
	}
	// A direct change by Fechamento supersedes a pending report.
	s.ApplyStatus(ctx, db.ChangeInput{TaskID: id, To: "nao_entregue", PersonID: fech.ID}, t0)
	if ch, _ := s.GetChange(ctx, rep4.ID); ch.Resolution != "superseded" {
		t.Errorf("direct change should supersede: %+v", ch)
	}
	if _, err := s.Resolve(ctx, 99999, true, fech.ID, "", isScore, t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("unknown report: %v", err)
	}
	if _, err := s.GetChange(ctx, 99999); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("unknown change: %v", err)
	}
	if _, err := s.Report(ctx, db.ChangeInput{TaskID: id, Seen: "pendente", To: "x"}, t0); !errors.Is(err, db.ErrConflict) {
		t.Errorf("stale report: %v", err)
	}
}

func TestConcurrentConfirmations(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	lider := person(t, s, g, "Leo", domain.Grant{Role: config.RoleLiderSetor, Setor: "artistica"})
	fech := person(t, s, g, "Fê", domain.Grant{Role: config.RoleFechamento})
	id := newTask(t, s, g, 3)
	rep, _ := s.Report(ctx, db.ChangeInput{TaskID: id, To: "entregue", PersonID: lider.ID}, t0)

	// Two Fechamento members tap Confirmar at the same time.
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = s.Resolve(ctx, rep.ID, true, fech.ID, "", isScore, t0)
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if !errors.Is(err, db.ErrNoPending) {
			t.Errorf("unexpected: %v", err)
		}
	}
	if ok != 1 {
		t.Errorf("exactly one confirmation should win, got %d", ok)
	}
}

func TestBoardFiltersAndEdits(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	a := newTask(t, s, g, 4)
	b := newTask(t, s, g, 5)
	s.Pool.Exec(ctx, `UPDATE task SET lote = 2 WHERE id = $1`, a)
	if err := s.MoveTask(ctx, b, "rua", "massa", t0); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		f    db.BoardFilter
		want int
	}{
		{db.BoardFilter{}, 2},
		{db.BoardFilter{Lote: "lote"}, 1},
		{db.BoardFilter{Lote: "fora"}, 1},
		{db.BoardFilter{Lote: "2"}, 1},
		{db.BoardFilter{Lote: "3"}, 0},
		{db.BoardFilter{Setores: []string{"rua"}}, 1},
		{db.BoardFilter{Setores: []string{}}, 0},
	}
	for _, tt := range tests {
		cs, err := s.Cards(ctx, g, tt.f)
		if err != nil || len(cs) != tt.want {
			t.Errorf("filter %+v: %d cards, %v", tt.f, len(cs), err)
		}
	}
	if _, err := s.Cards(ctx, g, db.BoardFilter{Lote: "dois"}); err == nil {
		t.Error("bad lote filter")
	}
	cb, _ := s.Card(ctx, g, b)
	if cb.Setor != "rua" || cb.Subsetor != "massa" || cb.SetorName != "Rua" || cb.SetorColor == "" {
		t.Errorf("moved card: %+v", cb)
	}
	if _, err := s.Card(ctx, g, 99999); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("missing card: %v", err)
	}
	if err := s.MoveTask(ctx, 99999, "rua", "", t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("move missing: %v", err)
	}

	// Conteúdo: changing it un-confers; setting the same value doesn't.
	s.SetConteudo(ctx, a, "1 vídeo em pendrive", t0)
	s.Pool.Exec(ctx, `UPDATE task SET conferida = true WHERE id = $1`, a)
	s.SetConteudo(ctx, a, "1 vídeo em pendrive", t0)
	if ca, _ := s.Card(ctx, g, a); !ca.Conferida {
		t.Error("same conteúdo should keep conferida")
	}
	s.SetConteudo(ctx, a, "2 vídeos", t0)
	if ca, _ := s.Card(ctx, g, a); ca.Conferida || ca.Conteudo != "2 vídeos" {
		t.Errorf("changed conteúdo should un-confer: %+v", ca)
	}
	if err := s.SetConteudo(ctx, 99999, "x", t0); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("conteúdo missing: %v", err)
	}

	cats, err := s.Categorias(ctx, g)
	if err != nil || len(cats) != len(c.Source.Categorias) {
		t.Errorf("categorias: %d %v", len(cats), err)
	}
	if gg, err := s.TaskGincana(ctx, a); err != nil || gg != g {
		t.Errorf("task gincana: %q %v", gg, err)
	}
	if _, err := s.TaskGincana(ctx, 99999); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
}

func TestSecrets(t *testing.T) {
	a, ha := db.NewSecret()
	b, _ := db.NewSecret()
	if a == b || len(ha) != 32 || string(db.HashSecret(a)) != string(ha) {
		t.Error("secrets")
	}
}
