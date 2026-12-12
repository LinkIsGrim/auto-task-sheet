// Package poll is one scheduled poller run: discover tasks, record them,
// fetch and parse new ones, archive them, notify, and report health.
// See docs/design.md §7.2 and §8.
package poll

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/archive"
	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/heartbeat"
	"github.com/linkisgrim/auto-task-sheet/internal/notify"
	"github.com/linkisgrim/auto-task-sheet/internal/source"
)

// Defaults for zero-valued Poller fields.
const (
	DefaultMaxFetchAttempts = 5
	DefaultFetchTimeout     = 45 * time.Second
	// AnomalyMinListings: a list that drops from at least this many tasks to
	// zero is suspicious (layout change, wrong gincana hash, site down).
	AnomalyMinListings = 3
)

// Poller runs one scheduled execution.
type Poller struct {
	Cfg        *config.Config
	Store      *db.Store
	Source     source.Source
	Archive    archive.Store
	Dispatcher *notify.Dispatcher // nil: leave the outbox for /tick
	Heartbeat  *heartbeat.Pinger
	Log        *slog.Logger
	Now        func() time.Time
	Sleep      func(ctx context.Context, d time.Duration) error
	// Channel is the notification channel for chats (telegram, or log for dry runs).
	Channel string

	MaxFetchAttempts int
	FetchTimeout     time.Duration
}

// Summary describes a run.
type Summary struct {
	Skipped     bool // another run held the lock
	Listings    int  // largest list seen during the burst
	NewTasks    int
	Revisions   int
	Fetched     int
	FetchFailed int
	Errors      []string
	Failed      bool // the run didn't do its job (couldn't read the list, database errors)
	Drain       notify.DrainStats
}

// SleepContext sleeps for d or until ctx is done.
func SleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run executes one poller run. It returns an error only when it couldn't run
// at all; problems during the run are in the summary, alerted and reported
// to the heartbeat.
func (p *Poller) Run(ctx context.Context) (Summary, error) {
	var sum Summary
	g := p.Cfg.Gincana.ID
	unlock, ok, err := p.Store.TryLock(ctx, "poll:"+g)
	if err != nil {
		p.Heartbeat.Failure(ctx, "lock: "+err.Error())
		return sum, fmt.Errorf("lock: %w", err)
	}
	if !ok {
		p.Log.Info("another run is in progress; skipping")
		sum.Skipped = true
		return sum, nil
	}
	defer unlock()

	start := p.Now()
	if err := p.Store.SyncConfig(ctx, p.Cfg); err != nil {
		p.Heartbeat.Failure(ctx, "sync config: "+err.Error())
		return sum, fmt.Errorf("sync config: %w", err)
	}
	prev, prevErr := p.Store.LastScrapeRun(ctx, g)

	listFailures := 0
	for i, off := range p.Cfg.Schedule.Burst {
		if wait := start.Add(off.D()).Sub(p.Now()); wait > 0 {
			if err := p.Sleep(ctx, wait); err != nil {
				sum.Errors = append(sum.Errors, "interrupted: "+err.Error())
				break
			}
		}
		if !p.scrapeOnce(ctx, &sum) {
			listFailures++
		}
		p.Log.Debug("burst step done", "step", i)
	}
	if listFailures == len(p.Cfg.Schedule.Burst) {
		sum.Failed = true
	}

	if prevErr == nil && prev.Listings >= AnomalyMinListings && sum.Listings == 0 && !sum.Failed {
		p.alert(ctx, "empty:"+start.UTC().Format("2006-01-02T15:04"), "Lista de tarefas vazia",
			fmt.Sprintf("a última leitura tinha %d tarefas, agora nenhuma", prev.Listings),
			"o site mudou, o gincana_hash está errado ou a lista foi limpa")
	}

	if p.Dispatcher != nil {
		st, err := p.Dispatcher.Drain(ctx)
		sum.Drain = st
		if err != nil {
			sum.Errors = append(sum.Errors, "drain: "+err.Error())
		}
	}

	run := db.ScrapeRun{GincanaID: g, StartedAt: start, FinishedAt: p.Now(), Listings: sum.Listings, NewTasks: sum.NewTasks,
		Revisions: sum.Revisions, Fetched: sum.Fetched, Errors: sum.Errors, OK: !sum.Failed}
	if err := p.Store.RecordScrapeRun(ctx, run); err != nil {
		sum.Errors = append(sum.Errors, "record run: "+err.Error())
		sum.Failed = true
	}

	if sum.Failed {
		if err := p.Heartbeat.Failure(ctx, strings.Join(sum.Errors, "\n")); err != nil {
			p.Log.Warn("heartbeat", "err", err)
		}
	} else if err := p.Heartbeat.Success(ctx); err != nil {
		p.Log.Warn("heartbeat", "err", err)
	}
	p.Log.Info("run done", "listings", sum.Listings, "new", sum.NewTasks, "revisions", sum.Revisions, "fetched", sum.Fetched,
		"fetch_failed", sum.FetchFailed, "sent", sum.Drain.Sent, "errors", len(sum.Errors), "failed", sum.Failed)
	return sum, nil
}

