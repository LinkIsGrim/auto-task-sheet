// Package config loads and validates the per-gincana YAML configuration.
//
// Validation is strict on purpose: a config error must fail at deploy time
// (`ats check`), never in the middle of a gincana.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"gopkg.in/yaml.v3"
)

// Status IDs the domain logic relies on. A config may rename them for
// display, but these IDs must exist.
const (
	StatusPendente    = "pendente"
	StatusAndamento   = "andamento"
	StatusBuscaItem   = "busca_item"
	StatusComFech     = "com_fech"
	StatusEntregue    = "entregue"
	StatusPontuada    = "pontuada"
	StatusNaoPontuada = "nao_pont"
	StatusNaoEntregue = "nao_entregue"
)

// RequiredStatuses are the status IDs every config must define.
var RequiredStatuses = []string{
	StatusPendente, StatusAndamento, StatusBuscaItem, StatusComFech,
	StatusEntregue, StatusPontuada, StatusNaoPontuada, StatusNaoEntregue,
}

// Role IDs.
const (
	RoleLiderSetor      = "lider_setor"
	RoleFechamentoSetor = "fechamento_setor"
	RoleMesa            = "mesa"
	RoleLiderGeral      = "lider_geral"
	RoleLiderRua        = "lider_rua"
	RoleFechamento      = "fechamento"
)

// Roles lists every known role ID.
var Roles = []string{
	RoleLiderSetor, RoleFechamentoSetor, RoleMesa,
	RoleLiderGeral, RoleLiderRua, RoleFechamento,
}

// Config is one gincana's configuration.
type Config struct {
	Gincana       Gincana                  `yaml:"gincana"`
	Setores       map[string]Setor         `yaml:"setores"`
	Source        Source                   `yaml:"source"`
	Schedule      Schedule                 `yaml:"schedule"`
	Telegram      Telegram                 `yaml:"telegram"`
	LideresGerais LideresGerais            `yaml:"lideres_gerais"`
	Deadlines     Deadlines                `yaml:"deadlines"`
	FichaTemplate string                   `yaml:"ficha_template"`
	Statuses      []StatusDef              `yaml:"statuses"`
	Permissions   map[string]PermissionDef `yaml:"permissions"`

	// Location is Gincana.Timezone, loaded during validation.
	Location *time.Location `yaml:"-"`
}

// Gincana identifies the event and its time window.
type Gincana struct {
	ID       string `yaml:"id"`
	Name     string `yaml:"name"`
	Timezone string `yaml:"timezone"`
	Window   struct {
		Start string `yaml:"start"`
		End   string `yaml:"end"`
	} `yaml:"window"`

	// Start and End are Window parsed in Location.
	Start time.Time `yaml:"-"`
	End   time.Time `yaml:"-"`
}

// Setor is a part of the equipe that receives tasks.
type Setor struct {
	Name         string   `yaml:"name"`
	Color        string   `yaml:"color"`
	TelegramChat int64    `yaml:"telegram_chat"`
	Subsetores   []string `yaml:"subsetores"`
	// SubsetorNames are display names for subsetores (id → name); optional.
	SubsetorNames map[string]string `yaml:"subsetor_names"`
}

// Source configures the organizadora's website.
type Source struct {
	Kind          string               `yaml:"kind"`
	BaseURL       string               `yaml:"base_url"`
	GincanaHash   string               `yaml:"gincana_hash"`
	Categorias    map[string]Categoria `yaml:"categorias"`
	FallbackSetor string               `yaml:"fallback_setor"`
}

// Categoria is one organizer category and the setor that initially handles it.
type Categoria struct {
	Name     string `yaml:"name"`
	Setor    string `yaml:"setor"`
	Subsetor string `yaml:"subsetor"`
}

// Schedule holds the scraping cadence. The cron expressions are applied by
// Cloud Scheduler; Burst is applied inside each main run.
type Schedule struct {
	Main      string     `yaml:"main"`
	Burst     []Duration `yaml:"burst"`
	SafetyNet string     `yaml:"safety_net"`
}

// Telegram holds the non-setor chats.
type Telegram struct {
	FechamentoChat    int64 `yaml:"fechamento_chat"`
	LideresGeraisChat int64 `yaml:"lideres_gerais_chat"`
	AdminChat         int64 `yaml:"admin_chat"`
}

// LideresGerais configures the delivery resource.
type LideresGerais struct {
	Count                int `yaml:"count"`
	LiderDeRuaCanReplace struct {
		Lote  string `yaml:"lote"`
		Setor string `yaml:"setor"`
	} `yaml:"lider_de_rua_can_replace"`
}

// Deadlines configures reminders.
type Deadlines struct {
	InternalMargin Duration `yaml:"internal_margin"`
}

