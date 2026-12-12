package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const examplePath = "../../config/liberato-2027.yaml"

func loadExample(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// mutate applies a textual replacement to the example config and fails the
// test if the replacement didn't match, so tests can't silently test nothing.
func mutate(t *testing.T, old, new string) []byte {
	t.Helper()
	b := string(loadExample(t))
	if !strings.Contains(b, old) {
		t.Fatalf("example config does not contain %q", old)
	}
	return []byte(strings.Replace(b, old, new, 1))
}

func TestExampleConfigIsValid(t *testing.T) {
	c, err := Load(examplePath)
	if err != nil {
		t.Fatalf("example config should be valid: %v", err)
	}
	if c.Location.String() != "America/Sao_Paulo" {
		t.Errorf("location = %s", c.Location)
	}
	wantStart := time.Date(2027, 4, 10, 8, 0, 0, 0, c.Location)
	if !c.Gincana.Start.Equal(wantStart) {
		t.Errorf("start = %s, want %s", c.Gincana.Start, wantStart)
	}
	if c.Gincana.Start.Weekday() != time.Saturday {
		t.Errorf("placeholder window should be a Saturday, got %s", c.Gincana.Start.Weekday())
	}
	if got := len(c.Schedule.Burst); got != 3 {
		t.Errorf("burst len = %d", got)
	}
	if c.Schedule.Burst[2].D() != 80*time.Second {
		t.Errorf("burst[2] = %s", c.Schedule.Burst[2].D())
	}
	if c.Deadlines.InternalMargin.D() != 20*time.Minute {
		t.Errorf("internal margin = %s", c.Deadlines.InternalMargin.D())
	}
	if c.Source.BaseURL != "https://equipeblackout.com" {
		t.Errorf("default base url = %q", c.Source.BaseURL)
	}
}

func TestExampleCategoriasMapping(t *testing.T) {
	c, err := Load(examplePath)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		categoria, setor, subsetor string
		mapped                     bool
	}{
		{"c50ac453d1925717378613d277d83d49", "artistica", "midias", true},     // Mídia
		{"f61bf06e01216518319062191ad95211", "artistica", "construcao", true}, // Confecção
		{"0094e9a3bd9ce1038f9c009b6e31b24b", "rua", "", true},                 // Caças (Objetos)
		{"93d99da798e3f2cd6a6cd39a249a45f1", "rua", "", true},                 // Relíquias
		{"928705d9fbcfa45c04ba468ff7d1da50", "esportiva", "", true},           // the 2025 "Esportivas" bug
		{"ffffffffffffffffffffffffffffffff", "diversas", "", false},           // unknown → fallback
	}
	for _, tt := range tests {
		setor, sub, mapped := c.SetorFor(tt.categoria)
		if setor != tt.setor || sub != tt.subsetor || mapped != tt.mapped {
			t.Errorf("SetorFor(%s) = %s/%s/%v, want %s/%s/%v", tt.categoria, setor, sub, mapped, tt.setor, tt.subsetor, tt.mapped)
		}
	}
}

func TestPermissionResolvesSameAs(t *testing.T) {
	c, err := Load(examplePath)
	if err != nil {
		t.Fatal(err)
	}
	lider := c.Permission(RoleLiderSetor)
	fs := c.Permission(RoleFechamentoSetor)
	if strings.Join(fs.SetStatus, ",") != strings.Join(lider.SetStatus, ",") || !fs.RequestEntrega {
		t.Errorf("fechamento_setor should equal lider_setor, got %+v", fs)
	}
	mesa := c.Permission(RoleMesa)
	if mesa.Setor != "rua" {
		t.Errorf("mesa keeps its own setor scope, got %q", mesa.Setor)
	}
	if !mesa.Conteudo || mesa.SameAs != "" {
		t.Errorf("mesa should inherit lider_setor permissions: %+v", mesa)
	}
	if got := c.Permission("nobody"); got.All || len(got.SetStatus) > 0 {
		t.Errorf("unknown role should have no permissions: %+v", got)
	}
}

func TestSubsetorName(t *testing.T) {
	c, err := Load(examplePath)
	if err != nil {
		t.Fatal(err)
	}
	if c.SubsetorName("artistica", "construcao") != "Construção" || c.SubsetorName("charada", "x") != "x" || c.SubsetorName("rua", "") != "" {
		t.Error("subsetor names")
	}
}

func TestStatusLookup(t *testing.T) {
	c, err := Load(examplePath)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := c.Status(StatusComFech)
	if !ok || !s.LoteOnly || !s.Confirm {
		t.Errorf("com_fech = %+v, %v", s, ok)
	}
	if _, ok := c.Status("nope"); ok {
		t.Error("unknown status found")
	}
}