// scrapeOnce lists, records and processes pending fetches. It returns false
// if the list couldn't be read at all.
func (p *Poller) scrapeOnce(ctx context.Context, sum *Summary) bool {
	g := p.Cfg.Gincana.ID
	listings, err := p.Source.List(ctx)
	if err != nil {
		sum.Errors = append(sum.Errors, "list: "+err.Error())
		p.Log.Warn("list", "err", err, "listings", len(listings))
	}
	sum.Listings = max(sum.Listings, len(listings))
	listed := err == nil || len(listings) > 0

	for _, l := range listings {
		place := p.placement(ctx, l)
		rec, err := p.Store.RecordListing(ctx, g, l, place, p.Now())
		if err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("record %s: %v", l.OrganizerID, err))
			sum.Failed = sum.Failed || !isListingError(l)
			continue
		}
		switch rec.Kind {
		case db.NewTask:
			sum.NewTasks++
		case db.NewRevision:
			sum.Revisions++
		default:
			continue
		}
		delay := time.Duration(0)
		if !l.PostedAt.IsZero() {
			delay = p.Now().Sub(l.PostedAt)
		}
		p.Log.Info("discovered", "number", l.Number, "kind", rec.Kind.String(), "organizer_id", l.OrganizerID,
			"categoria", l.CategoriaID, "setor", place.Setor, "discovery_delay", delay.String())
		if l.CategoriaID == "" {
			p.alert(ctx, fmt.Sprintf("unmapped:%d", rec.RevisionID), "Categoria não mapeada",
				fmt.Sprintf("Tarefa %s — %s", l.NumberLabel, l.Title),
				fmt.Sprintf("a tarefa só aparece em \"todos\"; foi para o setor %s", place.Setor),
				"adicione a categoria na configuração ou remapeie no painel")
		}
	}
	p.processPending(ctx, sum)
	return listed
}

// isListingError reports listing problems that are the organizadora's data,
// not our failure (e.g. a row without a number).
func isListingError(l source.Listing) bool { return l.Number <= 0 }

// placement decides where a new task goes, using the live categoria mapping
// in the database (Fechamento may have changed it), then the config fallback.
func (p *Poller) placement(ctx context.Context, l source.Listing) db.Placement {
	if l.CategoriaID != "" {
		if c, err := p.Store.Categoria(ctx, p.Cfg.Gincana.ID, l.CategoriaID); err == nil {
			return db.Placement{CategoriaID: c.ID, Setor: c.Setor, Subsetor: c.Subsetor}
		}
	}
	return db.Placement{Setor: p.Cfg.Source.FallbackSetor}
}

func (p *Poller) processPending(ctx context.Context, sum *Summary) {
	maxAttempts := p.MaxFetchAttempts
	if maxAttempts == 0 {
		maxAttempts = DefaultMaxFetchAttempts
	}
	pending, err := p.Store.PendingFetches(ctx, p.Cfg.Gincana.ID, maxAttempts, 100)
	if err != nil {
		sum.Errors = append(sum.Errors, "pending fetches: "+err.Error())
		sum.Failed = true
		return
	}
	for _, pf := range pending {
		if ctx.Err() != nil {
			return
		}
		p.processOne(ctx, pf, maxAttempts, sum)
	}
}