// StatusDef is one task status.
type StatusDef struct {
	ID             string `yaml:"id"`
	Name           string `yaml:"name"`
	Confirm        bool   `yaml:"confirm"`
	Score          bool   `yaml:"score"`
	LoteOnly       bool   `yaml:"lote_only"`
	FechamentoOnly bool   `yaml:"fechamento_only"`
}

// PermissionDef is what one role may do. See docs/design.md §4.
type PermissionDef struct {
	SameAs         string   `yaml:"same_as"`
	Setor          string   `yaml:"setor"`
	SetStatus      []string `yaml:"set_status"`
	ReportFora     []string `yaml:"report_fora"`
	ReportLote     []string `yaml:"report_lote"`
	Conteudo       bool     `yaml:"conteudo"`
	RequestEntrega bool     `yaml:"request_entrega"`
	AssignSubsetor bool     `yaml:"assign_subsetor"`
	Entregas       bool     `yaml:"entregas"`
	All            bool     `yaml:"all"`
	Avisos         bool     `yaml:"avisos"`
}

// Duration is a time.Duration that unmarshals from strings like "20m".
type Duration time.Duration

// UnmarshalYAML implements yaml.Unmarshaler.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	var s string
	if err := n.Decode(&s); err != nil {
		return err
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("line %d: invalid duration %q: %w", n.Line, s, err)
	}
	*d = Duration(v)
	return nil
}

// D returns the value as a time.Duration.
func (d Duration) D() time.Duration { return time.Duration(d) }

// Load reads, parses and validates a config file.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse parses and validates config bytes. Unknown fields are errors, so a
// typo can't silently disable something.
func Parse(b []byte) (*Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	c.applyDefaults()
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Config) applyDefaults() {
	if c.Source.BaseURL == "" && c.Source.Kind == "blackout" {
		c.Source.BaseURL = "https://equipeblackout.com"
	}
	c.Source.BaseURL = strings.TrimRight(c.Source.BaseURL, "/")
	if len(c.Schedule.Burst) == 0 {
		c.Schedule.Burst = []Duration{0}
	}
	if c.LideresGerais.Count == 0 {
		c.LideresGerais.Count = 4
	}
}

var (
	idRe    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	colorRe = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)
)

const windowLayout = "2006-01-02T15:04"

