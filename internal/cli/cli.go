// Package cli implements the `ats` command line. Kept out of package main so
// it can be tested end to end.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/archive"
	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/heartbeat"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
	"github.com/linkisgrim/auto-task-sheet/internal/poll"
	"github.com/linkisgrim/auto-task-sheet/internal/source"
	"github.com/linkisgrim/auto-task-sheet/internal/source/blackout"
)

// Version is set at build time with -ldflags "-X .../internal/cli.Version=...".
var Version = "dev"

// Env reads environment variables (os.Getenv in production).
type Env func(string) string

// Environment variables.
const (
	EnvConfig       = "ATS_CONFIG"
	EnvDatabaseURL  = "ATS_DATABASE_URL"
	EnvTelegram     = "ATS_TELEGRAM_TOKEN"
	EnvTelegramAPI  = "ATS_TELEGRAM_API" // override for tests
	EnvArchiveDir   = "ATS_ARCHIVE_DIR"
	EnvHeartbeatURL = "ATS_HEARTBEAT_URL"
	EnvLogFormat    = "ATS_LOG_FORMAT" // json (default) or text
)

const usage = `ats: gincana task tooling

Usage:
  ats migrate  [-config file]                      apply database migrations and sync the config
  ats poll     [-config file] [-dry-run]           one scheduled poller run
  ats check    [-config file] [-db] [-live] [-send-test]
                                                   validate config; optionally database, live site, Telegram chats
  ats serve    [-config file] [-addr :8080] [-set-webhook]
                                                   web panel, Telegram webhook, /tick
  ats invite   [-config file] -name "Ana" -role fechamento [-role lider_setor:artistica] [-ttl 168h]
                                                   add a person and print their invite links
  ats people   [-config file]                      list people and roles
  ats replay   file.html                           parse a saved task list or task page and print the result
  ats version

Environment: ATS_CONFIG, ATS_DATABASE_URL, ATS_TELEGRAM_TOKEN, ATS_ARCHIVE_DIR,
ATS_HEARTBEAT_URL, ATS_LOG_FORMAT (json|text), ATS_PUBLIC_URL,
ATS_TELEGRAM_WEBHOOK_SECRET, ATS_TELEGRAM_BOT, ATS_TICK_SECRET,
ATS_TICK_HEARTBEAT_URL, PORT.
`

// Run executes the command line and returns the process exit code.
func Run(ctx context.Context, args []string, env Env, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	cmd, rest := args[0], args[1:]
	var err error
	switch cmd {
	case "migrate":
		err = runMigrate(ctx, rest, env, stdout, stderr)
	case "poll":
		err = runPoll(ctx, rest, env, stdout, stderr)
	case "check":
		err = runCheck(ctx, rest, env, stdout, stderr)
	case "serve":
		err = runServe(ctx, rest, env, stdout, stderr)
	case "invite":
		err = runInvite(ctx, rest, env, stdout, stderr)
	case "people":
		err = runPeople(ctx, rest, env, stdout, stderr)
	case "replay":
		err = runReplay(rest, stdout, stderr)
	case "version":
		fmt.Fprintln(stdout, "ats", Version)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", cmd, usage)
		return 2
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 2
		}
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func newFlags(name string, stderr io.Writer, env Env) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", env(EnvConfig), "gincana config file ("+EnvConfig+")")
	return fs, cfgPath
}

func loadConfig(path string) (*config.Config, error) {
	if path == "" {
		return nil, errors.New("no config: pass -config or set " + EnvConfig)
	}
	return config.Load(path)
}

func openDB(ctx context.Context, env Env) (*db.Store, error) {
	url := env(EnvDatabaseURL)
	if url == "" {
		return nil, errors.New(EnvDatabaseURL + " is not set")
	}
	return db.Open(ctx, url)
}

func logger(env Env, w io.Writer) *slog.Logger {
	if env(EnvLogFormat) == "text" {
		return slog.New(slog.NewTextHandler(w, nil))
	}
	return slog.New(slog.NewJSONHandler(w, nil))
}

