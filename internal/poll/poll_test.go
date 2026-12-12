package poll

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/archive"
	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/db/dbtest"
	"github.com/linkisgrim/auto-task-sheet/internal/heartbeat"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
	"github.com/linkisgrim/auto-task-sheet/internal/source"
)

var ctx = context.Background()

const (
	catArt   = "d81abdbc46a5f2c4484509cc1e92890d"
	catCacas = "0094e9a3bd9ce1038f9c009b6e31b24b"
	chatArt  = "-1001"
	chatRua  = "-1005"
	chatDiv  = "-1003"
	chatFech = "-1900"
	chatAdm  = "-1999"
)

// --- fakes ---

type fakeSource struct {
	mu        sync.Mutex
	listings  []source.Listing
	listErr   error
	pages     map[string]source.Parsed // organizer id → parse result
	statuses  map[string]source.ParseStatus
	fetchErrs map[string]int // organizer id → remaining failures
	listCalls int
}

func (f *fakeSource) List(context.Context) ([]source.Listing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	return append([]source.Listing(nil), f.listings...), f.listErr
}

func (f *fakeSource) Fetch(_ context.Context, l source.Listing) (source.Raw, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fetchErrs[l.OrganizerID] > 0 {
		f.fetchErrs[l.OrganizerID]--
		return source.Raw{}, errors.New("connection reset")
	}
	return source.Raw{Listing: l, Body: []byte("<html>" + l.Title + "</html>"),
		Images: []source.Image{{URL: "https://b/i.jpg", ContentType: "image/jpeg", Data: []byte("img")}}}, nil
}

func (f *fakeSource) Parse(raw source.Raw) (source.Parsed, source.ParseStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.pages[raw.Listing.OrganizerID]
	if !ok {
		pts := 300
		p = source.Parsed{Number: raw.Listing.Number, Title: raw.Listing.Title, DeliveryText: "Fora de lote", ScoringText: "300 pontos", MaxPoints: &pts, Body: "Façam."}
	}
	st, ok := f.statuses[raw.Listing.OrganizerID]
	if !ok {
		st = source.ParseOK
	}
	return p, st
}

func (f *fakeSource) set(ls ...source.Listing) {
	f.mu.Lock()
	f.listings = ls
	f.mu.Unlock()
}

type sentMsg struct{ target, text, replyTo string }

type fakeTelegram struct {
	mu   sync.Mutex
	sent []sentMsg
}

func (f *fakeTelegram) Send(_ context.Context, target string, msg notify.Message, replyTo string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sentMsg{target, msg.Text, replyTo})
	return fmt.Sprint(len(f.sent)), nil
}

func (f *fakeTelegram) to(target string) []sentMsg {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []sentMsg
	for _, m := range f.sent {
		if m.target == target {
			out = append(out, m)
		}
	}
	return out
}

func (f *fakeTelegram) reset() {
	f.mu.Lock()
	f.sent = nil
	f.mu.Unlock()
}

type clock struct {
	mu     sync.Mutex
	t      time.Time
	sleeps []time.Duration
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sleeps = append(c.sleeps, d)
	c.t = c.t.Add(d)
	return nil
}

type env struct {
	p      *Poller
	src    *fakeSource
	tg     *fakeTelegram
	clk    *clock
	store  *db.Store
	cfg    *config.Config
	root   string
	pings  *[]string
	pingMu *sync.Mutex
}

