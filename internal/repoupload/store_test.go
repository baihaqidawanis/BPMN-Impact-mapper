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

// tree maps every extracted file (slash path) to its content.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		data, err := os.ReadFile(p)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func commit(t *testing.T, store Store, parts ...[3]string) (Upload, error) {
	t.Helper()
	w, err := store.NewWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for _, p := range parts {
		if err := w.Add(strings.NewReader(p[0]), p[1], p[2]); err != nil {
			return Upload{}, err
		}
	}
	return w.Commit(context.Background())
}

// A frontend and a backend repository uploaded as one workspace give the
// tree of one repository holding both folders, whatever the upload order.
func TestWorkspaceOfSeparateRepositoriesMatchesOneRepository(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef01234567"
	fullstack := makeZip(t, "",
		entry{name: "shop-main/frontend/app.tsx", body: "export const app = 1"},
		entry{name: "shop-main/backend/main.go", body: "package main"},
		entry{name: "shop-main/backend/go.mod", body: "module shop"},
	)
	frontend := string(makeZip(t, "", entry{name: "shop-fe-main/app.tsx", body: "export const app = 1"}))
	backend := string(makeZip(t, sha,
		entry{name: "shop-be-main/main.go", body: "package main"},
		entry{name: "shop-be-main/go.mod", body: "module shop"},
	))
	store := Store{Root: t.TempDir()}
	one, err := store.Save(context.Background(), bytes.NewReader(fullstack), "shop-main.zip")
	if err != nil {
		t.Fatal(err)
	}
	if one.Parts != nil || one.ID != one.SHA256[:16] {
		t.Fatalf("a single root archive keeps the archive identity: %+v", one)
	}
	split, err := commit(t, store, [3]string{frontend, "shop-fe-main.zip", "frontend"}, [3]string{backend, "shop-be-main.zip", "backend/"})
	if err != nil {
		t.Fatal(err)
	}
	want, got := tree(t, one.Path), tree(t, split.Path)
	if len(got) != 3 || len(want) != len(got) {
		t.Fatalf("trees differ:\n one   %v\n split %v", want, got)
	}
	for file, body := range want {
		if got[file] != body {
			t.Fatalf("%s differs: %q vs %q", file, body, got[file])
		}
	}
	if split.Name != "shop-be-main + shop-fe-main" || split.Files != 3 || len(split.Parts) != 2 ||
		split.Parts[0].Folder != "backend" || split.Parts[1].Folder != "frontend" ||
		split.Revision != "backend@"+sha+", frontend@unspecified" {
		t.Fatalf("unexpected workspace: %+v", split)
	}
	other := Store{Root: t.TempDir()}
	reversed, err := commit(t, other, [3]string{backend, "b.zip", "backend"}, [3]string{frontend, "f.zip", "frontend"})
	if err != nil || reversed.ID != split.ID {
		t.Fatalf("upload order must not change the snapshot: %+v %v", reversed, err)
	}
	again, err := commit(t, store, [3]string{backend, "b.zip", "backend"}, [3]string{frontend, "f.zip", "frontend"})
	if err != nil || again.ID != split.ID || again.Path != split.Path {
		t.Fatalf("the same workspace must reuse its snapshot: %+v %v", again, err)
	}
	moved, err := commit(t, store, [3]string{backend, "b.zip", "server"}, [3]string{frontend, "f.zip", "frontend"})
	if err != nil || moved.ID == split.ID {
		t.Fatalf("other folders are another snapshot: %+v %v", moved, err)
	}
	if list, _ := store.List(); len(list) != 3 {
		t.Fatalf("list = %+v", list)
	}
}

func TestWorkspaceRejectsAmbiguousFolders(t *testing.T) {
	a := string(makeZip(t, "", entry{name: "a.go", body: "package a"}))
	b := string(makeZip(t, "", entry{name: "b.go", body: "package b"}))
	for name, folders := range map[string][2]string{
		"root among several": {"", "backend"},
		"same folder":        {"backend", "backend"},
		"case only":          {"Frontend", "frontend"},
		"nested":             {"apps", "apps/web"},
		"parent":             {"../x", "backend"},
		"drive":              {"C:/x", "backend"},
		"dot segment":        {"a/./b", "backend"},
		"space":              {"my app", "backend"},
	} {
		store := Store{Root: t.TempDir()}
		if _, err := commit(t, store, [3]string{a, "a.zip", folders[0]}, [3]string{b, "b.zip", folders[1]}); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("%s: expected an invalid archive error, got %v", name, err)
		}
		if entries, _ := os.ReadDir(store.Root); len(entries) != 0 {
			t.Fatalf("%s: rejected workspace must leave nothing behind: %v", name, entries)
		}
	}
	if up, err := commit(t, Store{Root: t.TempDir()}, [3]string{a, "a.zip", "apps/web"}); err != nil || len(up.Parts) != 1 || up.Parts[0].Folder != "apps/web" {
		t.Fatalf("one archive may go into a nested folder: %+v %v", up, err)
	}
}

func TestWorkspaceLimitsCoverAllArchives(t *testing.T) {
	a := string(makeZip(t, "", entry{name: "a.go", body: "package a"}, entry{name: "a2.go", body: "package a"}))
	b := string(makeZip(t, "", entry{name: "b.go", body: "package b"}))
	if _, err := commit(t, Store{Root: t.TempDir(), Limits: Limits{Files: 2}}, [3]string{a, "a.zip", "x"}, [3]string{b, "b.zip", "y"}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("the file limit counts every archive, got %v", err)
	}
	limit := Limits{ArchiveBytes: int64(len(a) + len(b) - 1)}
	if _, err := commit(t, Store{Root: t.TempDir(), Limits: limit}, [3]string{a, "a.zip", "x"}, [3]string{b, "b.zip", "y"}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("the archive byte limit counts every archive, got %v", err)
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
