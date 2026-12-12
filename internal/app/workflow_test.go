package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/domain"
)

func (f *fixture) mk(t *testing.T, name string, tg int64, grants ...domain.Grant) db.Person {
	t.Helper()
	id, err := f.s.CreatePerson(ctx, f.cfg.Gincana.ID, name, grants)
	if err != nil {
		t.Fatal(err)
	}
	if tg != 0 {
		f.s.Pool.Exec(ctx, `UPDATE person SET telegram_user_id = $2 WHERE id = $1`, id, tg)
	}
	p, _ := f.s.GetPerson(ctx, id)
	return p
}

func (f *fixture) sentTo(t *testing.T, target string) []queued {
	var out []queued
	for _, q := range f.outbox(t) {
		if q.target == target {
			out = append(out, q)
		}
	}
	return out
}

func TestLoteWorkflow(t *testing.T) {
	f := setup(t)
	a := f.task(t, 10, 1, catArt)
	b := f.task(t, 11, 1, catArt)
	lg := f.mk(t, "Gui", 300, domain.Grant{Role: config.RoleLiderGeral})
	resp := f.mk(t, "Rê", 400, domain.Grant{Role: config.RoleFechamento})

	// Times and places come from the Líderes Gerais at the start.
	at := f.a.Now().Add(20 * time.Minute)
	if err := f.a.SetLoteInfo(ctx, lg, 1, &at, " Ginásio "); err != nil {
		t.Fatal(err)
	}
	if err := f.a.SetLoteInfo(ctx, f.lider, 1, &at, "x"); !errors.Is(err, ErrForbidden) {
		t.Errorf("líder de setor setting lote info: %v", err)
	}
	if err := f.a.AssignLote(ctx, f.fech, 1, lg.ID, resp.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.a.AssignLote(ctx, f.fech, 1, f.lider.ID, 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("a líder de setor can't deliver a lote: %v", err)
	}
	if err := f.a.AssignLote(ctx, f.fech, 1, 0, lg.ID); !errors.Is(err, ErrInvalid) {
		t.Errorf("responsável must be Fechamento: %v", err)
	}
	if err := f.a.AssignLote(ctx, f.fech, 1, 99999, 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown person: %v", err)
	}
	if err := f.a.AssignLote(ctx, lg, 1, lg.ID, 0); !errors.Is(err, ErrForbidden) {
		t.Errorf("LG assigning: %v", err)
	}

	// Packing: conteúdo first, checking implies packing, Fechamento only.
	if err := f.a.SetPacking(ctx, f.fech, a, true, true); !errors.Is(err, ErrInvalid) {
		t.Errorf("checking without conteúdo: %v", err)
	}
	f.a.SetConteudo(ctx, f.lider, a, "1 vídeo")
	if err := f.a.SetPacking(ctx, f.fech, a, false, true); err != nil {
		t.Fatal(err)
	}
	if err := f.a.SetPacking(ctx, f.lider, a, true, false); !errors.Is(err, ErrForbidden) {
		t.Errorf("líder packing: %v", err)
	}
	fora := f.task(t, 12, 0, catArt)
	if err := f.a.SetPacking(ctx, f.fech, fora, true, false); !errors.Is(err, ErrInvalid) {
		t.Errorf("fora de lote packing: %v", err)
	}

	v, err := f.a.Lote(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Tasks) != 2 || v.Packed != 1 || v.Checked != 1 || v.Missing != 1 || v.ReadyPct != 50 || v.Place != "Ginásio" || v.LiderGeralName != "Gui" {
		t.Errorf("lote view: %+v", v)
	}
	all, _ := f.a.Lotes(ctx)
	if len(all) != 1 {
		t.Errorf("lotes: %d", len(all))
	}

	// Ficha transcribed; a later conteúdo change alerts the responsável.
	if err := f.a.SetFichaState(ctx, f.fech, 1, "transcrita"); err != nil {
		t.Fatal(err)
	}
	if err := f.a.SetFichaState(ctx, f.fech, 1, "perdida"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad ficha state: %v", err)
	}
	if err := f.a.SetFichaState(ctx, f.lider, 1, "assinada"); !errors.Is(err, ErrForbidden) {
		t.Errorf("líder ficha: %v", err)
	}
	f.a.SetConteudo(ctx, f.lider, a, "2 vídeos")
	alerts := f.sentTo(t, "400")
	if len(alerts) != 1 || !strings.Contains(alerts[0].msg.Text, "Ficha do Lote 1 precisa ser refeita") {
		t.Errorf("ficha alert to responsável: %+v", alerts)
	}
	// Saving the same text again isn't a change.
	f.a.SetConteudo(ctx, f.lider, a, "2 vídeos")
	if n := len(f.sentTo(t, "400")); n != 1 {
		t.Errorf("unchanged conteúdo should not alert again, got %d", n)
	}

	// Delivery: the changed conteúdo un-checked task a, so nothing is checked.
	f.a.SetPacking(ctx, f.fech, a, true, true)
	delivered, missed, err := f.a.DeliverLote(ctx, f.fech, 1)
	if err != nil || delivered != 1 || missed != 1 {
		t.Fatalf("deliver: %d %d %v", delivered, missed, err)
	}
	ca, _ := f.s.Card(ctx, f.cfg.Gincana.ID, a)
	cb, _ := f.s.Card(ctx, f.cfg.Gincana.ID, b)
	if ca.Status != "entregue" || cb.Status != "nao_entregue" {
		t.Errorf("after delivery: %s %s", ca.Status, cb.Status)
	}
	if _, _, err := f.a.DeliverLote(ctx, f.fech, 1); !errors.Is(err, ErrInvalid) {
		t.Errorf("delivering twice: %v", err)
	}
	if _, _, err := f.a.DeliverLote(ctx, lg, 1); !errors.Is(err, ErrForbidden) {
		t.Errorf("LG delivering in the system: %v", err)
	}
	q := f.sentTo(t, "-1900")
	if !strings.Contains(q[len(q)-1].msg.Text, "Lote 1 entregue") {
		t.Errorf("fechamento summary: %+v", q[len(q)-1])
	}
}

func TestEntregaWorkflow(t *testing.T) {
	f := setup(t)
	task := f.task(t, 20, 0, catArt)
	lg := f.mk(t, "Gui", 300, domain.Grant{Role: config.RoleLiderGeral})
	lg2 := f.mk(t, "Gabi", 301, domain.Grant{Role: config.RoleLiderGeral})
	lrua := f.mk(t, "Rafa", 302, domain.Grant{Role: config.RoleLiderRua})

	// Requests: setor, place required, no Lote tasks.
	if _, err := f.a.RequestEntrega(ctx, f.lider, task, "  ", nil, ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("no place: %v", err)
	}
	if _, err := f.a.RequestEntrega(ctx, f.outro, task, "Quadra", nil, ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("other setor: %v", err)
	}
	lote := f.task(t, 21, 2, catArt)
	if _, err := f.a.RequestEntrega(ctx, f.lider, lote, "Quadra", nil, ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("lote task: %v", err)
	}
	earliest := f.a.Now().Add(15 * time.Minute)
	e, err := f.a.RequestEntrega(ctx, f.lider, task, "Quadra", &earliest, "com fantasias")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.a.RequestEntrega(ctx, f.lider, task, "Quadra", nil, ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("second request: %v", err)
	}
	if q := f.sentTo(t, "-1900"); len(q) != 1 || !strings.Contains(q[0].msg.Text, "🚚 Leo pede entrega: Quadra, a partir de") {
		t.Errorf("fechamento heard: %+v", q)
	}

	// Who can take it: LGs yes, the Líder de Rua no (not a Rua task).
	opts, err := f.a.Lideres(ctx, func() *db.Card { c, _ := f.s.Card(ctx, f.cfg.Gincana.ID, task); return &c }())
	if err != nil {
		t.Fatal(err)
	}
	eligible := map[string]bool{}
	for _, o := range opts {
		eligible[o.Person.Name] = o.Eligible
	}
	if !eligible["Gui"] || !eligible["Gabi"] || eligible["Rafa"] || len(opts) != 4 { // + f.lgeral
		t.Errorf("eligibility: %v", eligible)
	}
	if _, err := f.a.AssignEntrega(ctx, f.fech, e.ID, lrua.ID); !errors.Is(err, ErrInvalid) {
		t.Errorf("líder de rua on artística: %v", err)
	}
	if _, err := f.a.AssignEntrega(ctx, f.fech, e.ID, f.lider.ID); !errors.Is(err, ErrInvalid) {
		t.Errorf("not a líder: %v", err)
	}
	if _, err := f.a.AssignEntrega(ctx, f.lider, e.ID, lg.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("only Fechamento assigns: %v", err)
	}

	// Gui is busy with another delivery and marked himself unavailable: warnings.
	other := f.task(t, 22, 0, catArt)
	e2, _ := f.a.RequestEntrega(ctx, f.lider, other, "Pátio", nil, "")
	f.a.AssignEntrega(ctx, f.fech, e2.ID, lg.ID)
	f.a.SetAvailable(ctx, lg, lg.ID, false)
	warnings, err := f.a.AssignEntrega(ctx, f.fech, e.ID, lg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if w := strings.Join(warnings, "|"); !strings.Contains(w, "indisponível") || !strings.Contains(w, "já com a tarefa 022") {
		t.Errorf("warnings: %v", warnings)
	}
	dms := f.sentTo(t, "300")
	if len(dms) != 2 || len(dms[1].msg.Buttons[0]) != 3 || dms[1].msg.Buttons[0][0].Data != fmt.Sprint(CallbackEntregaAceitar, e.ID) {
		t.Errorf("líder DM with buttons: %+v", dms)
	}

	// Only the assigned líder acts on it.
	if _, err := f.a.LiderAction(ctx, lg2, e.ID, ActionAceitar, nil); !errors.Is(err, ErrForbidden) {
		t.Errorf("other LG: %v", err)
	}
	if got, err := f.a.LiderAction(ctx, lg, e.ID, ActionAceitar, nil); err != nil || got.State != EntregaAceita {
		t.Fatalf("accept: %+v %v", got, err)
	}
	if got, _ := f.a.LiderAction(ctx, lg, e.ID, ActionAceitar, nil); got.State != EntregaAceita {
		t.Error("tapping twice is harmless")
	}
	f.a.LiderAction(ctx, lg, e.ID, ActionACaminho, nil)
	pts := 380
	got, err := f.a.LiderAction(ctx, lg, e.ID, ActionRealizada, &pts)
	if err != nil || got.State != EntregaRealizada {
		t.Fatalf("done: %+v %v", got, err)
	}
	if _, err := f.a.LiderAction(ctx, lg, e.ID, ActionACaminho, nil); !errors.Is(err, db.ErrConflict) {
		t.Errorf("going back: %v", err)
	}
	if _, err := f.a.LiderAction(ctx, lg, e.ID, "voar", nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad action: %v", err)
	}
	// Delivering reported the score for Fechamento to confirm.
	c, _ := f.s.Card(ctx, f.cfg.Gincana.ID, task)
	if !c.HasPending() || c.PendingTo != "pontuada" || *c.PendingPoints != 380 {
		t.Errorf("score report after delivery: %+v", c)
	}

	// Cancel: setor or Fechamento; not another setor.
	if err := f.a.CancelEntrega(ctx, f.outro, e2.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("other setor cancelling: %v", err)
	}
	if err := f.a.CancelEntrega(ctx, f.lider, e2.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.a.CancelEntrega(ctx, f.lider, e2.ID); !errors.Is(err, db.ErrConflict) {
		t.Errorf("cancelling twice: %v", err)
	}
	if q := f.sentTo(t, "300"); !strings.Contains(q[len(q)-1].msg.Text, "Entrega cancelada") {
		t.Errorf("líder told about the cancel: %+v", q[len(q)-1])
	}

	// Availability: líderes set their own; Fechamento anyone's.
	if err := f.a.SetAvailable(ctx, f.lider, f.lider.ID, false); !errors.Is(err, ErrForbidden) {
		t.Errorf("non-líder availability: %v", err)
	}
	if err := f.a.SetAvailable(ctx, lg2, lg.ID, true); !errors.Is(err, ErrForbidden) {
		t.Errorf("setting someone else's: %v", err)
	}
	if err := f.a.SetAvailable(ctx, f.fech, lg.ID, true); err != nil {
		t.Error(err)
	}

	// Who sees which deliveries.
	if es, _ := f.a.EntregasFor(ctx, f.fech, false); len(es) != 2 {
		t.Errorf("fechamento sees all: %d", len(es))
	}
	if es, _ := f.a.EntregasFor(ctx, lg2, false); len(es) != 0 {
		t.Errorf("Gabi has none: %d", len(es))
	}
	if es, _ := f.a.EntregasFor(ctx, f.outro, false); len(es) != 0 {
		t.Errorf("rua sees none of artística's: %d", len(es))
	}
	if es, _ := f.a.EntregasFor(ctx, f.lider, true); len(es) != 0 {
		t.Errorf("no active ones left: %d", len(es))
	}
	for _, s := range []string{EntregaSolicitada, EntregaAtribuida, EntregaAceita, EntregaACaminho, EntregaRealizada, EntregaCancelada, "x"} {
		if EntregaStateName(s) == "" {
			t.Error("state names")
		}
	}
}

func TestLiderDeRuaOnRuaTask(t *testing.T) {
	f := setup(t)
	lrua := f.mk(t, "Rafa", 302, domain.Grant{Role: config.RoleLiderRua})
	mesa := f.mk(t, "Mesa", 0, domain.Grant{Role: config.RoleMesa})
	id := f.task(t, 60, 0, catArt)
	f.s.MoveTask(ctx, id, "rua", "", f.a.Now())
	e, err := f.a.RequestEntrega(ctx, mesa, id, "Praça", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.a.AssignEntrega(ctx, f.fech, e.ID, lrua.ID); err != nil {
		t.Errorf("líder de rua on a Fora de Lote Rua task: %v", err)
	}
}

func TestAvisos(t *testing.T) {
	f := setup(t)
	f.mk(t, "Gui", 300, domain.Grant{Role: config.RoleLiderGeral})
	mesa := f.mk(t, "Mesa", 0, domain.Grant{Role: config.RoleMesa})

	if _, _, err := f.a.SendAviso(ctx, f.lider, "oi", false, AvisoTarget{All: true}); !errors.Is(err, ErrForbidden) {
		t.Errorf("líder sending: %v", err)
	}
	for _, bad := range []AvisoTarget{{Setores: []string{"teatro"}}, {Roles: []string{"rei"}}} {
		if _, _, err := f.a.SendAviso(ctx, f.fech, "oi", false, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("bad target %+v: %v", bad, err)
		}
	}
	if _, _, err := f.a.SendAviso(ctx, f.fech, "  ", false, AvisoTarget{All: true}); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty: %v", err)
	}
	if _, _, err := f.a.SendAviso(ctx, f.fech, "x", false, AvisoTarget{Setores: []string{"charada"}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("nobody in charada: %v", err)
	}

	// Rua (setor roles + Mesa) and the Líderes Gerais.
	id, n, err := f.a.SendAviso(ctx, f.fech, "Reunião <já>", true, AvisoTarget{Setores: []string{"rua"}, Roles: []string{config.RoleLiderGeral}})
	if err != nil || n != 4 { // Rui (rua), Mesa, Gui and f.lgeral
		t.Fatalf("send: %d %v", n, err)
	}
	av, _ := f.s.GetAviso(ctx, id)
	if av.Targets != "Setores: Rua · Líderes Gerais" || !av.Urgent {
		t.Errorf("aviso: %+v", av)
	}
	dm := f.sentTo(t, "300")
	if len(dm) != 1 || !strings.Contains(dm[0].msg.Text, "🚨 <b>AVISO URGENTE") || !strings.Contains(dm[0].msg.Text, "Reunião &lt;já&gt;") ||
		dm[0].msg.Buttons[0][0].Data != fmt.Sprint(CallbackAviso, id) {
		t.Errorf("DM: %+v", dm)
	}
	if err := f.a.AckAviso(ctx, mesa, id); err != nil {
		t.Error(err)
	}
	if err := f.a.AckAviso(ctx, f.lider, id); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("non-recipient ack: %v", err)
	}

	// Everyone, minus the sender.
	_, n, _ = f.a.SendAviso(ctx, f.fech, "Bom dia", false, AvisoTarget{All: true})
	if n != 5 {
		t.Errorf("all: %d", n)
	}
	if f.a.describeTarget(AvisoTarget{All: true}) != "Todos" {
		t.Error("describe all")
	}
	for _, r := range append(config.Roles, "x") {
		if RoleLabel(r) == "" {
			t.Error("role labels")
		}
	}
}

func TestReminders(t *testing.T) {
	f := setup(t)
	now := f.a.Now()
	ready := f.task(t, 30, 1, catArt)
	late := f.task(t, 31, 1, catArt)
	_ = ready
	f.s.Pool.Exec(ctx, `UPDATE task SET status = 'com_fech', conteudo = 'x', embalada = true, conferida = true WHERE id = $1`, ready)
	f.task(t, 32, 2, catArt) // lote 2 has no time yet
	lg := f.mk(t, "Gui", 300, domain.Grant{Role: config.RoleLiderGeral})

	at := now.Add(25 * time.Minute)
	f.a.SetLoteInfo(ctx, f.fech, 1, &at, "Ginásio")
	f.a.AssignLote(ctx, f.fech, 1, lg.ID, 0)

	// Before the gincana starts, a lote without a time is fine.
	f.cfg.Gincana.Start = now.Add(time.Hour)
	n, err := f.a.Reminders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	fech := f.sentTo(t, "-1900")
	if len(fech) != 1 || !strings.Contains(fech[0].msg.Text, "Lote 1</b> às") || !strings.Contains(fech[0].msg.Text, "1 não entregues à Fechamento") ||
		!strings.Contains(fech[0].msg.Text, "ficha não transcrita") || !strings.Contains(fech[0].msg.Text, "Ginásio") {
		t.Errorf("lote reminder: %+v", fech)
	}
	if setor := f.sentTo(t, "-1001"); len(setor) != 1 || !strings.Contains(setor[0].msg.Text, "031") {
		t.Errorf("setor reminder: %+v", setor)
	}
	if dm := f.sentTo(t, "300"); len(dm) != 1 {
		t.Errorf("LG reminder: %+v", dm)
	}
	if n != 2 {
		t.Errorf("queued %d", n)
	}
	// Running again in the same minute: nothing new.
	if n, _ := f.a.Reminders(ctx); n != 0 {
		t.Errorf("reminders must be deduplicated, got %d", n)
	}

	// Once the gincana started, lote 2 without a time is flagged.
	f.cfg.Gincana.Start = now.Add(-time.Hour)
	f.a.Reminders(ctx)
	if q := f.sentTo(t, "-1900"); !strings.Contains(q[len(q)-1].msg.Text, "Lote 2</b> ainda não tem horário") {
		t.Errorf("missing time: %+v", q[len(q)-1])
	}

	// A delivery nobody took for 10 minutes escalates.
	fora := f.task(t, 40, 0, catArt)
	f.a.RequestEntrega(ctx, f.lider, fora, "Quadra", nil, "")
	f.a.Now = func() time.Time { return now.Add(11 * time.Minute) }
	f.a.Reminders(ctx)
	if q := f.sentTo(t, "-1900"); !strings.Contains(q[len(q)-1].msg.Text, "há 11 min sem Líder Geral") {
		t.Errorf("escalation: %+v", q[len(q)-1])
	}

	// When everything is ready the reminder says so.
	f.s.Pool.Exec(ctx, `UPDATE task SET status = 'com_fech', conteudo = 'y', embalada = true, conferida = true WHERE id = $1`, late)
	f.a.SetFichaState(ctx, f.fech, 1, "transcrita")
	at2 := f.a.Now().Add(10 * time.Minute)
	f.a.SetLoteInfo(ctx, f.fech, 1, &at2, "")
	f.a.Reminders(ctx)
	if q := f.sentTo(t, "-1900"); !strings.Contains(q[len(q)-1].msg.Text, "tudo pronto ✅") {
		t.Errorf("ready: %+v", q[len(q)-1])
	}
}