func newEnv(t *testing.T) *env {
	t.Helper()
	c, err := config.Load("../../config/liberato-2027.yaml")
	if err != nil {
		t.Fatal(err)
	}
	chats := map[string]int64{"artistica": -1001, "charada": -1002, "diversas": -1003, "esportiva": -1004, "rua": -1005}
	for id, chat := range chats {
		s := c.Setores[id]
		s.TelegramChat = chat
		c.Setores[id] = s
	}
	c.Telegram.FechamentoChat, c.Telegram.AdminChat = -1900, -1999
	c.Schedule.Burst = []config.Duration{0}

	var pings []string
	var mu sync.Mutex
	hb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		pings = append(pings, r.Method+" "+r.URL.Path)
		mu.Unlock()
	}))
	t.Cleanup(hb.Close)

	store := dbtest.New(t)
	src := &fakeSource{pages: map[string]source.Parsed{}, statuses: map[string]source.ParseStatus{}, fetchErrs: map[string]int{}}
	tg := &fakeTelegram{}
	clk := &clock{t: time.Date(2027, 4, 10, 12, 1, 0, 0, time.UTC)}
	root := t.TempDir()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	p := &Poller{
		Cfg: c, Store: store, Source: src, Archive: archive.Dir{Root: root},
		Dispatcher: &notify.Dispatcher{Store: store, Senders: map[string]notify.Sender{notify.ChannelTelegram: tg}, Log: log, Now: clk.now,
			AdminChannel: notify.ChannelTelegram, AdminTarget: chatAdm},
		Heartbeat: heartbeat.New(hb.URL + "/hb"), Log: log, Now: clk.now, Sleep: clk.sleep, Channel: notify.ChannelTelegram,
	}
	return &env{p: p, src: src, tg: tg, clk: clk, store: store, cfg: c, root: root, pings: &pings, pingMu: &mu}
}

func (e *env) run(t *testing.T) Summary {
	t.Helper()
	sum, err := e.p.Run(ctx)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return sum
}

func (e *env) lastPing() string {
	e.pingMu.Lock()
	defer e.pingMu.Unlock()
	if len(*e.pings) == 0 {
		return ""
	}
	return (*e.pings)[len(*e.pings)-1]
}

func lst(id string, n int, title, cat string, posted time.Time) source.Listing {
	return source.Listing{OrganizerID: id, Number: n, NumberLabel: fmt.Sprintf("%03d", n), Title: title, CategoriaID: cat,
		Link: "https://b/view.php?q=" + id, PostedAt: posted}
}

// --- tests ---

func TestNewTaskEndToEnd(t *testing.T) {
	e := newEnv(t)
	e.src.set(lst("a1", 20, "NOSSA HISTÓRIA", catArt, e.clk.now().Add(-time.Minute)))

	sum := e.run(t)
	if sum.NewTasks != 1 || sum.Fetched != 1 || sum.Failed || len(sum.Errors) != 0 {
		t.Fatalf("summary: %+v", sum)
	}
	// Setor and Fechamento both get the full message; no admin alert.
	for _, chat := range []string{chatArt, chatFech} {
		msgs := e.tg.to(chat)
		if len(msgs) != 1 || !strings.Contains(msgs[0].text, "🆕 <b>Tarefa 020 — NOSSA HISTÓRIA</b>") || !strings.Contains(msgs[0].text, "Façam.") {
			t.Errorf("chat %s got %+v", chat, msgs)
		}
		if msgs[0].replyTo != "" {
			t.Errorf("a new task is not a reply")
		}
	}
	if n := len(e.tg.to(chatAdm)); n != 0 {
		t.Errorf("unexpected admin alerts: %d", n)
	}

	// Archived: page, image, parsed.json.
	dir := filepath.Join(e.root, "archive/liberato-2027/020/r1-a1")
	for _, f := range []string{"page.html", "images/01.jpg", "parsed.json"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("missing archive file %s: %v", f, err)
		}
	}

	if e.lastPing() != "GET /hb" {
		t.Errorf("heartbeat = %q", e.lastPing())
	}
	run, err := e.store.LastScrapeRun(ctx, e.cfg.Gincana.ID)
	if err != nil || run.NewTasks != 1 || !run.OK {
		t.Errorf("scrape run: %+v %v", run, err)
	}

	// Running again changes nothing and sends nothing.
	e.tg.reset()
	sum = e.run(t)
	if sum.NewTasks != 0 || sum.Fetched != 0 || len(e.tg.sent) != 0 {
		t.Errorf("second run: %+v, sent %d", sum, len(e.tg.sent))
	}
}

