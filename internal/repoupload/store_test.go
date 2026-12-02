package repoupload

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type entry struct {
	name, body string
	mode       os.FileMode
}

func makeZip(t *testing.T, comment string, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(e.body))
	}
	if comment != "" {
		_ = w.SetComment(comment)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSaveStripsTopDirReadsCommitAndDeduplicates(t *testing.T) {
	store := Store{Root: t.TempDir()}
	sha := "0123456789abcdef0123456789abcdef01234567"
	data := makeZip(t, sha,
		entry{name: "Simple-ERP-main/"},
		entry{name: "Simple-ERP-main/backend/main.go", body: "package main"},
		entry{name: "Simple-ERP-main/backend/migrations/000001_init.up.sql", body: "CREATE TABLE a (id int);"},
		entry{name: "Simple-ERP-main/link", body: "/etc/passwd", mode: os.ModeSymlink | 0o777},
	)
	up, err := store.Save(context.Background(), bytes.NewReader(data), "Simple-ERP-main.zip")
	if err != nil {
		t.Fatal(err)
	}
	if up.Name != "Simple-ERP-main" || up.Revision != sha || up.Files != 2 {
		t.Fatalf("unexpected upload: %+v", up)
	}
	if _, err := os.Stat(filepath.Join(up.Path, "backend", "main.go")); err != nil {
		t.Fatalf("top-level folder must be stripped: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(up.Path, "link")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("symlinks must never be materialised")
	}
	again, err := store.Save(context.Background(), bytes.NewReader(data), "copy.zip")
	if err != nil || again.ID != up.ID || again.Path != up.Path {
		t.Fatalf("same archive must reuse the snapshot: %+v %v", again, err)
	}
	if store.RevisionFor(up.Path) != sha || !store.Contains(up.Path) || store.Contains(t.TempDir()) {
		t.Fatal("revision lookup / containment broken")
	}
	list, _ := store.List()
	if len(list) != 1 {
		t.Fatalf("list = %+v", list)
	}
}

func TestSaveRejectsUnsafeAndOversizedArchives(t *testing.T) {
	for name, data := range map[string][]byte{
		"zip-slip":    makeZip(t, "", entry{name: "../evil.go", body: "x"}),
		"nested-slip": makeZip(t, "", entry{name: "a/../../evil.go", body: "x"}),
		"absolute":    makeZip(t, "", entry{name: "/etc/evil", body: "x"}),
		"drive":       makeZip(t, "", entry{name: "C:/evil", body: "x"}),
		"empty":       makeZip(t, ""),
		"not-zip":     []byte("plain text"),
	} {
		store := Store{Root: t.TempDir()}
		if _, err := store.Save(context.Background(), bytes.NewReader(data), name+".zip"); err == nil {
			t.Fatalf("%s: expected rejection", name)
		}
		entries, _ := os.ReadDir(store.Root)
		if len(entries) != 0 {
			t.Fatalf("%s: failed upload must leave nothing behind: %v", name, entries)
		}
	}
	bomb := makeZip(t, "", entry{name: "big.txt", body: strings.Repeat("0", 4096)})
	store := Store{Root: t.TempDir(), Limits: Limits{FileBytes: 1024}}
	if _, err := store.Save(context.Background(), bytes.NewReader(bomb), "bomb.zip"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized entry must be rejected, got %v", err)
	}
	tooBig := Store{Root: t.TempDir(), Limits: Limits{ArchiveBytes: 10}}
	if _, err := tooBig.Save(context.Background(), bytes.NewReader(bomb), "x.zip"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized archive must be rejected, got %v", err)
	}
}
