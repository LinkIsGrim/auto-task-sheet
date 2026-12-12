package db

import (
	"context"
	"io/fs"
)

// MigrateFS lets tests run arbitrary migration sets.
func MigrateFS(ctx context.Context, s *Store, fsys fs.FS) ([]string, error) {
	return s.migrate(ctx, fsys)
}