func TestRevisionRepliesToOriginal(t *testing.T) {
	e := newEnv(t)
	e.src.set(lst("a1", 20, "HISTÓRIA", catArt, time.Time{}))
	e.run(t)
	original := e.tg.to(chatArt)[0]

	e.tg.reset()
	e.src.set(lst("a1", 20, "HISTÓRIA", catArt, time.Time{}), lst("a2", 20, "HISTÓRIA (corrigida)", catArt, time.Time{}))
	sum := e.run(t)
	if sum.Revisions != 1 || sum.NewTasks != 0 {
		t.Fatalf("summary: %+v", sum)
	}
	msgs := e.tg.to(chatArt)
	if len(msgs) != 1 || !strings.Contains(msgs[0].text, "revisão 2") {
		t.Fatalf("revision message: %+v", msgs)
	}
	if msgs[0].replyTo == "" || msgs[0].replyTo == original.replyTo {
		t.Errorf("revision should reply to the original message, replyTo=%q", msgs[0].replyTo)
	}
}

func TestFetchFailureDegradesThenFollowsUp(t *testing.T) {
	e := newEnv(t)
	e.src.fetchErrs["a1"] = 1
	e.src.set(lst("a1", 41, "VÍDEO", catArt, time.Time{}))

	sum := e.run(t)
	if sum.FetchFailed != 1 || sum.Failed {
		t.Fatalf("a fetch failure is degraded, not a failed run: %+v", sum)
	}
	first := e.tg.to(chatArt)
	if len(first) != 1 || !strings.Contains(first[0].text, "Não consegui ler") || !strings.Contains(first[0].text, "https://b/view.php?q=a1") {
		t.Fatalf("people must hear about the task right away, with the link: %+v", first)
	}

	e.tg.reset()
	sum = e.run(t) // retry succeeds
	if sum.Fetched != 1 {
		t.Fatalf("retry: %+v", sum)
	}
	follow := e.tg.to(chatArt)
	if len(follow) != 1 || !strings.Contains(follow[0].text, "📄") || follow[0].replyTo == "" {
		t.Errorf("details should follow up as a reply: %+v", follow)
	}
}

func TestFetchExhaustedAlertsAdmin(t *testing.T) {
	e := newEnv(t)
	e.p.MaxFetchAttempts = 2
	e.src.fetchErrs["a1"] = 99
	e.src.set(lst("a1", 41, "VÍDEO", catArt, time.Time{}))
	e.run(t)
	e.run(t)
	e.run(t) // out of attempts: not fetched again
	alerts := e.tg.to(chatAdm)
	if len(alerts) != 1 || !strings.Contains(alerts[0].text, "Não consegui baixar") {
		t.Errorf("admin alerts: %+v", alerts)
	}
	if n := len(e.tg.to(chatArt)); n != 1 {
		t.Errorf("setor should get exactly one (unreadable) message, got %d", n)
	}
}

func TestUnmappedCategoriaGoesToFallbackAndAlerts(t *testing.T) {
	e := newEnv(t)
	e.src.set(lst("x1", 77, "MISTÉRIO", "", time.Time{}))
	e.run(t)
	if n := len(e.tg.to(chatDiv)); n != 1 {
		t.Errorf("fallback setor (diversas) should get the task, got %d", n)
	}
	alerts := e.tg.to(chatAdm)
	if len(alerts) != 1 || !strings.Contains(alerts[0].text, "Categoria não mapeada") {
		t.Errorf("admin alerts: %+v", alerts)
	}
}

func TestLiveRemapIsUsed(t *testing.T) {
	e := newEnv(t)
	// Fechamento moved Caças from Rua to Diversas during the gincana.
	e.store.SyncConfig(ctx, e.cfg)
	if err := e.store.SetCategoriaSetor(ctx, e.cfg.Gincana.ID, catCacas, "diversas", "objetos"); err != nil {
		t.Fatal(err)
	}
	e.src.set(lst("c1", 60, "BOTÃO DOURADO", catCacas, time.Time{}))
	e.run(t)
	if n := len(e.tg.to(chatDiv)); n != 1 {
		t.Errorf("task should follow the live mapping to diversas, got %d messages", n)
	}
	if n := len(e.tg.to(chatRua)); n != 0 {
		t.Errorf("rua should not get it, got %d", n)
	}
}

