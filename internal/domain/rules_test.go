package domain

import (
	"errors"
	"testing"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
)

func rules(t *testing.T) *Rules {
	t.Helper()
	c, err := config.Load("../../config/liberato-2027.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return NewRules(c)
}

func actor(grants ...Grant) Actor { return Actor{PersonID: 1, Grants: grants} }

var (
	liderArt   = Grant{Role: config.RoleLiderSetor, Setor: "artistica"}
	fechSetArt = Grant{Role: config.RoleFechamentoSetor, Setor: "artistica"}
	liderRua   = Grant{Role: config.RoleLiderSetor, Setor: "rua"}
	mesa       = Grant{Role: config.RoleMesa}
	lg         = Grant{Role: config.RoleLiderGeral}
	lrua       = Grant{Role: config.RoleLiderRua}
	fech       = Grant{Role: config.RoleFechamento}
)

func fora(setor, status string) TaskRef { return TaskRef{Setor: setor, Status: status} }
func lote(setor, status string) TaskRef { return TaskRef{Setor: setor, Lote: 2, Status: status} }

// TestStatusMatrix encodes docs/design.md §5.5 decision by decision.
func TestStatusMatrix(t *testing.T) {
	r := rules(t)
	tests := []struct {
		name string
		a    Actor
		task TaskRef
		to   string
		want Decision
		err  error
	}{
		// Working statuses: setor, direct.
		{"líder: em andamento", actor(liderArt), fora("artistica", "pendente"), "andamento", Direct, nil},
		{"líder: em busca de item", actor(liderArt), lote("artistica", "andamento"), "busca_item", Direct, nil},
		{"fechamento de setor = líder", actor(fechSetArt), fora("artistica", "pendente"), "andamento", Direct, nil},
		{"líder of another setor", actor(liderArt), fora("charada", "pendente"), "andamento", Forbidden, ErrNotAllowed},

		// Entregue à Fechamento: Lote only, setor reports, Fechamento confirms.
		{"com_fech on lote is a report", actor(liderArt), lote("artistica", "busca_item"), "com_fech", Report, nil},
		{"com_fech on fora is invalid", actor(liderArt), fora("artistica", "busca_item"), "com_fech", Forbidden, ErrLoteOnly},
		{"com_fech on fora invalid even for fechamento", actor(fech), fora("artistica", "busca_item"), "com_fech", Forbidden, ErrLoteOnly},

		// Outcomes, Fora de Lote: setor or Líder Geral report.
		{"líder reports fora entregue", actor(liderArt), fora("artistica", "andamento"), "entregue", Report, nil},
		{"fechamento de setor reports fora pontuada", actor(fechSetArt), fora("artistica", "entregue"), "pontuada", Report, nil},
		{"LG reports fora pontuada", actor(lg), fora("esportiva", "andamento"), "pontuada", Report, nil},
		{"LG reports fora não pontuada", actor(lg), fora("charada", "entregue"), "nao_pont", Report, nil},

		// Outcomes, Lote: Fechamento or Líder Geral; not the setor.
		{"líder may not report lote outcome", actor(liderArt), lote("artistica", "com_fech"), "entregue", Forbidden, ErrNotAllowed},
		{"LG reports lote entregue", actor(lg), lote("artistica", "com_fech"), "entregue", Report, nil},
		{"fechamento sets lote pontuada directly", actor(fech), lote("artistica", "entregue"), "pontuada", Direct, nil},

		// Não entregue / Pendente: Fechamento only.
		{"líder may not set não entregue", actor(liderArt), fora("artistica", "andamento"), "nao_entregue", Forbidden, ErrFechamentoOnly},
		{"LG may not set não entregue", actor(lg), fora("artistica", "andamento"), "nao_entregue", Forbidden, ErrFechamentoOnly},
		{"fechamento sets não entregue", actor(fech), fora("artistica", "andamento"), "nao_entregue", Direct, nil},
		{"nobody but fechamento reverts to pendente", actor(liderArt), fora("artistica", "andamento"), "pendente", Forbidden, ErrFechamentoOnly},
		{"fechamento reverts to pendente", actor(fech), fora("artistica", "andamento"), "pendente", Direct, nil},

		// Líder Geral has no working-status powers.
		{"LG may not set em andamento", actor(lg), fora("artistica", "pendente"), "andamento", Forbidden, ErrNotAllowed},

		// Mesa: Líder de Setor for Rua only.
		{"mesa on rua task", actor(mesa), fora("rua", "pendente"), "andamento", Direct, nil},
		{"mesa reports rua fora outcome", actor(mesa), fora("rua", "andamento"), "entregue", Report, nil},
		{"mesa on artística task", actor(mesa), fora("artistica", "pendente"), "andamento", Forbidden, ErrNotAllowed},

		// Líder de Rua: Fora de Lote Rua only.
		{"líder de rua reports fora rua", actor(lrua), fora("rua", "andamento"), "pontuada", Report, nil},
		{"líder de rua on lote rua", actor(lrua), lote("rua", "com_fech"), "entregue", Forbidden, ErrNotAllowed},
		{"líder de rua on fora artística", actor(lrua), fora("artistica", "andamento"), "entregue", Forbidden, ErrNotAllowed},

		// Multiple grants: the most permissive wins.
		{"líder of two setores", actor(liderArt, liderRua), fora("rua", "pendente"), "andamento", Direct, nil},
		{"fechamento plus líder: fechamento wins", actor(liderArt, fech), fora("artistica", "andamento"), "entregue", Direct, nil},

		// Nobody.
		{"no grants", actor(), fora("artistica", "pendente"), "andamento", Forbidden, ErrNotAllowed},

		// Invalid transitions.
		{"same status", actor(fech), fora("artistica", "andamento"), "andamento", Forbidden, ErrSameStatus},
		{"unknown status", actor(fech), fora("artistica", "andamento"), "voando", Forbidden, ErrUnknownStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.StatusChange(tt.a, tt.task, tt.to)
			if got != tt.want {
				t.Errorf("decision = %s, want %s (err %v)", got, tt.want, err)
			}
			if tt.err == nil && err != nil {
				t.Errorf("unexpected error %v", err)
			}
			if tt.err != nil && !errors.Is(err, tt.err) {
				t.Errorf("error = %v, want %v", err, tt.err)
			}
			if got == Forbidden && err == nil {
				t.Error("a forbidden decision must explain why")
			}
		})
	}
}

