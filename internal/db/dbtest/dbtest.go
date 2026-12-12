// Package dbtest gives tests an isolated, migrated database.
//
// Tests need ATS_TEST_DATABASE_URL pointing at a Postgres they may create
// schemas in, e.g. postgres://ats:ats@localhost:55432/ats. Each call gets
// its own schema, dropped when the test ends, so tests can run in parallel.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	neturl "net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/linkisgrim/auto-task-sheet/internal/db"
)

// EnvVar names the test database URL.
const EnvVar = "ATS_TEST_DATABASE_URL"

// URL returns the test database URL, skipping the test if it isn't set.
func URL(t testing.TB) string {
	t.Helper()
	u := os.Getenv(EnvVar)
	if u == "" {
		t.Skipf("%s not set; skipping database test", EnvVar)
	}
	return u
}

// New returns a store on a fresh schema with all migrations applied.
func New(t testing.TB) *db.Store {
	t.Helper()
	s := NewEmpty(t)
	if _, err := s.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return s
}

// SchemaURL creates a fresh, empty schema and returns a database URL that
// uses it, for code that opens its own connections.
func SchemaURL(t testing.TB) string {
	t.Helper()
	schema := newSchema(t)
	u, err := neturl.Parse(URL(t))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

// NewEmpty returns a store on a fresh, empty schema.
func NewEmpty(t testing.TB) *db.Store {
	t.Helper()
	schema := newSchema(t)
	cfg, err := pgxpool.ParseConfig(URL(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	s, err := db.OpenConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

func newSchema(t testing.TB) string {
	t.Helper()
	ctx := context.Background()
	url := URL(t)

	b := make([]byte, 6)
	rand.Read(b)
	schema := "t_" + hex.EncodeToString(b)

	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		c, err := pgx.Connect(context.Background(), url)
		if err != nil {
			return
		}
		defer c.Close(context.Background())
		c.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	})
	return schema
}
