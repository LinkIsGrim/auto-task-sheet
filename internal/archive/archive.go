// Package archive stores raw task pages, images and parsed data. Written
// once, never modified: this is the record of what the organizadora posted.
package archive

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Store writes archive objects.
type Store interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
}

// Dir is a Store on the local filesystem (development, laptop fallback).
type Dir struct {
	Root string
}

// Put writes data under Root/key, creating directories as needed. Writing is
// atomic: a crash never leaves a half-written file.
func (d Dir) Put(ctx context.Context, key string, data []byte, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidKey(key); err != nil {
		return err
	}
	full := filepath.Join(d.Root, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), full)
}

// ValidKey rejects keys that could escape the archive root.
func ValidKey(key string) error {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return fmt.Errorf("invalid archive key %q", key)
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("invalid archive key %q", key)
		}
	}
	return nil
}

// RevisionPrefix is where one revision of a task is archived.
func RevisionPrefix(gincanaID string, number, seq int, organizerID string) string {
	return path.Join("archive", safe(gincanaID), fmt.Sprintf("%03d", number), fmt.Sprintf("r%d-%s", seq, safe(organizerID)))
}

// ImageName returns a file name for the i-th image of a task.
func ImageName(i int, contentType, url string) string {
	ext := ""
	if mt, _, err := mime.ParseMediaType(contentType); err == nil {
		switch mt {
		case "image/jpeg":
			ext = ".jpg"
		case "image/png":
			ext = ".png"
		case "image/gif":
			ext = ".gif"
		case "image/webp":
			ext = ".webp"
		}
	}
	if ext == "" {
		if e := strings.ToLower(path.Ext(strings.SplitN(url, "?", 2)[0])); len(e) <= 5 && e != "" {
			ext = e
		} else {
			ext = ".bin"
		}
	}
	return fmt.Sprintf("images/%02d%s", i+1, safe(ext))
}

func safe(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		}
		return '_'
	}, s)
}

// ErrNoArchive is returned by a Store that isn't configured.
var ErrNoArchive = errors.New("archive not configured")
