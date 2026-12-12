package db_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/linkisgrim/auto-task-sheet/internal/config"
	"github.com/linkisgrim/auto-task-sheet/internal/db"
	"github.com/linkisgrim/auto-task-sheet/internal/db/dbtest"
	"github.com/linkisgrim/auto-task-sheet/internal/source"
)

var ctx = context.Background()

func cfg(t *testing.T) *config.Config {
	t.Helper()
	c, err := config.Load("../../config/liberato-2027.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func store(t *testing.T) (*db.Store, *config.Config) {
	t.Helper()
	s := dbtest.New(t)
	c := cfg(t)
	if err := s.SyncConfig(ctx, c); err != nil {
		t.Fatal(err)
	}
	return s, c
}

var t0 = time.Date(2027, 4, 10, 11, 1, 0, 0, time.UTC)

func listing(id string, n int, title string) source.Listing {
	return source.Listing{
		OrganizerID: id, Number: n, NumberLabel: fmt.Sprintf("%03d", n), Title: title,
		CategoriaID: "d81abdbc46a5f2c4484509cc1e92890d", Link: "https://b/view.php?q=" + id,
		PostedAt: t0.Add(-time.Minute),
	}
}

var art = db.Placement{CategoriaID: "d81abdbc46a5f2c4484509cc1e92890d", Setor: "artistica"}

func TestMigrateIsIdempotent(t *testing.T) {
	s := dbtest.NewEmpty(t)
	first, err := s.Migrate(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) == 0 {
		t.Fatal("expected migrations to apply")
	}
	again, err := s.Migrate(ctx)
	if err != nil || len(again) != 0 {
		t.Fatalf("second run applied %v, err %v", again, err)
	}
}

func TestMigrateRejectsBadFiles(t *testing.T) {
	s := dbtest.NewEmpty(t)
	cases := map[string]fstest.MapFS{
		"bad name":  {"migrations/abc.sql": {Data: []byte("SELECT 1")}},
		"duplicate": {"migrations/0001_a.sql": {Data: []byte("SELECT 1")}, "migrations/0001_b.sql": {Data: []byte("SELECT 1")}},
		"bad sql":   {"migrations/0001_a.sql": {Data: []byte("CREATE TABLEX nope")}},
		"no dir":    {},
	}
	for name, fsys := range cases {
		if _, err := db.MigrateFS(ctx, s, fsys); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	// Non-SQL files are ignored.
	ok := fstest.MapFS{"migrations/README.md": {Data: []byte("x")}, "migrations/0001_a.sql": {Data: []byte("CREATE TABLE x (id int)")}}
	if done, err := db.MigrateFS(ctx, s, ok); err != nil || len(done) != 1 {
		t.Errorf("got %v %v", done, err)
	}
}

func TestOpenErrors(t *testing.T) {
	if _, err := db.Open(ctx, "not a url ::"); err == nil {
		t.Error("bad url should fail")
	}
	if _, err := db.Open(ctx, "postgres://nobody@127.0.0.1:1/x?connect_timeout=1"); err == nil {
		t.Error("unreachable database should fail")
	}
	s, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
}

func TestSyncConfigKeepsLiveCategoriaMapping(t *testing.T) {
	s, c := store(t)
	const caca = "0094e9a3bd9ce1038f9c009b6e31b24b"
	got, err := s.Categoria(ctx, c.Gincana.ID, caca)
	if err != nil || got.Setor != "rua" {
		t.Fatalf("seeded: %+v %v", got, err)
	}
	// Fechamento moves Caças to Diversas/Objetos mid-gincana...
	if err := s.SetCategoriaSetor(ctx, c.Gincana.ID, caca, "diversas", "objetos"); err != nil {
		t.Fatal(err)
	}
	// ...and a redeploy re-syncing the config must not undo it.
	if err := s.SyncConfig(ctx, c); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Categoria(ctx, c.Gincana.ID, caca)
	if got.Setor != "diversas" || got.Subsetor != "objetos" {
		t.Errorf("live mapping overwritten: %+v", got)
	}
	if _, err := s.Categoria(ctx, c.Gincana.ID, "nope"); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("missing categoria: %v", err)
	}
	if err := s.SetCategoriaSetor(ctx, c.Gincana.ID, "nope", "rua", ""); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("remap missing categoria: %v", err)
	}
}