func TestPartialParseAlerts(t *testing.T) {
	e := newEnv(t)
	e.src.statuses["a1"] = source.ParsePartial
	e.src.pages["a1"] = source.Parsed{Number: 5, Title: "T", Problems: []string{"pontuação não encontrada no rodapé"}}
	e.src.set(lst("a1", 5, "T", catArt, time.Time{}))
	e.run(t)
	if n := len(e.tg.to(chatArt)); n != 1 {
		t.Errorf("a partial parse is still delivered, got %d", n)
	}
	alerts := e.tg.to(chatAdm)
	if len(alerts) != 1 || !strings.Contains(alerts[0].text, "pontuação não encontrada") {
		t.Errorf("admin alert: %+v", alerts)
	}
}

func TestFailedParseSendsUnreadable(t *testing.T) {
	e := newEnv(t)
	e.src.statuses["a1"] = source.ParseFailed
	e.src.pages["a1"] = source.Parsed{Problems: []string{"rodapé (div.rodape) não encontrado"}}
	e.src.set(lst("a1", 5, "T", catArt, time.Time{}))
	e.run(t)
	msgs := e.tg.to(chatArt)
	if len(msgs) != 1 || !strings.Contains(msgs[0].text, "Não consegui ler") {
		t.Errorf("unreadable: %+v", msgs)
	}
}

func TestListFailureIsAFailedRun(t *testing.T) {
	e := newEnv(t)
	e.src.listErr = errors.New("HTTP 503")
	sum := e.run(t)
	if !sum.Failed || len(sum.Errors) == 0 {
		t.Fatalf("summary: %+v", sum)
	}
	if e.lastPing() != "POST /hb/fail" {
		t.Errorf("heartbeat should report failure, got %q", e.lastPing())
	}
	run, _ := e.store.LastScrapeRun(ctx, e.cfg.Gincana.ID)
	if run.OK {
		t.Error("scrape run should be marked not ok")
	}
}

func TestPartialListStillDelivers(t *testing.T) {
	e := newEnv(t)
	e.src.listErr = errors.New("categoria rua: HTTP 500")
	e.src.set(lst("a1", 1, "A", catArt, time.Time{}))
	sum := e.run(t)
	if sum.Failed || sum.NewTasks != 1 {
		t.Errorf("a partially readable list is not a failed run: %+v", sum)
	}
}

func TestEmptyListAnomaly(t *testing.T) {
	e := newEnv(t)
	e.src.set(lst("a", 1, "A", catArt, time.Time{}), lst("b", 2, "B", catArt, time.Time{}), lst("c", 3, "C", catArt, time.Time{}))
	e.run(t)
	e.tg.reset()
	e.src.set()
	e.clk.t = e.clk.t.Add(5 * time.Minute)
	e.run(t)
	alerts := e.tg.to(chatAdm)
	if len(alerts) != 1 || !strings.Contains(alerts[0].text, "Lista de tarefas vazia") {
		t.Errorf("anomaly alert: %+v", alerts)
	}
}

func TestBurstSleepsAndCatchesLatePosts(t *testing.T) {
	e := newEnv(t)
	e.cfg.Schedule.Burst = []config.Duration{0, config.Duration(40 * time.Second), config.Duration(80 * time.Second)}
	// The task appears on the organizadora's site between the first and second scrape.
	e.p.Source = &lateSource{fakeSource: e.src, appearAfter: 1, listing: lst("late", 9, "ATRASADA", catArt, time.Time{})}
	sum := e.run(t)
	if sum.NewTasks != 1 {
		t.Fatalf("late post not caught: %+v", sum)
	}
	if len(e.clk.sleeps) != 2 || e.clk.sleeps[0] != 40*time.Second || e.clk.sleeps[1] != 40*time.Second {
		t.Errorf("sleeps = %v, want [40s 40s]", e.clk.sleeps)
	}
}