func newSource(c *config.Config) source.Source {
	cats := make([]string, 0, len(c.Source.Categorias))
	for id := range c.Source.Categorias {
		cats = append(cats, id)
	}
	sort.Strings(cats)
	return blackout.New(c.Source.BaseURL, c.Source.GincanaHash, cats, c.Location)
}

func telegram(env Env) *notify.Telegram {
	tg := notify.NewTelegram(env(EnvTelegram))
	if api := env(EnvTelegramAPI); api != "" {
		tg.BaseURL = api
	}
	return tg
}

// --- migrate ---

func runMigrate(ctx context.Context, args []string, env Env, stdout, stderr io.Writer) error {
	fs, cfgPath := newFlags("migrate", stderr, env)
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	store, err := openDB(ctx, env)
	if err != nil {
		return err
	}
	defer store.Close()
	applied, err := store.Migrate(ctx)
	if err != nil {
		return err
	}
	for _, m := range applied {
		fmt.Fprintln(stdout, "applied", m)
	}
	if len(applied) == 0 {
		fmt.Fprintln(stdout, "database is up to date")
	}
	if err := store.SyncConfig(ctx, c); err != nil {
		return fmt.Errorf("sync config: %w", err)
	}
	fmt.Fprintf(stdout, "config %s synced\n", c.Gincana.ID)
	return nil
}

// --- poll ---

func runPoll(ctx context.Context, args []string, env Env, stdout, stderr io.Writer) error {
	fs, cfgPath := newFlags("poll", stderr, env)
	dryRun := fs.Bool("dry-run", false, "log notifications instead of sending them")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	log := logger(env, stdout).With("gincana", c.Gincana.ID)

	channel := notify.ChannelTelegram
	senders := map[string]notify.Sender{}
	if *dryRun {
		channel = notify.ChannelLog
		senders[notify.ChannelLog] = notify.LogSender(log)
	} else {
		if env(EnvTelegram) == "" {
			return errors.New(EnvTelegram + " is not set (use -dry-run to only log)")
		}
		senders[notify.ChannelTelegram] = telegram(env)
	}

	store, err := openDB(ctx, env)
	if err != nil {
		return err
	}
	defer store.Close()

	dir := env(EnvArchiveDir)
	if dir == "" {
		dir = "data"
	}
	admin := ""
	if c.Telegram.AdminChat != 0 {
		admin = strconv.FormatInt(c.Telegram.AdminChat, 10)
	}
	p := &poll.Poller{
		Cfg: c, Store: store, Source: newSource(c), Archive: archive.Dir{Root: dir},
		Dispatcher: &notify.Dispatcher{Store: store, Senders: senders, Log: log, Now: time.Now, AdminChannel: channel, AdminTarget: admin},
		Heartbeat:  heartbeat.New(env(EnvHeartbeatURL)),
		Log:        log, Now: time.Now, Sleep: poll.SleepContext, Channel: channel,
	}
	sum, err := p.Run(ctx)
	if err != nil {
		return err
	}
	if sum.Failed {
		return fmt.Errorf("run failed: %s", strings.Join(sum.Errors, "; "))
	}
	return nil
}

// --- check ---