func TestDecisionString(t *testing.T) {
	for d, want := range map[Decision]string{Direct: "direct", Report: "report", Forbidden: "forbidden"} {
		if d.String() != want {
			t.Errorf("%d.String() = %s", d, d.String())
		}
	}
}

func TestAllPermissionGrantsEverything(t *testing.T) {
	c, err := config.Load("../../config/liberato-2027.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// A role with all: true but not named fechamento (e.g. a future admin role
	// mapped onto lider_geral) gets everything that isn't structurally invalid.
	p := c.Permissions[config.RoleLiderGeral]
	p.All = true
	c.Permissions[config.RoleLiderGeral] = p
	r := NewRules(c)
	if d, err := r.StatusChange(actor(lg), fora("artistica", "pendente"), "andamento"); d != Direct || err != nil {
		t.Errorf("got %s %v", d, err)
	}
	if err := r.CanFillConteudo(actor(lg), lote("artistica", "pendente")); err != nil {
		t.Errorf("all should allow conteúdo: %v", err)
	}
}

func TestLiderDeRuaReplacementConfig(t *testing.T) {
	c, err := config.Load("../../config/liberato-2027.yaml")
	if err != nil {
		t.Fatal(err)
	}
	r := NewRules(c)
	c.LideresGerais.LiderDeRuaCanReplace.Lote = "lote"
	// In scope, but the role still needs report_lote to report a lote outcome.
	if d, _ := r.StatusChange(actor(lrua), lote("rua", "com_fech"), "entregue"); d != Forbidden {
		t.Errorf("lote mode without report_lote: got %s", d)
	}
	p := c.Permissions[config.RoleLiderRua]
	p.ReportLote = []string{"entregue"}
	c.Permissions[config.RoleLiderRua] = p
	if d, _ := r.StatusChange(actor(lrua), lote("rua", "com_fech"), "entregue"); d != Report {
		t.Errorf("lote mode with report_lote: got %s", d)
	}
	if d, _ := r.StatusChange(actor(lrua), fora("rua", "andamento"), "entregue"); d != Forbidden {
		t.Errorf("lote mode on fora: got %s", d)
	}
	p.ReportLote = nil
	c.Permissions[config.RoleLiderRua] = p
	c.LideresGerais.LiderDeRuaCanReplace.Lote = ""
	c.LideresGerais.LiderDeRuaCanReplace.Setor = ""
	if d, _ := r.StatusChange(actor(lrua), lote("artistica", "com_fech"), "entregue"); d != Forbidden {
		t.Errorf("no report_lote for líder de rua: got %s", d)
	}
	if d, _ := r.StatusChange(actor(lrua), fora("artistica", "andamento"), "entregue"); d != Report {
		t.Errorf("unrestricted líder de rua on fora: got %s", d)
	}
}

func TestOtherPermissions(t *testing.T) {
	r := rules(t)

	if err := r.CanConfirm(actor(fech)); err != nil {
		t.Error(err)
	}
	if err := r.CanConfirm(actor(liderArt, lg)); !errors.Is(err, ErrNotFechamento) {
		t.Errorf("only fechamento confirms, got %v", err)
	}
	if err := r.CanManage(actor(lg)); err == nil {
		t.Error("LG may not manage")
	}

	// Conteúdo: Lote tasks, setor roles and Fechamento.
	if err := r.CanFillConteudo(actor(fechSetArt), lote("artistica", "busca_item")); err != nil {
		t.Error(err)
	}
	if err := r.CanFillConteudo(actor(liderArt), fora("artistica", "busca_item")); !errors.Is(err, ErrLoteOnly) {
		t.Errorf("conteúdo is Lote only, got %v", err)
	}
	if err := r.CanFillConteudo(actor(lg), lote("artistica", "busca_item")); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("LG has no conteúdo permission, got %v", err)
	}
	if err := r.CanFillConteudo(actor(fech), lote("charada", "busca_item")); err != nil {
		t.Error(err)
	}

	// Delivery requests: Fora de Lote, setor roles (incl. Fechamento de Setor and Mesa).
	for _, g := range []Grant{liderArt, fechSetArt} {
		if err := r.CanRequestEntrega(actor(g), fora("artistica", "andamento")); err != nil {
			t.Errorf("%s should request entregas: %v", g.Role, err)
		}
	}
	if err := r.CanRequestEntrega(actor(mesa), fora("rua", "andamento")); err != nil {
		t.Errorf("mesa should request rua entregas: %v", err)
	}
	if err := r.CanRequestEntrega(actor(liderArt), lote("artistica", "andamento")); err == nil {
		t.Error("lote tasks are delivered in the lote")
	}
	if err := r.CanRequestEntrega(actor(lg), fora("artistica", "andamento")); err == nil {
		t.Error("LG doesn't request entregas")
	}

	// Subsetor assignment.
	if err := r.CanAssignSubsetor(actor(liderArt), fora("artistica", "pendente")); err != nil {
		t.Error(err)
	}
	if err := r.CanAssignSubsetor(actor(liderArt), fora("rua", "pendente")); err == nil {
		t.Error("only within own setor")
	}
}

