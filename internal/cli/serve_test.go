package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/db/dbtest"
)

// syncBuffer is a goroutine-safe writer for a server's log output.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func freePort(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
}

func TestInviteAndPeople(t *testing.T) {
	w := newWorld(t)
	cfg := writeConfig(t, w.site.URL, false)
	env := map[string]string{EnvConfig: cfg, EnvDatabaseURL: dbtest.SchemaURL(t), EnvPublicURL: "https://painel.example/", EnvBotUsername: "@ats_bot"}
	if r := run(env, "migrate"); r.code != 0 {
		t.Fatal(r)
	}
	r := run(env, "invite", "-name", "Ana", "-role", "fechamento", "-role", "lider_setor:artistica")
	if r.code != 0 {
		t.Fatalf("invite: %+v", r)
	}
	for _, want := range []string{"person 1: Ana", "web:      https://painel.example/convite/", "telegram: https://t.me/ats_bot?start="} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q in %s", want, r.stdout)
		}
	}
	r = run(env, "people")
	if r.code != 0 || !strings.Contains(r.stdout, "1\tAna\tfechamento,lider_setor:artistica\tno telegram") {
		t.Errorf("people: %+v", r)
	}

	bad := []struct {
		args []string
		want string
	}{
		{[]string{"invite", "-role", "fechamento"}, "-name is required"},
		{[]string{"invite", "-name", "X"}, "at least one -role"},
		{[]string{"invite", "-name", "X", "-role", "lider_setor"}, "setor desconhecido"},
		{[]string{"invite", "-name", "X", "-role", "rainha"}, "papel desconhecido"},
	}
	for _, b := range bad {
		if r := run(env, b.args...); r.code != 1 || !strings.Contains(r.stderr, b.want) {
			t.Errorf("%v: %+v", b.args, r)
		}
	}
	if r := run(map[string]string{EnvConfig: cfg}, "invite", "-name", "X", "-role", "fechamento"); r.code != 1 {
		t.Errorf("invite without database: %+v", r)
	}
	if r := run(map[string]string{EnvConfig: cfg}, "people"); r.code != 1 {
		t.Errorf("people without database: %+v", r)
	}
	if r := run(nil, "people"); r.code != 1 {
		t.Errorf("people without config: %+v", r)
	}
	if r := run(nil, "invite"); r.code != 1 {
		t.Errorf("invite without config: %+v", r)
	}
}

