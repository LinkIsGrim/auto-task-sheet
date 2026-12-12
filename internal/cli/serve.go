package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/app"
	"github.com/linkisgrim/auto-task-sheet/internal/bot"
	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/domain"
	"github.com/linkisgrim/auto-task-sheet/internal/heartbeat"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
	"github.com/linkisgrim/auto-task-sheet/internal/tick"
	"github.com/linkisgrim/auto-task-sheet/internal/web"
)

// More environment variables, for serve and invite.
const (
	EnvPublicURL     = "ATS_PUBLIC_URL"              // e.g. https://painel.example
	EnvWebhookSecret = "ATS_TELEGRAM_WEBHOOK_SECRET" // checked on every Telegram update
	EnvBotUsername   = "ATS_TELEGRAM_BOT"            // for t.me invite links
	EnvTickSecret    = "ATS_TICK_SECRET"             // checked on /tick
	EnvTickHeartbeat = "ATS_TICK_HEARTBEAT_URL"      // dead-man check for /tick
	EnvPort          = "PORT"                        // set by Cloud Run
)

func runServe(ctx context.Context, args []string, env Env, stdout, stderr io.Writer) error {
	fs, cfgPath := newFlags("serve", stderr, env)
	port := env(EnvPort)
	if port == "" {
		port = "8080"
	}
	addr := fs.String("addr", ":"+port, "listen address")
	setWebhook := fs.Bool("set-webhook", false, "register the Telegram webhook at startup")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	log := logger(env, stdout).With("gincana", c.Gincana.ID)
	store, err := openDB(ctx, env)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.SyncConfig(ctx, c); err != nil {
		return fmt.Errorf("sync config: %w", err)
	}

	publicURL := strings.TrimRight(env(EnvPublicURL), "/")
	token := env(EnvTelegram)
	channel := notify.ChannelTelegram
	senders := map[string]notify.Sender{}
	var tg *notify.Telegram
	if token == "" {
		log.Warn(EnvTelegram + " not set: notifications are only logged")
		channel = notify.ChannelLog
		senders[notify.ChannelLog] = notify.LogSender(log)
	} else {
		tg = telegram(env)
		senders[notify.ChannelTelegram] = tg
	}

	a := app.New(c, store, channel, log)
	a.PublicURL = publicURL
	admin := ""
	if c.Telegram.AdminChat != 0 {
		admin = fmt.Sprint(c.Telegram.AdminChat)
	}
	disp := &notify.Dispatcher{Store: store, Senders: senders, Log: log, Now: time.Now, AdminChannel: channel, AdminTarget: admin}

	extra := map[string]http.Handler{}
	if tg != nil {
		secret := env(EnvWebhookSecret)
		if secret == "" {
			return errors.New(EnvWebhookSecret + " is required with " + EnvTelegram)
		}
		extra["POST /telegram/webhook"] = &bot.Bot{App: a, TG: tg, Secret: secret, PublicURL: publicURL, Log: log}
		if *setWebhook {
			if publicURL == "" {
				return errors.New("-set-webhook needs " + EnvPublicURL)
			}
			if err := tg.SetWebhook(ctx, publicURL+"/telegram/webhook", secret); err != nil {
				return fmt.Errorf("set webhook: %w", err)
			}
			log.Info("telegram webhook registered")
		}
	}
	if secret := env(EnvTickSecret); secret != "" {
		extra["POST /tick"] = &tick.Handler{Secret: secret, Dispatcher: disp, Heartbeat: heartbeat.New(env(EnvTickHeartbeat)), Log: log,
			Reminders: a.Reminders}
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	// The hub lives exactly as long as this function: it must not outlive
	// serve (and keep logging) on any return path.
	hubCtx, stopHub := context.WithCancel(ctx)
	hub := &web.Hub{Pool: store.Pool, GincanaID: c.Gincana.ID, Log: log}
	hubDone := make(chan struct{})
	go func() { hub.Run(hubCtx); close(hubDone) }()
	defer func() { stopHub(); <-hubDone }()
	ws := &web.Server{App: a, Hub: hub, Log: log, SecureCookie: strings.HasPrefix(publicURL, "https://"), Extra: extra}
	srv := &http.Server{
		Handler:           ws.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// Requests (including SSE streams) end when the server shuts down.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	log.Info("listening", "addr", ln.Addr().String(), "public_url", publicURL)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(shutdownCtx)
	log.Info("stopped")
	return nil
}

type roleFlags []domain.Grant

func (r *roleFlags) String() string { return fmt.Sprint(*r) }

// Set parses "role" or "role:setor".
func (r *roleFlags) Set(v string) error {
	role, setor, _ := strings.Cut(v, ":")
	*r = append(*r, domain.Grant{Role: role, Setor: setor})
	return nil
}

func runInvite(ctx context.Context, args []string, env Env, stdout, stderr io.Writer) error {
	fs, cfgPath := newFlags("invite", stderr, env)
	name := fs.String("name", "", "person's name, as shown in the panel")
	ttl := fs.Duration("ttl", 7*24*time.Hour, "how long the invite is valid")
	var roles roleFlags
	fs.Var(&roles, "role", "role, or role:setor for setor roles; repeatable ("+strings.Join(config.Roles, ", ")+")")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	if strings.TrimSpace(*name) == "" {
		return errors.New("-name is required")
	}
	if len(roles) == 0 {
		return errors.New("at least one -role is required")
	}
	rules := domain.NewRules(c)
	for _, g := range roles {
		if err := rules.ValidateGrant(g); err != nil {
			return err
		}
	}
	store, err := openDB(ctx, env)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.SyncConfig(ctx, c); err != nil {
		return err
	}
	id, err := store.CreatePerson(ctx, c.Gincana.ID, strings.TrimSpace(*name), roles)
	if err != nil {
		return err
	}
	code, err := store.CreateInvite(ctx, id, time.Now().Add(*ttl))
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "person %d: %s (%s)\n", id, *name, roles.String())
	fmt.Fprintf(stdout, "invite code (valid %s, single use): %s\n", *ttl, code)
	if u := env(EnvPublicURL); u != "" {
		fmt.Fprintf(stdout, "web:      %s/convite/%s\n", strings.TrimRight(u, "/"), url.PathEscape(code))
	}
	if b := env(EnvBotUsername); b != "" {
		fmt.Fprintf(stdout, "telegram: https://t.me/%s?start=%s\n", strings.TrimPrefix(b, "@"), url.QueryEscape(code))
	}
	return nil
}

func runPeople(ctx context.Context, args []string, env Env, stdout, stderr io.Writer) error {
	fs, cfgPath := newFlags("people", stderr, env)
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
	people, err := store.ListPeople(ctx, c.Gincana.ID)
	if err != nil {
		return err
	}
	for _, p := range people {
		var roles []string
		for _, g := range p.Grants {
			if g.Setor != "" {
				roles = append(roles, g.Role+":"+g.Setor)
			} else {
				roles = append(roles, g.Role)
			}
		}
		sort.Strings(roles)
		tg := "no telegram"
		if p.TelegramUserID != nil {
			tg = "telegram linked"
		}
		fmt.Fprintf(stdout, "%d\t%s\t%s\t%s\n", p.ID, p.Name, strings.Join(roles, ","), tg)
	}
	return nil
}