func TestValidationErrors(t *testing.T) {
	tests := []struct {
		name     string
		old, new string
		wantErr  string
	}{
		{"unknown field", "ficha_template: blackout", "ficha_templat: blackout", "field ficha_templat not found"},
		{"bad timezone", "America/Sao_Paulo", "Mars/Olympus", "not a valid IANA zone"},
		{"window order", "end: 2027-04-10T16:00", "end: 2027-04-10T07:00", "end must be after start"},
		{"window format", "start: 2027-04-10T08:00", "start: 10/04/2027", "want YYYY-MM-DDTHH:MM"},
		{"categoria to unknown setor", `name: "Esportivas",      setor: esportiva`, `name: "Esportivas",      setor: esportivas`, `setor "esportivas" is not defined`},
		{"subsetor of wrong setor", "setor: artistica, subsetor: midias", "setor: artistica, subsetor: massa", `subsetor "massa" is not a subsetor of artistica`},
		{"fallback undefined", "fallback_setor: diversas", "fallback_setor: outros", `fallback_setor "outros"`},
		{"bad cron", `main: "1-59/5 * * * *"`, `main: "every five minutes"`, "schedule.main"},
		{"burst not increasing", "burst: [0s, 40s, 80s]", "burst: [0s, 80s, 40s]", "increasing"},
		{"burst too long", "burst: [0s, 40s, 80s]", "burst: [0s, 5m]", "overlaps the next"},
		{"bad duration", "internal_margin: 20m", "internal_margin: twenty", "invalid duration"},
		{"missing required status", "  - { id: nao_entregue, name: \"Não entregue\", fechamento_only: true }\n", "", `required status "nao_entregue"`},
		{"duplicate status", "{ id: busca_item,", "{ id: andamento,", `"andamento" defined twice`},
		{"permission unknown status", "report_lote: [entregue, pontuada, nao_pont]", "report_lote: [entregue, pontuado, nao_pont]", `unknown status "pontuado"`},
		{"unknown role", "  fechamento:       { all: true, avisos: true }", "  chefe:            { all: true }", `unknown role "chefe"`},
		{"same_as missing", "fechamento_setor: { same_as: lider_setor }", "fechamento_setor: { same_as: lider_geral_x }", `role "lider_geral_x" has no permissions`},
		{"source kind", "kind: blackout", "kind: esparta", `"esparta" is not supported`},
		{"bad color", `color: "e8590c"`, `color: "orange"`, "must be 6 hex digits"},
		{"bad setor id", "  charada:   {", "  Charada:   {", `setor id "Charada"`},
		{"name for unknown subsetor", `danca: "Dança"`, `teatro: "Teatro"`, `subsetor_names: "teatro"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(mutate(t, tt.old, tt.new))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestValidationReportsAllErrors(t *testing.T) {
	bad := strings.NewReplacer(
		"America/Sao_Paulo", "Nowhere/Here",
		"fallback_setor: diversas", "fallback_setor: outros",
	).Replace(string(loadExample(t)))
	_, err := Parse([]byte(bad))
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{"IANA zone", "fallback_setor"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

func TestMinimalConfigDefaults(t *testing.T) {
	min := `
gincana: { id: g1, name: G, timezone: UTC, window: { start: 2027-01-01T00:00, end: 2027-01-01T01:00 } }
setores: { a: { name: A } }
source: { kind: blackout, gincana_hash: h, base_url: "http://x/", categorias: { c1: { name: C, setor: a } }, fallback_setor: a }
schedule: { main: "*/5 * * * *" }
statuses:
  - { id: pendente, name: P }
  - { id: andamento, name: A }
  - { id: busca_item, name: B }
  - { id: com_fech, name: C }
  - { id: entregue, name: E }
  - { id: pontuada, name: P2 }
  - { id: nao_pont, name: N }
  - { id: nao_entregue, name: NE }
`
	c, err := Parse([]byte(min))
	if err != nil {
		t.Fatal(err)
	}
	if c.Source.BaseURL != "http://x" {
		t.Errorf("trailing slash not trimmed: %q", c.Source.BaseURL)
	}
	if len(c.Schedule.Burst) != 1 || c.Schedule.Burst[0] != 0 {
		t.Errorf("default burst = %v", c.Schedule.Burst)
	}
	if c.LideresGerais.Count != 4 {
		t.Errorf("default líderes gerais = %d", c.LideresGerais.Count)
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseSyntaxError(t *testing.T) {
	if _, err := Parse([]byte("gincana: [")); err == nil || !strings.Contains(err.Error(), "parse config") {
		t.Fatalf("got %v", err)
	}
}