func TestRecordListingLifecycle(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID

	r1, err := s.RecordListing(ctx, g, listing("aa", 20, "NOSSA HISTÓRIA"), art, t0)
	if err != nil || r1.Kind != db.NewTask || r1.Seq != 1 {
		t.Fatalf("first: %+v %v", r1, err)
	}
	// Same posting again: known, same IDs.
	r2, err := s.RecordListing(ctx, g, listing("aa", 20, "NOSSA HISTÓRIA"), art, t0.Add(time.Minute))
	if err != nil || r2.Kind != db.Known || r2.RevisionID != r1.RevisionID {
		t.Fatalf("repeat: %+v %v", r2, err)
	}
	// Same number, new organizer ID: revision 2 of the same task, even if the
	// placement passed in differs (a revision stays where the task is).
	r3, err := s.RecordListing(ctx, g, listing("bb", 20, "NOSSA HISTÓRIA (corrigida)"), db.Placement{Setor: "rua"}, t0.Add(2*time.Minute))
	if err != nil || r3.Kind != db.NewRevision || r3.TaskID != r1.TaskID || r3.Seq != 2 {
		t.Fatalf("revision: %+v %v", r3, err)
	}
	task, err := s.GetTask(ctx, r1.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Title != "NOSSA HISTÓRIA (corrigida)" || task.Revision != 2 || task.Setor != "artistica" || task.SetorName != "Artística" {
		t.Errorf("task after revision: %+v", task)
	}
	if task.Status != config.StatusPendente {
		t.Errorf("status = %s", task.Status)
	}
	if task.CategoriaName != "Artísticas" {
		t.Errorf("categoria name = %q", task.CategoriaName)
	}
	if task.PostedAt == nil {
		t.Error("posted_at lost")
	}

	if _, err := s.RecordListing(ctx, g, source.Listing{OrganizerID: "zz"}, art, t0); err == nil {
		t.Error("a listing without a number must be rejected")
	}
	if _, err := s.GetTask(ctx, 999999); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("missing task: %v", err)
	}
	if db.NewRevision.String() != "new_revision" || db.Known.String() != "known" {
		t.Error("kind strings")
	}
}

func TestRecordListingUnmapped(t *testing.T) {
	s, c := store(t)
	l := listing("cc", 77, "MISTÉRIO")
	l.CategoriaID = ""
	r, err := s.RecordListing(ctx, c.Gincana.ID, l, db.Placement{Setor: "diversas"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	task, _ := s.GetTask(ctx, r.TaskID)
	if task.CategoriaID != "" || task.Setor != "diversas" {
		t.Errorf("unmapped task: %+v", task)
	}
}

func TestRecordListingConcurrent(t *testing.T) {
	s, c := store(t)
	// Two overlapping runs see the same new posting at the same time.
	var wg sync.WaitGroup
	results := make([]db.Recorded, 8)
	errs := make([]error, 8)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = s.RecordListing(ctx, c.Gincana.ID, listing("dd", 5, "CORRIDA"), art, t0)
		}(i)
	}
	wg.Wait()
	newCount := 0
	for i, r := range results {
		if errs[i] != nil {
			t.Fatalf("goroutine %d: %v", i, errs[i])
		}
		if r.Kind == db.NewTask {
			newCount++
		}
	}
	if newCount != 1 {
		t.Errorf("exactly one recorder should see a new task, got %d", newCount)
	}
}

func TestFetchAndParseFlow(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	r, _ := s.RecordListing(ctx, g, listing("ee", 41, "VÍDEO"), art, t0)

	pend, err := s.PendingFetches(ctx, g, 3, 10)
	if err != nil || len(pend) != 1 || pend[0].RevisionID != r.RevisionID || pend[0].Listing.Number != 41 {
		t.Fatalf("pending: %+v %v", pend, err)
	}
	if pend[0].Listing.PostedAt.IsZero() || pend[0].Listing.CategoriaID == "" {
		t.Errorf("pending listing incomplete: %+v", pend[0].Listing)
	}

	// Two failures, then out of attempts with maxAttempts=2.
	for i := 1; i <= 2; i++ {
		n, err := s.RecordFetchFailure(ctx, r.RevisionID, errors.New("timeout"))
		if err != nil || n != i {
			t.Fatalf("failure %d: %d %v", i, n, err)
		}
	}
	if pend, _ := s.PendingFetches(ctx, g, 2, 10); len(pend) != 0 {
		t.Errorf("exhausted revision still pending: %+v", pend)
	}
	if pend, _ := s.PendingFetches(ctx, g, 5, 10); len(pend) != 1 {
		t.Errorf("revision with attempts left should be pending")
	}

	pts := 300
	parsed := source.Parsed{Number: 41, Title: "VÍDEO", Lote: 2, MaxPoints: &pts, Body: "texto"}
	if err := s.RecordParse(ctx, r.RevisionID, parsed, source.ParseOK, "archive/x", t0); err != nil {
		t.Fatal(err)
	}
	task, _ := s.GetTask(ctx, r.TaskID)
	if task.Lote != 2 || task.MaxPoints == nil || *task.MaxPoints != 300 || task.ParseStatus != "ok" {
		t.Errorf("task after parse: %+v", task)
	}
	if task.Parsed == nil || task.Parsed.Body != "texto" {
		t.Errorf("parsed not stored: %+v", task.Parsed)
	}
	if pend, _ := s.PendingFetches(ctx, g, 5, 10); len(pend) != 0 {
		t.Errorf("fetched revision still pending")
	}

	// A failed parse doesn't wipe the task's fields.
	r2, _ := s.RecordListing(ctx, g, listing("ff", 41, "VÍDEO v2"), art, t0)
	if err := s.RecordParse(ctx, r2.RevisionID, source.Parsed{}, source.ParseFailed, "", t0); err != nil {
		t.Fatal(err)
	}
	task, _ = s.GetTask(ctx, r.TaskID)
	if task.Lote != 2 || task.ParseStatus != "failed" {
		t.Errorf("failed parse clobbered fields: %+v", task)
	}

	// Parsing an old revision late doesn't override the current one.
	r3, _ := s.RecordListing(ctx, g, listing("gg", 41, "VÍDEO v3"), art, t0)
	_ = r3
	if err := s.RecordParse(ctx, r2.RevisionID, source.Parsed{Lote: 9}, source.ParseOK, "", t0); err != nil {
		t.Fatal(err)
	}
	task, _ = s.GetTask(ctx, r.TaskID)
	if task.Lote != 2 {
		t.Errorf("stale revision changed lote to %d", task.Lote)
	}
}