type lateSource struct {
	*fakeSource
	appearAfter int
	listing     source.Listing
	calls       int
}

func (l *lateSource) List(c context.Context) ([]source.Listing, error) {
	l.calls++
	if l.calls > l.appearAfter {
		return []source.Listing{l.listing}, nil
	}
	return nil, nil
}

func TestInterruptedBurst(t *testing.T) {
	e := newEnv(t)
	e.cfg.Schedule.Burst = []config.Duration{0, config.Duration(time.Minute)}
	e.p.Sleep = func(context.Context, time.Duration) error { return context.DeadlineExceeded }
	e.src.set(lst("a1", 1, "A", catArt, time.Time{}))
	sum := e.run(t)
	if sum.NewTasks != 1 || !strings.Contains(strings.Join(sum.Errors, ","), "interrupted") {
		t.Errorf("interrupted burst keeps what it got: %+v", sum)
	}
}

func TestSkipsWhenLocked(t *testing.T) {
	e := newEnv(t)
	unlock, ok, err := e.store.TryLock(ctx, "poll:"+e.cfg.Gincana.ID)
	if err != nil || !ok {
		t.Fatal(err)
	}
	defer unlock()
	sum := e.run(t)
	if !sum.Skipped || e.src.listCalls != 0 {
		t.Errorf("should skip without scraping: %+v", sum)
	}
}

func TestNoChatsConfigured(t *testing.T) {
	e := newEnv(t)
	for id, s := range e.cfg.Setores {
		s.TelegramChat = 0
		e.cfg.Setores[id] = s
	}
	e.cfg.Telegram.FechamentoChat, e.cfg.Telegram.AdminChat = 0, 0
	e.src.set(lst("x", 1, "A", "", time.Time{}))
	sum := e.run(t)
	if sum.NewTasks != 1 || len(e.tg.sent) != 0 {
		t.Errorf("no chats: recorded but nothing sent: %+v %d", sum, len(e.tg.sent))
	}
}

func TestSameChatForSetorAndFechamento(t *testing.T) {
	e := newEnv(t)
	e.cfg.Telegram.FechamentoChat = -1001 // same as artistica
	e.src.set(lst("a1", 1, "A", catArt, time.Time{}))
	e.run(t)
	if n := len(e.tg.to(chatArt)); n != 1 {
		t.Errorf("a chat shouldn't get the same task twice, got %d", n)
	}
}

func TestArchiveErrorsDontBlockDelivery(t *testing.T) {
	e := newEnv(t)
	e.p.Archive = failingArchive{}
	e.src.set(lst("a1", 1, "A", catArt, time.Time{}))
	sum := e.run(t)
	if len(e.tg.to(chatArt)) != 1 {
		t.Error("archive failure must not block notifications")
	}
	if len(sum.Errors) == 0 {
		t.Error("archive failure should be reported")
	}
}

type failingArchive struct{}

func (failingArchive) Put(context.Context, string, []byte, string) error {
	return errors.New("disk full")
}

func TestListingWithoutNumberIsReported(t *testing.T) {
	e := newEnv(t)
	e.src.set(source.Listing{OrganizerID: "zz", Title: "?", CategoriaID: catArt}, lst("a1", 1, "A", catArt, time.Time{}))
	sum := e.run(t)
	if sum.NewTasks != 1 || sum.Failed || len(sum.Errors) != 1 {
		t.Errorf("bad row is reported, the rest proceeds: %+v", sum)
	}
}

func TestSleepContext(t *testing.T) {
	if err := SleepContext(ctx, time.Millisecond); err != nil {
		t.Error(err)
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if err := SleepContext(c, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
}

func TestDatabaseDown(t *testing.T) {
	e := newEnv(t)
	e.store.Close()
	if _, err := e.p.Run(ctx); err == nil {
		t.Error("a run that can't reach the database must return an error")
	}
	if e.lastPing() != "POST /hb/fail" {
		t.Errorf("heartbeat should report failure, got %q", e.lastPing())
	}
}