func TestServeEndToEnd(t *testing.T) {
	w := newWorld(t)
	cfg := writeConfig(t, w.site.URL, true)
	port := freePort(t)
	base := "http://127.0.0.1:" + port
	env := map[string]string{
		EnvConfig: cfg, EnvDatabaseURL: dbtest.SchemaURL(t), EnvTelegram: "1:T", EnvTelegramAPI: w.tg.URL,
		EnvWebhookSecret: "hook", EnvTickSecret: "tick", EnvPublicURL: base, EnvPort: port, EnvLogFormat: "text",
	}
	if r := run(env, "migrate"); r.code != 0 {
		t.Fatal(r)
	}
	inv := run(env, "invite", "-name", "Fê", "-role", "fechamento")
	link := regexp.MustCompile(`web:\s+(\S+)`).FindStringSubmatch(inv.stdout)
	if link == nil {
		t.Fatalf("no invite link: %s", inv.stdout)
	}

	sctx, cancel := context.WithCancel(ctx)
	out := &syncBuffer{}
	done := make(chan int, 1)
	go func() {
		done <- Run(sctx, []string{"serve", "-set-webhook"}, func(k string) string { return env[k] }, out, io.Discard)
	}()

	var up bool
	for range 100 {
		if r, err := http.Get(base + "/healthz"); err == nil && r.StatusCode == 200 {
			up = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !up {
		cancel()
		t.Fatalf("server didn't start:\n%s", out.String())
	}

	// Log in with the invite and open the board.
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar}
	req, _ := http.NewRequest("POST", link[1], nil)
	req.Header.Set("Origin", base)
	r, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != 200 || !strings.Contains(string(b), "Quadro") {
		t.Errorf("login + board: %d", r.StatusCode)
	}

	// The webhook and tick are mounted with their secrets.
	req, _ = http.NewRequest("POST", base+"/telegram/webhook", strings.NewReader(`{"update_id":1}`))
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", "hook")
	if r, err := http.DefaultClient.Do(req); err != nil || r.StatusCode != 200 {
		t.Errorf("webhook: %v %v", r, err)
	}
	req, _ = http.NewRequest("POST", base+"/tick", nil)
	req.Header.Set("X-Tick-Secret", "tick")
	if r, err := http.DefaultClient.Do(req); err != nil || r.StatusCode != 200 {
		t.Errorf("tick: %v %v", r, err)
	}

	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("serve exit %d:\n%s", code, out.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("serve didn't stop")
	}
	// The webhook was registered with Telegram.
	w.mu.Lock()
	registered := false
	for _, m := range w.sent {
		if m["url"] == base+"/telegram/webhook" && m["secret_token"] == "hook" {
			registered = true
		}
	}
	w.mu.Unlock()
	if !registered {
		t.Error("webhook not registered")
	}
	if !strings.Contains(out.String(), "listening") || !strings.Contains(out.String(), "stopped") {
		t.Errorf("log: %s", out.String())
	}
}

func TestServeErrors(t *testing.T) {
	w := newWorld(t)
	cfg := writeConfig(t, w.site.URL, true)
	dbURL := dbtest.SchemaURL(t)
	if r := run(map[string]string{EnvConfig: cfg, EnvDatabaseURL: dbURL}, "migrate"); r.code != 0 {
		t.Fatal(r)
	}
	cases := []struct {
		env  map[string]string
		args []string
		want string
	}{
		{map[string]string{}, nil, "no config"},
		{map[string]string{EnvConfig: cfg}, nil, EnvDatabaseURL},
		{map[string]string{EnvConfig: cfg, EnvDatabaseURL: dbURL, EnvTelegram: "1:T"}, nil, EnvWebhookSecret},
		{map[string]string{EnvConfig: cfg, EnvDatabaseURL: dbURL, EnvTelegram: "1:T", EnvWebhookSecret: "s"}, []string{"-set-webhook"}, EnvPublicURL},
		{map[string]string{EnvConfig: cfg, EnvDatabaseURL: dbURL, EnvTelegram: "1:T", EnvWebhookSecret: "s", EnvPublicURL: "https://x", EnvTelegramAPI: "http://127.0.0.1:1"},
			[]string{"-set-webhook"}, "set webhook"},
		{map[string]string{EnvConfig: cfg, EnvDatabaseURL: dbURL}, []string{"-addr", "256.0.0.1:99999"}, "listen"},
	}
	for _, c := range cases {
		r := run(c.env, append([]string{"serve"}, c.args...)...)
		if r.code != 1 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v %v: %+v", c.env, c.args, r)
		}
	}
}

func TestServeWithoutTelegram(t *testing.T) {
	w := newWorld(t)
	cfg := writeConfig(t, w.site.URL, false)
	port := freePort(t)
	env := map[string]string{EnvConfig: cfg, EnvDatabaseURL: dbtest.SchemaURL(t), EnvPort: port}
	run(env, "migrate")
	sctx, cancel := context.WithCancel(ctx)
	out := &syncBuffer{}
	done := make(chan int, 1)
	go func() { done <- Run(sctx, []string{"serve"}, func(k string) string { return env[k] }, out, io.Discard) }()
	for range 100 {
		if r, err := http.Get("http://127.0.0.1:" + port + "/healthz"); err == nil && r.StatusCode == 200 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	// No token: no webhook route, notifications only logged.
	r, err := http.Post("http://127.0.0.1:"+port+"/telegram/webhook", "application/json", nil)
	if err != nil || r.StatusCode == 200 {
		t.Errorf("webhook should not be mounted: %v %v", r, err)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Errorf("exit %d", code)
	}
	if !strings.Contains(out.String(), "only logged") {
		t.Errorf("log: %s", out.String())
	}
}