func TestLocking(t *testing.T) {
	s := dbtest.New(t)
	unlock, ok, err := s.TryLock(ctx, "poll:g")
	if err != nil || !ok {
		t.Fatalf("first lock: %v %v", ok, err)
	}
	_, ok2, err := s.TryLock(ctx, "poll:g")
	if err != nil || ok2 {
		t.Fatalf("second lock should fail: %v %v", ok2, err)
	}
	unlockOther, ok3, _ := s.TryLock(ctx, "poll:other")
	if !ok3 {
		t.Fatal("a different key must not conflict")
	}
	unlockOther()
	unlock()
	unlock4, ok4, _ := s.TryLock(ctx, "poll:g")
	if !ok4 {
		t.Fatal("lock not released")
	}
	unlock4()
}

func TestOutbox(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	r, _ := s.RecordListing(ctx, g, listing("hh", 3, "T"), art, t0)
	tid := r.TaskID
	items := []db.OutboxItem{
		{GincanaID: g, Channel: "telegram", Target: "-100", Kind: "new_task", TaskID: &tid, Payload: json.RawMessage(`{"text":"a"}`), DedupKey: "k1"},
		{GincanaID: g, Channel: "telegram", Target: "-200", Kind: "new_task", TaskID: &tid, Payload: json.RawMessage(`{"text":"b"}`), DedupKey: "k2"},
	}
	n, err := s.Enqueue(ctx, items, t0)
	if err != nil || n != 2 {
		t.Fatalf("enqueue: %d %v", n, err)
	}
	if n, _ := s.Enqueue(ctx, items, t0); n != 0 {
		t.Errorf("re-enqueue should be a no-op, inserted %d", n)
	}

	claimed, err := s.ClaimDue(ctx, t0, time.Minute, 10)
	if err != nil || len(claimed) != 2 || claimed[0].DedupKey != "k1" || claimed[0].Attempts != 1 {
		t.Fatalf("claim: %+v %v", claimed, err)
	}
	// Leased: a second dispatcher sees nothing until the lease ends.
	if again, _ := s.ClaimDue(ctx, t0.Add(30*time.Second), time.Minute, 10); len(again) != 0 {
		t.Errorf("leased rows claimed twice: %+v", again)
	}

	if err := s.MarkSent(ctx, claimed[0].ID, "555", t0); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkRetry(ctx, claimed[1].ID, errors.New("429"), t0.Add(10*time.Second)); err != nil {
		t.Fatal(err)
	}
	retry, _ := s.ClaimDue(ctx, t0.Add(11*time.Second), time.Minute, 10)
	if len(retry) != 1 || retry[0].ID != claimed[1].ID || retry[0].Attempts != 2 {
		t.Fatalf("retry claim: %+v", retry)
	}
	if err := s.MarkDead(ctx, retry[0].ID, errors.New("chat not found")); err != nil {
		t.Fatal(err)
	}
	if none, _ := s.ClaimDue(ctx, t0.Add(time.Hour), time.Minute, 10); len(none) != 0 {
		t.Errorf("sent/dead rows claimed: %+v", none)
	}

	id, err := s.SentExternalID(ctx, tid, "telegram", "-100", "new_task")
	if err != nil || id != "555" {
		t.Errorf("external id: %q %v", id, err)
	}
	if _, err := s.SentExternalID(ctx, tid, "telegram", "-200", "new_task"); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("dead message has no external id: %v", err)
	}

	stats, err := s.OutboxStats(ctx, g)
	if err != nil || stats["sent"] != 1 || stats["dead"] != 1 {
		t.Errorf("stats: %v %v", stats, err)
	}
}

func TestScrapeRuns(t *testing.T) {
	s, c := store(t)
	g := c.Gincana.ID
	if _, err := s.LastScrapeRun(ctx, g); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("no runs yet: %v", err)
	}
	for i, n := range []int{10, 12} {
		if err := s.RecordScrapeRun(ctx, db.ScrapeRun{GincanaID: g, StartedAt: t0.Add(time.Duration(i) * time.Minute), FinishedAt: t0, Listings: n, OK: true}); err != nil {
			t.Fatal(err)
		}
	}
	last, err := s.LastScrapeRun(ctx, g)
	if err != nil || last.Listings != 12 || last.Errors == nil {
		t.Errorf("last: %+v %v", last, err)
	}
}