func runCheck(ctx context.Context, args []string, env Env, stdout, stderr io.Writer) error {
	fs, cfgPath := newFlags("check", stderr, env)
	checkDB := fs.Bool("db", false, "check the database connection and migrations")
	live := fs.Bool("live", false, "read the live site once (no notifications)")
	sendTest := fs.Bool("send-test", false, "send a test message to every configured chat")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "config: %s (%s), %d setores, %d categorias — ok\n", c.Gincana.ID, c.Gincana.Name, len(c.Setores), len(c.Source.Categorias))

	var problems []string
	chats := configuredChats(c)
	for _, ch := range chats {
		if ch.id == 0 {
			problems = append(problems, "chat not configured: "+ch.name)
		}
	}

	if *checkDB {
		if err := checkDatabase(ctx, env, stdout); err != nil {
			problems = append(problems, "database: "+err.Error())
		}
	}
	if *live {
		if err := checkLive(ctx, c, stdout); err != nil {
			problems = append(problems, "live site: "+err.Error())
		}
	}
	if *sendTest {
		if env(EnvTelegram) == "" {
			problems = append(problems, EnvTelegram+" is not set")
		} else {
			tg := telegram(env)
			for _, ch := range chats {
				if ch.id == 0 {
					continue
				}
				text := fmt.Sprintf("✅ Teste do ats (%s): este chat recebe <b>%s</b>.", c.Gincana.ID, ch.name)
				if _, err := tg.Send(ctx, strconv.FormatInt(ch.id, 10), notify.Message{Text: text}, ""); err != nil {
					problems = append(problems, fmt.Sprintf("send to %s (%d): %v", ch.name, ch.id, err))
				} else {
					fmt.Fprintf(stdout, "sent test message to %s\n", ch.name)
				}
			}
		}
	}

	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(stdout, "PROBLEM:", p)
		}
		return fmt.Errorf("%d problem(s)", len(problems))
	}
	fmt.Fprintln(stdout, "all checks passed")
	return nil
}

type chat struct {
	name string
	id   int64
}

func configuredChats(c *config.Config) []chat {
	var out []chat
	ids := make([]string, 0, len(c.Setores))
	for id := range c.Setores {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		out = append(out, chat{"setor " + c.Setores[id].Name, c.Setores[id].TelegramChat})
	}
	return append(out,
		chat{"Fechamento", c.Telegram.FechamentoChat},
		chat{"Líderes Gerais", c.Telegram.LideresGeraisChat},
		chat{"admin", c.Telegram.AdminChat},
	)
}

func checkDatabase(ctx context.Context, env Env, stdout io.Writer) error {
	store, err := openDB(ctx, env)
	if err != nil {
		return err
	}
	defer store.Close()
	var n int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil {
		return fmt.Errorf("migrations not applied (run ats migrate): %w", err)
	}
	fmt.Fprintf(stdout, "database: reachable, %d migration(s) applied\n", n)
	return nil
}

func checkLive(ctx context.Context, c *config.Config, stdout io.Writer) error {
	src := newSource(c)
	listings, err := src.List(ctx)
	fmt.Fprintf(stdout, "live: %d task(s) listed\n", len(listings))
	unmapped := 0
	for _, l := range listings {
		if l.CategoriaID == "" {
			unmapped++
			fmt.Fprintf(stdout, "live: unmapped categoria for task %s — %s\n", l.NumberLabel, l.Title)
		}
	}
	if err != nil {
		return err
	}
	for i, l := range listings {
		if i == 3 {
			break
		}
		raw, err := src.Fetch(ctx, l)
		if err != nil {
			return fmt.Errorf("fetch %s: %w", l.NumberLabel, err)
		}
		p, st := src.Parse(raw)
		fmt.Fprintf(stdout, "live: task %s parsed %s (lote %d, max %v) %v\n", l.NumberLabel, st, p.Lote, ptr(p.MaxPoints), p.Problems)
	}
	if unmapped > 0 {
		return fmt.Errorf("%d task(s) in categorias missing from the config", unmapped)
	}
	return nil
}

func ptr(p *int) any {
	if p == nil {
		return "?"
	}
	return *p
}

// --- replay ---

func runReplay(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	fs.SetOutput(stderr)
	base := fs.String("base-url", "https://equipeblackout.com", "base URL for links")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("replay needs exactly one file")
	}
	b, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if strings.Contains(string(b), "listaTarefas") {
		ls, err := blackout.ParseList(b, *base, nil)
		if err != nil {
			return err
		}
		return enc.Encode(ls)
	}
	p, st := blackout.ParseTask(b, *base+"/view.php")
	return enc.Encode(struct {
		Status source.ParseStatus
		Parsed source.Parsed
	}{st, p})
}
