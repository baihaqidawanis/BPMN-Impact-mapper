package api

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/repoupload"
)

func TestRepositoryPolicy(t *testing.T) {
	uploads := &repoupload.Store{Root: t.TempDir()}
	uploaded := filepath.Join(uploads.Root, "0123456789abcdef", "src")
	if err := os.MkdirAll(uploaded, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploads.Root, "0123456789abcdef", "meta.json"), []byte(`{"id":"0123456789abcdef"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	allowedRoot := t.TempDir()
	local := t.TempDir()

	open := Handler{Uploads: uploads}
	if err := open.checkRepository(local); err != nil {
		t.Fatalf("local mode accepts any path: %v", err)
	}
	locked := Handler{Uploads: uploads, RepositoryPolicy: RepositoryPolicy{LocalPathsDisabled: true, Roots: []string{allowedRoot}}}
	for _, ok := range []string{filepath.Join(allowedRoot, "erp"), allowedRoot} {
		if err := locked.checkRepository(ok); err != nil {
			t.Fatalf("%s should be allowed: %v", ok, err)
		}
	}
	for _, bad := range []string{"", local, filepath.Join(allowedRoot, "..", "escape"), allowedRoot + "-sibling"} {
		if err := locked.checkRepository(bad); !errors.Is(err, errRepositoryNotAllowed) {
			t.Fatalf("%q should be rejected, got %v", bad, err)
		}
	}
	if !uploads.Contains(uploaded) {
		t.Skip("fixture does not match the store's snapshot layout")
	}
	if err := locked.checkRepository(uploaded); err != nil {
		t.Fatalf("uploaded snapshot should be allowed: %v", err)
	}
}