// Validate checks the config for internal consistency and returns every
// problem found, not just the first.
func (c *Config) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	// gincana
	if !idRe.MatchString(strings.ReplaceAll(c.Gincana.ID, "-", "_")) {
		add("gincana.id %q must be lowercase letters, digits, - or _", c.Gincana.ID)
	}
	if c.Gincana.Name == "" {
		add("gincana.name is required")
	}
	loc, err := time.LoadLocation(c.Gincana.Timezone)
	if err != nil || c.Gincana.Timezone == "" {
		add("gincana.timezone %q is not a valid IANA zone", c.Gincana.Timezone)
		loc = time.UTC
	}
	c.Location = loc
	start, err1 := time.ParseInLocation(windowLayout, c.Gincana.Window.Start, loc)
	end, err2 := time.ParseInLocation(windowLayout, c.Gincana.Window.End, loc)
	switch {
	case err1 != nil:
		add("gincana.window.start %q: want YYYY-MM-DDTHH:MM", c.Gincana.Window.Start)
	case err2 != nil:
		add("gincana.window.end %q: want YYYY-MM-DDTHH:MM", c.Gincana.Window.End)
	case !end.After(start):
		add("gincana.window.end must be after start")
	default:
		c.Gincana.Start, c.Gincana.End = start, end
	}

	// setores
	if len(c.Setores) == 0 {
		add("at least one setor is required")
	}
	for _, id := range sortedKeys(c.Setores) {
		s := c.Setores[id]
		if !idRe.MatchString(id) {
			add("setor id %q must be lowercase letters, digits or _", id)
		}
		if s.Name == "" {
			add("setores.%s.name is required", id)
		}
		if s.Color != "" && !colorRe.MatchString(s.Color) {
			add("setores.%s.color %q must be 6 hex digits", id, s.Color)
		}
		seen := map[string]bool{}
		for _, sub := range s.Subsetores {
			if !idRe.MatchString(sub) {
				add("setores.%s.subsetores: %q must be lowercase letters, digits or _", id, sub)
			}
			if seen[sub] {
				add("setores.%s.subsetores: %q listed twice", id, sub)
			}
			seen[sub] = true
		}
		for sub := range s.SubsetorNames {
			if !seen[sub] {
				add("setores.%s.subsetor_names: %q is not one of its subsetores", id, sub)
			}
		}
	}

	// source
	switch c.Source.Kind {
	case "blackout":
		if c.Source.GincanaHash == "" {
			add("source.gincana_hash is required for blackout")
		}
	case "":
		add("source.kind is required")
	default:
		add("source.kind %q is not supported (supported: blackout)", c.Source.Kind)
	}
	if !strings.HasPrefix(c.Source.BaseURL, "http://") && !strings.HasPrefix(c.Source.BaseURL, "https://") {
		add("source.base_url %q must be an http(s) URL", c.Source.BaseURL)
	}
	if len(c.Source.Categorias) == 0 {
		add("source.categorias must map at least one categoria")
	}
	for _, id := range sortedKeys(c.Source.Categorias) {
		cat := c.Source.Categorias[id]
		if cat.Name == "" {
			add("source.categorias.%s.name is required", id)
		}
		s, ok := c.Setores[cat.Setor]
		if !ok {
			add("source.categorias.%s (%s): setor %q is not defined", id, cat.Name, cat.Setor)
			continue
		}
		if cat.Subsetor != "" && !slices.Contains(s.Subsetores, cat.Subsetor) {
			add("source.categorias.%s (%s): subsetor %q is not a subsetor of %s", id, cat.Name, cat.Subsetor, cat.Setor)
		}
	}
	if _, ok := c.Setores[c.Source.FallbackSetor]; !ok {
		add("source.fallback_setor %q is not defined", c.Source.FallbackSetor)
	}

	// schedule
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	for name, expr := range map[string]string{"main": c.Schedule.Main, "safety_net": c.Schedule.SafetyNet} {
		if expr == "" && name == "safety_net" {
			continue
		}
		if _, err := parser.Parse(expr); err != nil {
			add("schedule.%s %q: %v", name, expr, err)
		}
	}
	prev := time.Duration(-1)
	for i, b := range c.Schedule.Burst {
		if b.D() < 0 || b.D() <= prev {
			add("schedule.burst[%d] must be non-negative and increasing", i)
		}
		if b.D() > 4*time.Minute {
			add("schedule.burst[%d] = %s overlaps the next 5-minute run", i, b.D())
		}
		prev = b.D()
	}

	// deadlines
	if c.Deadlines.InternalMargin.D() < 0 {
		add("deadlines.internal_margin must not be negative")
	}

	// statuses
	statusIDs := map[string]bool{}
	for i, s := range c.Statuses {
		if !idRe.MatchString(s.ID) {
			add("statuses[%d].id %q must be lowercase letters, digits or _", i, s.ID)
		}
		if statusIDs[s.ID] {
			add("statuses: %q defined twice", s.ID)
		}
		statusIDs[s.ID] = true
		if s.Name == "" {
			add("statuses[%d] (%s): name is required", i, s.ID)
		}
	}
	for _, id := range RequiredStatuses {
		if !statusIDs[id] {
			add("statuses: required status %q is missing", id)
		}
	}

	// permissions
	for _, role := range sortedKeys(c.Permissions) {
		p := c.Permissions[role]
		if !slices.Contains(Roles, role) {
			add("permissions: unknown role %q", role)
			continue
		}
		if p.SameAs != "" {
			if _, ok := c.Permissions[p.SameAs]; !ok {
				add("permissions.%s.same_as: role %q has no permissions", role, p.SameAs)
			} else if c.Permissions[p.SameAs].SameAs != "" {
				add("permissions.%s.same_as: %q must not itself use same_as", role, p.SameAs)
			}
		}
		if p.Setor != "" {
			if _, ok := c.Setores[p.Setor]; !ok {
				add("permissions.%s.setor: %q is not defined", role, p.Setor)
			}
		}
		for field, list := range map[string][]string{"set_status": p.SetStatus, "report_fora": p.ReportFora, "report_lote": p.ReportLote} {
			for _, st := range list {
				if !statusIDs[st] {
					add("permissions.%s.%s: unknown status %q", role, field, st)
				}
			}
		}
	}

	return errors.Join(errs...)
}

// Status returns the status definition with the given ID.
func (c *Config) Status(id string) (StatusDef, bool) {
	for _, s := range c.Statuses {
		if s.ID == id {
			return s, true
		}
	}
	return StatusDef{}, false
}

// Permission returns the effective permissions of a role, resolving same_as.
// The resolved definition keeps the role's own Setor scope if it has one.
func (c *Config) Permission(role string) PermissionDef {
	p, ok := c.Permissions[role]
	if !ok {
		return PermissionDef{}
	}
	if p.SameAs == "" {
		return p
	}
	base := c.Permissions[p.SameAs]
	base.SameAs = ""
	if p.Setor != "" {
		base.Setor = p.Setor
	}
	return base
}

// SubsetorName returns a subsetor's display name ("" for no subsetor).
func (c *Config) SubsetorName(setor, id string) string {
	if n, ok := c.Setores[setor].SubsetorNames[id]; ok && n != "" {
		return n
	}
	return id
}

// SetorFor returns the setor that handles a categoria ID, and whether the
// categoria is mapped. Unmapped categorias go to the fallback setor.
func (c *Config) SetorFor(categoriaID string) (setor, subsetor string, mapped bool) {
	if cat, ok := c.Source.Categorias[categoriaID]; ok {
		return cat.Setor, cat.Subsetor, true
	}
	return c.Source.FallbackSetor, "", false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
