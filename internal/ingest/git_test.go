package ingest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectGitRevisionLooseAndPackedRefs(t *testing.T) {
	if got := DetectGitRevision(t.TempDir()); got != "" {
		t.Fatalf("expected empty revision for non-git dir, got %q", got)
	}

	looseRepo := t.TempDir()
	wantSHA := strings.Repeat("ab", 20)
	if err := os.MkdirAll(filepath.Join(looseRepo, ".git", "refs", "heads"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(looseRepo, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(looseRepo, ".git", "refs", "heads", "main"), []byte(strings.ToUpper(wantSHA)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DetectGitRevision(looseRepo); got != wantSHA {
		t.Fatalf("loose ref DetectGitRevision = %q, want %q", got, wantSHA)
	}

	packedRepo := t.TempDir()
	packedSHA := strings.Repeat("cd", 20)
	if err := os.MkdirAll(filepath.Join(packedRepo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packedRepo, ".git", "HEAD"), []byte("ref: refs/heads/release\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packedRepo, ".git", "packed-refs"), []byte("# pack-refs\n"+packedSHA+" refs/heads/release\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DetectGitRevision(packedRepo); got != packedSHA {
		t.Fatalf("packed-refs DetectGitRevision = %q, want %q", got, packedSHA)
	}

	traversal := t.TempDir()
	if err := os.MkdirAll(filepath.Join(traversal, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(traversal, ".git", "HEAD"), []byte("ref: ../../outside\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := DetectGitRevision(traversal); got != "" {
		t.Fatalf("ref with .. must be rejected, got %q", got)
	}
}
