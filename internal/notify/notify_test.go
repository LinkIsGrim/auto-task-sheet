package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/db/dbtest"
	"github.com/linkisgrim/auto-task-sheet/internal/source"
)

var ctx = context.Background()

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// --- Telegram client ---

type tgCall struct {
	path string
	body map[string]any
}

func tgServer(t *testing.T, respond func(n int, body map[string]any) (int, string)) (*Telegram, *[]tgCall) {
	t.Helper()
	var mu sync.Mutex
	var calls []tgCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		calls = append(calls, tgCall{r.URL.Path, body})
		n := len(calls)
		mu.Unlock()
		code, resp := respond(n, body)
		w.WriteHeader(code)
		io.WriteString(w, resp)
	}))
	t.Cleanup(srv.Close)
	tg := NewTelegram("123:SECRET")
	tg.BaseURL = srv.URL
	return tg, &calls
}

func TestTelegramSendOK(t *testing.T) {
	tg, calls := tgServer(t, func(int, map[string]any) (int, string) {
		return 200, `{"ok":true,"result":{"message_id":42}}`
	})
	id, err := tg.Send(ctx, "-1001", Message{Text: "<b>oi</b>"}, "7")
	if err != nil || id != "42" {
		t.Fatalf("send: %q %v", id, err)
	}
	c := (*calls)[0]
	if c.path != "/bot123:SECRET/sendMessage" {
		t.Errorf("path = %s", c.path)
	}
	if c.body["chat_id"] != "-1001" || c.body["parse_mode"] != "HTML" {
		t.Errorf("body = %v", c.body)
	}
	rp, _ := c.body["reply_parameters"].(map[string]any)
	if rp["message_id"] != float64(7) || rp["allow_sending_without_reply"] != true {
		t.Errorf("reply parameters = %v", rp)
	}

	// No reply, and an unparseable reply id, both send without reply_parameters.
	for _, reply := range []string{"", "abc"} {
		tg.Send(ctx, "-1001", Message{Text: "x"}, reply)
		if _, ok := (*calls)[len(*calls)-1].body["reply_parameters"]; ok {
			t.Errorf("reply %q should not set reply_parameters", reply)
		}
	}
}

