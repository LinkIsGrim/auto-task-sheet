package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/linkisgrim/auto-task-sheet/internal/db/dbtest"
)

var ctx = context.Background()

type result struct {
	code           int
	stdout, stderr string
}

func run(env map[string]string, args ...string) result {
	var out, errb bytes.Buffer
	code := Run(ctx, args, func(k string) string { return env[k] }, &out, &errb)
	return result{code, out.String(), errb.String()}
}

// fakeWorld is a fake Blackout site plus a fake Telegram API.
type fakeWorld struct {
	site, tg *httptest.Server
	mu       sync.Mutex
	sent     []map[string]any
}

const taskPage = `<html><body><div class="cabec"><div class="nroTarefa">Tarefa 041</div><div class="tituloTarefa">DANÇA</div></div>
<div class="conteudo"><p>Dancem.</p></div>
<div class="rodape"><table><tr><td>Entrega:</td><td>Lote 1</td></tr><tr><td>Pontuação:</td><td>300 pontos</td></tr></table></div></body></html>`

func newWorld(t *testing.T) *fakeWorld {
	w := &fakeWorld{}
	w.site = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ajax/loadtask.php":
			if r.FormValue("task") == "d81abdbc46a5f2c4484509cc1e92890d" || r.FormValue("task") == "todos" {
				fmt.Fprint(rw, `<table class="listaTarefas"><tr><td></td><td>041</td><td><a href="?q=tarefas&t=abc&g=x">DANÇA</a></td><td>10/04/2027</td><td>09:00</td></tr></table>`)
			}
		case "/view.php":
			fmt.Fprint(rw, taskPage)
		default:
			http.NotFound(rw, r)
		}
	}))
	w.tg = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		w.mu.Lock()
		w.sent = append(w.sent, body)
		n := len(w.sent)
		w.mu.Unlock()
		if body["chat_id"] == "-666" {
			fmt.Fprint(rw, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`)
			return
		}
		fmt.Fprintf(rw, `{"ok":true,"result":{"message_id":%d}}`, n)
	}))
	t.Cleanup(w.site.Close)
	t.Cleanup(w.tg.Close)
	return w
}

// writeConfig writes the example config pointed at the fake site, with chats.
func writeConfig(t *testing.T, siteURL string, chats bool) string {
	t.Helper()
	b, err := os.ReadFile("../../config/liberato-2027.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "  kind: blackout\n", "  kind: blackout\n  base_url: "+siteURL+"\n", 1)
	// One scrape per run: the real 40s/80s burst would make tests sleep.
	s = strings.Replace(s, "burst: [0s, 40s, 80s]", "burst: [0s]", 1)
	if chats {
		n := 0
		s = replaceEach(s, "telegram_chat: 0", func() string { n++; return fmt.Sprintf("telegram_chat: -10%d", n) })
		s = strings.NewReplacer("fechamento_chat: 0", "fechamento_chat: -1900", "lideres_gerais_chat: 0", "lideres_gerais_chat: -1800", "admin_chat: 0", "admin_chat: -1999").Replace(s)
	}
	p := filepath.Join(t.TempDir(), "gincana.yaml")
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func replaceEach(s, old string, next func() string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, old)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i] + next())
		s = s[i+len(old):]
	}
}

func TestUsageAndVersion(t *testing.T) {
	if r := run(nil); r.code != 2 || !strings.Contains(r.stderr, "Usage") {
		t.Errorf("no args: %+v", r)
	}
	if r := run(nil, "version"); r.code != 0 || r.stdout != "ats dev\n" {
		t.Errorf("version: %+v", r)
	}
	if r := run(nil, "help"); r.code != 0 || !strings.Contains(r.stdout, "ats poll") {
		t.Errorf("help: %+v", r)
	}
	if r := run(nil, "frobnicate"); r.code != 2 || !strings.Contains(r.stderr, "unknown command") {
		t.Errorf("unknown: %+v", r)
	}
	if r := run(nil, "poll", "-nope"); r.code != 1 && r.code != 2 {
		t.Errorf("bad flag: %+v", r)
	}
	if r := run(nil, "poll", "-h"); r.code != 2 {
		t.Errorf("-h: %+v", r)
	}
}

func TestReplay(t *testing.T) {
	r := run(nil, "replay", "../../testdata/blackout/task_page.html")
	if r.code != 0 || !strings.Contains(r.stdout, `"Status": "ok"`) || !strings.Contains(r.stdout, `"MaxPoints": 400`) {
		t.Errorf("task page: %+v", r)
	}
	escaped := `\` + "u003e" // how encoding/json escapes '>' by default
	if strings.Contains(r.stdout, escaped) || !strings.Contains(r.stdout, "> O documentário") {
		t.Error("JSON should keep '>' readable")
	}
	r = run(nil, "replay", "../../testdata/blackout/task_list.html")
	if r.code != 0 || !strings.Contains(r.stdout, `"OrganizerID": "29909c5d3ca1ba262a906b2b7d7c973a"`) {
		t.Errorf("task list: %+v", r)
	}
	if r := run(nil, "replay"); r.code != 1 {
		t.Errorf("no file: %+v", r)
	}
	if r := run(nil, "replay", "/nonexistent"); r.code != 1 {
		t.Errorf("missing file: %+v", r)
	}
	bad := filepath.Join(t.TempDir(), "bad.html")
	os.WriteFile(bad, []byte(`<p class="listaTarefas"><tr><td>x</td></tr></p>`), 0o644)
	if r := run(nil, "replay", bad); r.code != 1 {
		t.Errorf("broken list: %+v", r)
	}
	if r := run(nil, "replay", "-zzz"); r.code == 0 {
		t.Errorf("bad flag: %+v", r)
	}
}

func TestCheckConfigOnly(t *testing.T) {
	// The example config has no chats yet: check reports each one.
	r := run(map[string]string{EnvConfig: "../../config/liberato-2027.yaml"}, "check")
	if r.code != 1 || !strings.Contains(r.stdout, "chat not configured: setor Artística") || !strings.Contains(r.stdout, "chat not configured: admin") {
		t.Errorf("check: %+v", r)
	}
	if r := run(nil, "check"); r.code != 1 || !strings.Contains(r.stderr, "no config") {
		t.Errorf("no config: %+v", r)
	}
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	os.WriteFile(bad, []byte("gincana: {}"), 0o644)
	if r := run(nil, "check", "-config", bad); r.code != 1 {
		t.Errorf("invalid config: %+v", r)
	}
}

func TestCheckLiveAndSendTest(t *testing.T) {
	w := newWorld(t)
	cfg := writeConfig(t, w.site.URL, true)
	env := map[string]string{EnvConfig: cfg, EnvTelegram: "1:T", EnvTelegramAPI: w.tg.URL}
	r := run(env, "check", "-live", "-send-test")
	if r.code != 0 {
		t.Fatalf("check: %+v", r)
	}
	for _, want := range []string{"live: 1 task(s) listed", "parsed ok (lote 1, max 300)", "sent test message to Fechamento", "all checks passed"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q in:\n%s", want, r.stdout)
		}
	}
	if len(w.sent) != 8 { // 5 setores + Fechamento + Líderes Gerais + admin
		t.Errorf("sent %d test messages", len(w.sent))
	}

	// Without a token, send-test is a problem.
	delete(env, EnvTelegram)
	if r := run(env, "check", "-send-test"); r.code != 1 || !strings.Contains(r.stdout, EnvTelegram) {
		t.Errorf("no token: %+v", r)
	}
}

func TestCheckLiveProblems(t *testing.T) {
	w := newWorld(t)
	// A chat Telegram doesn't know, and a site with a categoria the config lacks.
	cfg := writeConfig(t, w.site.URL, true)
	b, _ := os.ReadFile(cfg)
	b = []byte(strings.Replace(string(b), "admin_chat: -1999", "admin_chat: -666", 1))
	b = []byte(strings.Replace(string(b), "    d81abdbc46a5f2c4484509cc1e92890d: { name: \"Artísticas\",      setor: artistica }\n", "", 1))
	os.WriteFile(cfg, b, 0o644)
	r := run(map[string]string{EnvConfig: cfg, EnvTelegram: "1:T", EnvTelegramAPI: w.tg.URL}, "check", "-live", "-send-test")
	if r.code != 1 || !strings.Contains(r.stdout, "unmapped categoria for task 041") || !strings.Contains(r.stdout, "chat not found") {
		t.Errorf("problems not reported:\n%s", r.stdout)
	}

	// Site down.
	cfgDown := writeConfig(t, "http://127.0.0.1:1", true)
	if r := run(map[string]string{EnvConfig: cfgDown}, "check", "-live"); r.code != 1 || !strings.Contains(r.stdout, "live site") {
		t.Errorf("site down: %+v", r)
	}
}

func TestMigratePollEndToEnd(t *testing.T) {
	w := newWorld(t)
	cfg := writeConfig(t, w.site.URL, true)
	env := map[string]string{
		EnvConfig: cfg, EnvDatabaseURL: dbtest.SchemaURL(t), EnvTelegram: "1:T", EnvTelegramAPI: w.tg.URL,
		EnvArchiveDir: t.TempDir(), EnvLogFormat: "text",
	}
	if r := run(env, "check", "-db"); r.code != 1 || !strings.Contains(r.stdout, "migrations not applied") {
		t.Errorf("check before migrate: %+v", r)
	}
	r := run(env, "migrate")
	if r.code != 0 || !strings.Contains(r.stdout, "applied 0001_core.sql") || !strings.Contains(r.stdout, "config liberato-2027 synced") {
		t.Fatalf("migrate: %+v", r)
	}
	if r := run(env, "migrate"); r.code != 0 || !strings.Contains(r.stdout, "up to date") {
		t.Errorf("second migrate: %+v", r)
	}
	if r := run(env, "check", "-db"); r.code != 0 || !strings.Contains(r.stdout, "1 migration(s) applied") {
		t.Errorf("check -db: %+v", r)
	}

	r = run(env, "poll")
	if r.code != 0 {
		t.Fatalf("poll: %+v", r)
	}
	// Artística's chat (-101) and Fechamento (-1900) got the new task.
	targets := map[string]bool{}
	for _, m := range w.sent {
		targets[fmt.Sprint(m["chat_id"])] = true
		if !strings.Contains(fmt.Sprint(m["text"]), "Tarefa 041 — DANÇA") {
			t.Errorf("message: %v", m["text"])
		}
	}
	if !targets["-101"] || !targets["-1900"] || len(targets) != 2 {
		t.Errorf("targets = %v", targets)
	}

	// A dry run on a new task only logs.
	before := len(w.sent)
	if r := run(env, "poll", "-dry-run"); r.code != 0 {
		t.Fatalf("dry run: %+v", r)
	}
	if len(w.sent) != before {
		t.Error("dry run must not send")
	}
}

func TestPollErrors(t *testing.T) {
	w := newWorld(t)
	cfg := writeConfig(t, w.site.URL, true)
	if r := run(map[string]string{EnvConfig: cfg}, "poll"); r.code != 1 || !strings.Contains(r.stderr, EnvTelegram) {
		t.Errorf("no token: %+v", r)
	}
	if r := run(map[string]string{EnvConfig: cfg}, "poll", "-dry-run"); r.code != 1 || !strings.Contains(r.stderr, EnvDatabaseURL) {
		t.Errorf("no database: %+v", r)
	}
	if r := run(map[string]string{EnvConfig: cfg}, "migrate"); r.code != 1 {
		t.Errorf("migrate without database: %+v", r)
	}
	if r := run(nil, "migrate"); r.code != 1 {
		t.Errorf("migrate without config: %+v", r)
	}
	if r := run(nil, "poll"); r.code != 1 {
		t.Errorf("poll without config: %+v", r)
	}

	// Site down: the run fails and poll exits non-zero, so Cloud Run marks it failed.
	down := writeConfig(t, "http://127.0.0.1:1", true)
	env := map[string]string{EnvConfig: down, EnvDatabaseURL: dbtest.SchemaURL(t), EnvArchiveDir: t.TempDir()}
	if r := run(env, "migrate"); r.code != 0 {
		t.Fatalf("migrate: %+v", r)
	}
	if r := run(env, "poll", "-dry-run"); r.code != 1 || !strings.Contains(r.stderr, "run failed") {
		t.Errorf("site down: %+v", r)
	}
	if r := run(map[string]string{EnvConfig: down, EnvDatabaseURL: "postgres://x@127.0.0.1:1/x?connect_timeout=1"}, "check", "-db"); r.code != 1 {
		t.Errorf("unreachable db: %+v", r)
	}
}

func TestLoggerFormats(t *testing.T) {
	var b bytes.Buffer
	logger(func(string) string { return "" }, &b).Info("x")
	if !strings.HasPrefix(b.String(), "{") {
		t.Errorf("default should be JSON: %q", b.String())
	}
	b.Reset()
	logger(func(string) string { return "text" }, &b).Info("x")
	if strings.HasPrefix(b.String(), "{") {
		t.Errorf("text format: %q", b.String())
	}
	_ = io.Discard
}