func TestValidateScore(t *testing.T) {
	r := rules(t)
	n := func(v int) *int { return &v }
	tests := []struct {
		to      string
		points  *int
		wantErr bool
	}{
		{"pontuada", n(350), false},
		{"pontuada", n(0), false},
		{"pontuada", nil, true},
		{"pontuada", n(-1), true},
		{"entregue", nil, false},
		{"entregue", n(10), true},
		{"voando", nil, true},
	}
	for _, tt := range tests {
		err := r.ValidateScore(tt.to, tt.points)
		if (err != nil) != tt.wantErr {
			t.Errorf("ValidateScore(%s, %v) = %v", tt.to, tt.points, err)
		}
	}
}

func TestValidateGrant(t *testing.T) {
	r := rules(t)
	tests := []struct {
		g       Grant
		wantErr bool
	}{
		{liderArt, false},
		{fech, false},
		{lg, false},
		{mesa, false},
		{Grant{Role: config.RoleLiderSetor}, true},                     // needs a setor
		{Grant{Role: config.RoleLiderSetor, Setor: "teatro"}, true},    // unknown setor
		{Grant{Role: config.RoleLiderGeral, Setor: "artistica"}, true}, // not setor-scoped
		{Grant{Role: "rei"}, true},
	}
	for _, tt := range tests {
		if err := r.ValidateGrant(tt.g); (err != nil) != tt.wantErr {
			t.Errorf("ValidateGrant(%+v) = %v", tt.g, err)
		}
	}
}

func TestActorHas(t *testing.T) {
	a := actor(liderArt, lg)
	if !a.Has(config.RoleLiderGeral) || a.Has(config.RoleFechamento) {
		t.Error("Has is wrong")
	}
}