func TestTelegramErrors(t *testing.T) {
	tests := []struct {
		name       string
		code       int
		resp       string
		permanent  bool
		retryAfter time.Duration
	}{
		{"rate limited", 429, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":7}}`, false, 7 * time.Second},
		{"chat not found", 400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`, true, 0},
		{"bot blocked", 403, `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked"}`, true, 0},
		{"bad token", 401, `{"ok":false,"error_code":401,"description":"Unauthorized"}`, true, 0},
		{"server error", 502, `{"ok":false,"error_code":502,"description":"Bad Gateway"}`, false, 0},
		{"garbage", 502, `<html>nginx</html>`, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tg, _ := tgServer(t, func(int, map[string]any) (int, string) { return tt.code, tt.resp })
			_, err := tg.Send(ctx, "-1", Message{Text: "x"}, "")
			var se *SendError
			if !errors.As(err, &se) {
				t.Fatalf("want *SendError, got %v", err)
			}
			if se.Permanent != tt.permanent || se.RetryAfter != tt.retryAfter {
				t.Errorf("permanent=%v retryAfter=%s, want %v %s", se.Permanent, se.RetryAfter, tt.permanent, tt.retryAfter)
			}
			if strings.Contains(err.Error(), "SECRET") {
				t.Error("error leaks the token")
			}
		})
	}
}

func TestTelegramNetworkErrorRedactsToken(t *testing.T) {
	tg := NewTelegram("999:TOPSECRET")
	tg.BaseURL = "http://127.0.0.1:1"
	_, err := tg.Send(ctx, "-1", Message{Text: "x"}, "")
	var se *SendError
	if !errors.As(err, &se) || se.Permanent {
		t.Fatalf("network errors are transient: %v", err)
	}
	if strings.Contains(err.Error(), "TOPSECRET") {
		t.Errorf("token leaked in %q", err)
	}
	if !errors.Is(err, se.Err) || se.Unwrap() == nil {
		t.Error("unwrap")
	}

	tg.BaseURL = "://bad"
	if _, err := tg.Send(ctx, "-1", Message{Text: "x"}, ""); !errors.As(err, &se) || !se.Permanent {
		t.Errorf("a malformed URL is permanent: %v", err)
	}
	if redact(errors.New("x"), "") == nil {
		t.Error("redact with empty token")
	}
}

func TestTelegramEditAndButtons(t *testing.T) {
	tg, calls := tgServer(t, func(int, map[string]any) (int, string) { return 200, `{"ok":true,"result":{"message_id":9}}` })
	buttons := [][]Button{{{Text: "Sim", Data: "c:1"}, {Text: "Não", Data: "r:1"}}}
	if _, err := tg.Send(ctx, "-1", Message{Text: "x", Buttons: buttons}, ""); err != nil {
		t.Fatal(err)
	}
	kb := (*calls)[0].body["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
	if row := kb[0].([]any); len(row) != 2 || row[1].(map[string]any)["callback_data"] != "r:1" {
		t.Errorf("keyboard = %v", kb)
	}
	if err := tg.EditMessage(ctx, "-1", "9", "novo", buttons); err != nil {
		t.Fatal(err)
	}
	c := (*calls)[1]
	if c.path != "/bot123:SECRET/editMessageText" || c.body["message_id"] != float64(9) || c.body["reply_markup"] == nil {
		t.Errorf("edit = %+v", c)
	}
	tg.EditMessage(ctx, "-1", "9", "sem botões", nil)
	if _, ok := (*calls)[2].body["reply_markup"]; ok {
		t.Error("nil buttons should remove the keyboard")
	}
	if err := tg.EditMessage(ctx, "-1", "abc", "x", nil); err == nil {
		t.Error("bad message id")
	}
	if err := tg.AnswerCallback(ctx, "cb", "ok"); err != nil || (*calls)[3].path != "/bot123:SECRET/answerCallbackQuery" {
		t.Errorf("answer: %v", err)
	}
	if err := tg.SetWebhook(ctx, "https://x/hook", "s"); err != nil || (*calls)[4].body["secret_token"] != "s" {
		t.Errorf("webhook: %v", err)
	}
}

func TestTelegramTruncatesLongText(t *testing.T) {
	tg, calls := tgServer(t, func(int, map[string]any) (int, string) { return 200, `{"ok":true,"result":{"message_id":1}}` })
	tg.Send(ctx, "-1", Message{Text: strings.Repeat("á", MaxMessageLen+100)}, "")
	text := (*calls)[0].body["text"].(string)
	if n := len([]rune(text)); n != MaxMessageLen || !strings.HasSuffix(text, "…") {
		t.Errorf("len = %d", n)
	}
	if Truncate("curto", 10) != "curto" {
		t.Error("short strings unchanged")
	}
}

// --- templates ---

func sampleTask() db.Task {
	pts := 400
	posted := time.Date(2027, 4, 10, 12, 5, 0, 0, time.UTC)
	return db.Task{
		ID: 1, NumberLabel: "020", Title: "NOSSA HISTÓRIA <NA> LIBERATO", SetorName: "Artística", Subsetor: "midias",
		CategoriaName: "Mídia", Lote: 2, Revision: 1, Link: "https://b/view.php?q=a&b=c", PostedAt: &posted, MaxPoints: &pts,
		Parsed: &source.Parsed{DeliveryText: "No Lote 2", ScoringText: "400 pontos", Body: "Façam um vídeo & editem.", ImageURLs: []string{"a", "b"}},
	}
}

func TestTaskMessageNew(t *testing.T) {
	sp, _ := time.LoadLocation("America/Sao_Paulo")
	m := TaskMessage(sampleTask(), KindNew, sp)
	for _, want := range []string{
		"🆕 <b>Tarefa 020 — NOSSA HISTÓRIA &lt;NA&gt; LIBERATO</b>",
		"Setor: Artística · midias (categoria Mídia)",
		"📦 Lote 2",
		"⏰ Entrega: No Lote 2",
		"🏆 Pontuação: 400 pontos",
		"📷 2 imagens na tarefa",
		"🕒 Postada 10/04 09:05", // UTC 12:05 is 09:05 in São Paulo
		"🔗 https://b/view.php?q=a&amp;b=c",
		"Façam um vídeo &amp; editem.",
	} {
		if !strings.Contains(m, want) {
			t.Errorf("missing %q in:\n%s", want, m)
		}
	}
}

func TestTaskMessageVariants(t *testing.T) {
	task := sampleTask()
	task.Lote = 0
	task.CategoriaName = ""
	task.Subsetor = ""
	task.Revision = 3
	task.Parsed.ImageURLs = []string{"x"}
	m := TaskMessage(task, KindRevision, time.UTC)
	for _, want := range []string{"✏️", "revisão 3", "🏃 Fora de Lote", "categoria não mapeada", "📷 1 imagem na tarefa"} {
		if !strings.Contains(m, want) {
			t.Errorf("revision message missing %q:\n%s", want, m)
		}
	}
	if strings.Contains(m, "Façam") {
		t.Error("revision messages are short: no body")
	}

	if m := TaskMessage(task, KindDetails, time.UTC); !strings.Contains(m, "📄") || !strings.Contains(m, "Façam") {
		t.Errorf("details message:\n%s", m)
	}

	task.Parsed = nil
	task.PostedAt = nil
	m = TaskMessage(task, KindUnreadable, time.UTC)
	if !strings.Contains(m, "Não consegui ler") || !strings.Contains(m, "🔗") || strings.Contains(m, "Lote") || strings.Contains(m, "Postada") {
		t.Errorf("unreadable message:\n%s", m)
	}
}

func TestTaskMessageStaysUnderLimit(t *testing.T) {
	task := sampleTask()
	task.Parsed.Body = strings.Repeat("<texto longo> ", 2000)
	m := TaskMessage(task, KindNew, time.UTC)
	if n := len([]rune(m)); n > MaxMessageLen {
		t.Errorf("message has %d runes, limit %d", n, MaxMessageLen)
	}
	if !strings.HasSuffix(m, "…") {
		t.Error("long body should be cut with an ellipsis")
	}
}

func TestAlertMessage(t *testing.T) {
	m := AlertMessage("Falha <grave>", "linha & 1", strings.Repeat("x", 600))
	if !strings.HasPrefix(m, "🚨 <b>Falha &lt;grave&gt;</b>") || !strings.Contains(m, "• linha &amp; 1") {
		t.Errorf("alert:\n%s", m)
	}
	if strings.Count(m, "x") > 500 {
		t.Error("alert lines are capped")
	}
}

// --- dispatcher ---

type fakeSender struct {
	mu    sync.Mutex
	calls []struct{ target, text, replyTo string }
	fail  func(target string, n int) error
	next  int
}

func (f *fakeSender) Send(_ context.Context, target string, msg Message, replyTo string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, struct{ target, text, replyTo string }{target, msg.Text, replyTo})
	if f.fail != nil {
		if err := f.fail(target, len(f.calls)); err != nil {
			return "", err
		}
	}
	f.next++
	return fmt.Sprint(100 + f.next), nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func setup(t *testing.T) (*db.Store, *config.Config, int64, *clock) {
	t.Helper()
	s := dbtest.New(t)
	c, err := config.Load("../../config/liberato-2027.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SyncConfig(ctx, c); err != nil {
		t.Fatal(err)
	}
	clk := &clock{time.Date(2027, 4, 10, 11, 0, 0, 0, time.UTC)}
	r, err := s.RecordListing(ctx, c.Gincana.ID, source.Listing{OrganizerID: "x", Number: 1, NumberLabel: "001", Title: "T", Link: "l"},
		db.Placement{Setor: "artistica"}, clk.now())
	if err != nil {
		t.Fatal(err)
	}
	return s, c, r.TaskID, clk
}

func enqueue(t *testing.T, s *db.Store, g string, taskID int64, target, key string, msg Message, now time.Time) {
	t.Helper()
	payload, _ := json.Marshal(msg)
	if _, err := s.Enqueue(ctx, []db.OutboxItem{{GincanaID: g, Channel: ChannelTelegram, Target: target, Kind: OutboxTask, TaskID: &taskID, Payload: payload, DedupKey: key}}, now); err != nil {
		t.Fatal(err)
	}
}

func TestDispatcherSendsAndThreads(t *testing.T) {
	s, c, taskID, clk := setup(t)
	g := c.Gincana.ID
	fs := &fakeSender{}
	d := &Dispatcher{Store: s, Senders: map[string]Sender{ChannelTelegram: fs}, Log: quietLog(), Now: clk.now}

	enqueue(t, s, g, taskID, "-1", "new:-1", Message{Text: "nova"}, clk.now())
	enqueue(t, s, g, taskID, "-2", "new:-2", Message{Text: "nova"}, clk.now())
	st, err := d.Drain(ctx)
	if err != nil || st.Sent != 2 {
		t.Fatalf("drain: %+v %v", st, err)
	}

	// A revision replies to the first message in each chat.
	enqueue(t, s, g, taskID, "-1", "rev:-1", Message{Text: "revisão", ReplyToTask: true}, clk.now())
	enqueue(t, s, g, taskID, "-2", "rev:-2", Message{Text: "revisão", ReplyToTask: true}, clk.now())
	if st, _ := d.Drain(ctx); st.Sent != 2 {
		t.Fatalf("second drain: %+v", st)
	}
	replies := map[string]string{}
	for _, call := range fs.calls[2:] {
		replies[call.target] = call.replyTo
	}
	if replies["-1"] != "101" || replies["-2"] != "102" {
		t.Errorf("revisions should reply to the original message per chat, got %v", replies)
	}
}

func TestDispatcherRetriesThenSucceeds(t *testing.T) {
	s, c, taskID, clk := setup(t)
	fs := &fakeSender{fail: func(_ string, n int) error {
		if n == 1 {
			return &SendError{RetryAfter: 30 * time.Second, Err: errors.New("429")}
		}
		return nil
	}}
	d := &Dispatcher{Store: s, Senders: map[string]Sender{ChannelTelegram: fs}, Log: quietLog(), Now: clk.now}
	enqueue(t, s, c.Gincana.ID, taskID, "-1", "k", Message{Text: "x"}, clk.now())

	if st, _ := d.Drain(ctx); st.Retried != 1 || st.Sent != 0 {
		t.Fatalf("first: %+v", st)
	}
	// Not due yet: Telegram asked for 30s, more than the 10s backoff.
	clk.advance(20 * time.Second)
	if st, _ := d.Drain(ctx); st.Sent != 0 {
		t.Fatalf("retried before retry_after: %+v", st)
	}
	clk.advance(15 * time.Second)
	if st, _ := d.Drain(ctx); st.Sent != 1 {
		t.Fatalf("retry: %+v", st)
	}
}

func TestDispatcherGivesUpAndAlertsAdmin(t *testing.T) {
	s, c, taskID, clk := setup(t)
	fs := &fakeSender{fail: func(target string, _ int) error {
		if target == "-dead" {
			return &SendError{Permanent: true, Err: errors.New("chat not found")}
		}
		return nil
	}}
	d := &Dispatcher{Store: s, Senders: map[string]Sender{ChannelTelegram: fs}, Log: quietLog(), Now: clk.now,
		AdminChannel: ChannelTelegram, AdminTarget: "-admin"}
	enqueue(t, s, c.Gincana.ID, taskID, "-dead", "k", Message{Text: "x"}, clk.now())

	st, err := d.Drain(ctx)
	if err != nil || st.Dead != 1 {
		t.Fatalf("drain: %+v %v", st, err)
	}
	// The alert was enqueued and sent in the same drain.
	var alert string
	for _, call := range fs.calls {
		if call.target == "-admin" {
			alert = call.text
		}
	}
	if !strings.Contains(alert, "Notificação não entregue") || !strings.Contains(alert, "chat not found") {
		t.Errorf("admin alert = %q", alert)
	}
	stats, _ := s.OutboxStats(ctx, c.Gincana.ID)
	if stats["dead"] != 1 || stats["sent"] != 1 {
		t.Errorf("stats = %v", stats)
	}
}

func TestDispatcherMaxAttempts(t *testing.T) {
	s, c, taskID, clk := setup(t)
	fs := &fakeSender{fail: func(string, int) error { return errors.New("timeout") }}
	d := &Dispatcher{Store: s, Senders: map[string]Sender{ChannelTelegram: fs}, Log: quietLog(), Now: clk.now, MaxAttempts: 3,
		AdminChannel: ChannelTelegram, AdminTarget: "-admin"}
	enqueue(t, s, c.Gincana.ID, taskID, "-1", "k", Message{Text: "x"}, clk.now())
	dead := 0
	for range 10 {
		st, _ := d.Drain(ctx)
		dead += st.Dead
		clk.advance(time.Hour)
	}
	// The task message dies after 3 attempts; the admin alert about it also
	// fails (same fake) and dies, but must not generate an alert about itself.
	if dead != 2 {
		t.Errorf("dead = %d, want 2 (message + its alert, no alert loop)", dead)
	}
}

func TestDispatcherBadRows(t *testing.T) {
	s, c, taskID, clk := setup(t)
	g := c.Gincana.ID
	d := &Dispatcher{Store: s, Senders: map[string]Sender{}, Log: quietLog(), Now: clk.now}
	s.Enqueue(ctx, []db.OutboxItem{
		{GincanaID: g, Channel: "fcm", Target: "t", Kind: OutboxTask, TaskID: &taskID, Payload: json.RawMessage(`{"text":"x"}`), DedupKey: "a"},
		{GincanaID: g, Channel: ChannelTelegram, Target: "t", Kind: OutboxTask, TaskID: &taskID, Payload: json.RawMessage(`"not an object"`), DedupKey: "b"},
	}, clk.now())
	st, err := d.Drain(ctx)
	if err != nil || st.Dead != 2 {
		t.Errorf("unknown channel and bad payload are dead letters: %+v %v", st, err)
	}
}

func TestDispatcherStopsOnCancel(t *testing.T) {
	s, c, taskID, clk := setup(t)
	cctx, cancel := context.WithCancel(ctx)
	fs := &fakeSender{fail: func(string, int) error { cancel(); return nil }}
	d := &Dispatcher{Store: s, Senders: map[string]Sender{ChannelTelegram: fs}, Log: quietLog(), Now: clk.now}
	enqueue(t, s, c.Gincana.ID, taskID, "-1", "k1", Message{Text: "x"}, clk.now())
	enqueue(t, s, c.Gincana.ID, taskID, "-2", "k2", Message{Text: "y"}, clk.now())
	st, err := d.Drain(cctx)
	if !errors.Is(err, context.Canceled) || st.Sent != 1 {
		t.Errorf("cancel: %+v %v", st, err)
	}
}

func TestBackoff(t *testing.T) {
	want := map[int]time.Duration{
		0: 10 * time.Second, 1: 10 * time.Second, 2: 20 * time.Second, 3: 40 * time.Second,
		6: 320 * time.Second, 7: 10 * time.Minute, 20: 10 * time.Minute, // capped
	}
	for n, w := range want {
		if got := Backoff(n); got != w {
			t.Errorf("Backoff(%d) = %s, want %s", n, got, w)
		}
	}
}

func TestLogSenderAndEnqueueAlert(t *testing.T) {
	ls := LogSender(quietLog())
	a, _ := ls.Send(ctx, "x", Message{Text: "y"}, "")
	b, _ := ls.Send(ctx, "x", Message{Text: "y"}, "")
	if a == b || !strings.HasPrefix(a, "dry-") {
		t.Errorf("ids = %q %q", a, b)
	}
	s, c, _, clk := setup(t)
	if ok, err := EnqueueAlert(ctx, s, c.Gincana.ID, ChannelTelegram, "", "k", "x", clk.now()); ok || err != nil {
		t.Error("no admin target: nothing to enqueue")
	}
	ok1, _ := EnqueueAlert(ctx, s, c.Gincana.ID, ChannelTelegram, "-a", "k", "x", clk.now())
	ok2, _ := EnqueueAlert(ctx, s, c.Gincana.ID, ChannelTelegram, "-a", "k", "x", clk.now())
	if !ok1 || ok2 {
		t.Errorf("alerts dedup by key: %v %v", ok1, ok2)
	}
}