func (p *Poller) processOne(ctx context.Context, pf db.PendingFetch, maxAttempts int, sum *Summary) {
	log := p.Log.With("number", pf.Listing.Number, "revision", pf.Seq)
	timeout := p.FetchTimeout
	if timeout == 0 {
		timeout = DefaultFetchTimeout
	}
	fctx, cancel := context.WithTimeout(ctx, timeout)
	raw, err := p.Source.Fetch(fctx, pf.Listing)
	cancel()

	firstAttempt := pf.Attempts == 0
	if err != nil {
		sum.FetchFailed++
		attempts, ferr := p.Store.RecordFetchFailure(ctx, pf.RevisionID, err)
		if ferr != nil {
			sum.Errors = append(sum.Errors, "record fetch failure: "+ferr.Error())
		}
		log.Warn("fetch failed", "err", err, "attempts", attempts)
		if firstAttempt {
			// Degrade, don't go quiet: tell people now, with the link.
			p.notifyTask(ctx, pf, notify.KindUnreadable, "task")
		}
		if attempts >= maxAttempts {
			p.alert(ctx, fmt.Sprintf("fetch:%d", pf.RevisionID), "Não consegui baixar uma tarefa",
				fmt.Sprintf("Tarefa %s — %s", pf.Listing.NumberLabel, pf.Listing.Title),
				fmt.Sprintf("%d tentativas; último erro: %v", attempts, err), pf.Listing.Link)
		}
		return
	}

	parsed, status := p.Source.Parse(raw)
	prefix := archive.RevisionPrefix(p.Cfg.Gincana.ID, pf.Listing.Number, pf.Seq, pf.Listing.OrganizerID)
	p.archiveRaw(ctx, prefix, raw, parsed, status, sum)

	if err := p.Store.RecordParse(ctx, pf.RevisionID, parsed, status, prefix, p.Now()); err != nil {
		sum.Errors = append(sum.Errors, "record parse: "+err.Error())
		sum.Failed = true
		return
	}
	sum.Fetched++

	switch {
	case status == source.ParseFailed && firstAttempt:
		p.notifyTask(ctx, pf, notify.KindUnreadable, "task")
	case status == source.ParseFailed:
		// The unreadable message already went out on the first attempt.
	case !firstAttempt:
		p.notifyTask(ctx, pf, notify.KindDetails, "details")
	case pf.Seq == 1:
		p.notifyTask(ctx, pf, notify.KindNew, "task")
	default:
		p.notifyTask(ctx, pf, notify.KindRevision, "task")
	}
	if status != source.ParseOK {
		p.alert(ctx, fmt.Sprintf("parse:%d", pf.RevisionID), "Leitura incompleta de tarefa",
			append([]string{fmt.Sprintf("Tarefa %s — %s (%s)", pf.Listing.NumberLabel, pf.Listing.Title, status)}, parsed.Problems...)...)
	}
	if len(raw.ImageErrors) > 0 {
		log.Warn("some images failed", "errors", raw.ImageErrors)
	}
}

func (p *Poller) archiveRaw(ctx context.Context, prefix string, raw source.Raw, parsed source.Parsed, status source.ParseStatus, sum *Summary) {
	put := func(name string, data []byte, ct string) {
		if err := p.Archive.Put(ctx, path.Join(prefix, name), data, ct); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("archive %s/%s: %v", prefix, name, err))
		}
	}
	put("page.html", raw.Body, "text/html; charset=utf-8")
	for i, img := range raw.Images {
		put(archive.ImageName(i, img.ContentType, img.URL), img.Data, img.ContentType)
	}
	meta, _ := json.MarshalIndent(struct {
		Listing     source.Listing
		Status      source.ParseStatus
		Parsed      source.Parsed
		ImageErrors []string
	}{raw.Listing, status, parsed, raw.ImageErrors}, "", "  ")
	put("parsed.json", meta, "application/json")
}

// notifyTask enqueues a task message to the task's setor chat and to
// Fechamento. Dedup keys make it safe to call again for the same revision.
func (p *Poller) notifyTask(ctx context.Context, pf db.PendingFetch, kind notify.TaskMessageKind, keyKind string) {
	t, err := p.Store.GetTask(ctx, pf.TaskID)
	if err != nil {
		p.Log.Error("load task for notification", "task", pf.TaskID, "err", err)
		return
	}
	t.Subsetor = p.Cfg.SubsetorName(t.Setor, t.Subsetor)
	text := notify.TaskMessage(t, kind, p.Cfg.Location)
	payload, _ := json.Marshal(notify.Message{Text: text, ReplyToTask: kind != notify.KindNew})
	var items []db.OutboxItem
	for _, target := range p.targets(t) {
		tid := t.ID
		items = append(items, db.OutboxItem{
			GincanaID: p.Cfg.Gincana.ID, Channel: p.Channel, Target: target, Kind: notify.OutboxTask, TaskID: &tid,
			Payload: payload, DedupKey: fmt.Sprintf("%s:%d:%s:%s", keyKind, pf.RevisionID, p.Channel, target),
		})
	}
	if len(items) == 0 {
		p.Log.Warn("no chat configured for task", "setor", t.Setor)
		return
	}
	if _, err := p.Store.Enqueue(ctx, items, p.Now()); err != nil {
		p.Log.Error("enqueue task notification", "err", err)
	}
}

// targets are the chats that hear about a task: its setor and Fechamento.
func (p *Poller) targets(t db.Task) []string {
	var out []string
	for _, chat := range []int64{t.SetorChat, p.Cfg.Telegram.FechamentoChat} {
		if chat == 0 {
			continue
		}
		s := strconv.FormatInt(chat, 10)
		if len(out) == 0 || out[0] != s {
			out = append(out, s)
		}
	}
	return out
}

func (p *Poller) alert(ctx context.Context, key, title string, lines ...string) {
	if p.Cfg.Telegram.AdminChat == 0 {
		p.Log.Warn("alert (no admin chat configured)", "title", title, "lines", lines)
		return
	}
	target := strconv.FormatInt(p.Cfg.Telegram.AdminChat, 10)
	if _, err := notify.EnqueueAlert(ctx, p.Store, p.Cfg.Gincana.ID, p.Channel, target, key, notify.AlertMessage(title, lines...), p.Now()); err != nil {
		p.Log.Error("enqueue alert", "err", err)
	}
}
