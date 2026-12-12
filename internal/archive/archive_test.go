package archive

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDirPut(t *testing.T) {
	root := t.TempDir()
	d := Dir{Root: root}
	key := RevisionPrefix("liberato-2027", 20, 2, "abc123") + "/page.html"
	if err := d.Put(context.Background(), key, []byte("<html>"), "text/html"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "archive/liberato-2027/020/r2-abc123/page.html"))
	if err != nil || string(b) != "<html>" {
		t.Fatalf("read back: %q %v", b, err)
	}
	// Overwrite is atomic and leaves no temp files behind.
	if err := d.Put(context.Background(), key, []byte("v2"), ""); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "archive/liberato-2027/020/r2-abc123"))
	if len(entries) != 1 {
		t.Errorf("leftover files: %v", entries)
	}
}

func TestDirPutErrors(t *testing.T) {
	d := Dir{Root: t.TempDir()}
	for _, key := range []string{"", "/abs", "a/../../etc/passwd", "a//b", "a/./b", `a\b`} {
		if err := d.Put(context.Background(), key, nil, ""); err == nil {
			t.Errorf("key %q should be rejected", key)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := d.Put(ctx, "a/b", nil, ""); err == nil {
		t.Error("cancelled context")
	}
	// Root is a file: directories can't be created.
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, nil, 0o644)
	if err := (Dir{Root: f}).Put(context.Background(), "a/b", nil, ""); err == nil {
		t.Error("expected mkdir error")
	}
}

func TestNames(t *testing.T) {
	if got := RevisionPrefix("g/../x", 7, 1, "id?/"); got != "archive/g_.._x/007/r1-id__" {
		t.Errorf("prefix not sanitized: %q", got)
	}
	tests := []struct {
		ct, url, want string
	}{
		{"image/jpeg", "x", "images/01.jpg"},
		{"image/png; charset=binary", "x", "images/01.png"},
		{"image/gif", "x", "images/01.gif"},
		{"image/webp", "x", "images/01.webp"},
		{"", "https://b/img/lugar.JPEG?v=2", "images/01.jpeg"},
		{"application/octet-stream", "https://b/img/noext", "images/01.bin"},
		{"", "https://b/x.verylongext", "images/01.bin"},
	}
	for _, tt := range tests {
		if got := ImageName(0, tt.ct, tt.url); got != tt.want {
			t.Errorf("ImageName(%q, %q) = %q, want %q", tt.ct, tt.url, got, tt.want)
		}
	}
	if ErrNoArchive.Error() == "" {
		t.Error("error text")
	}
}
