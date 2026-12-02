package ingest

import (
	"os"
	"path/filepath"
	"strings"
)

// DetectGitRevision resolves the 40-character commit SHA of repoRoot by reading
// .git/HEAD (plus loose refs or packed-refs) directly without spawning external
// git subprocesses. Returns "" if repoRoot is not a Git repository.
func DetectGitRevision(repoRoot string) string {
	if strings.TrimSpace(repoRoot) == "" {
		return ""
	}
	gitDir := filepath.Join(repoRoot, ".git")
	info, err := os.Stat(gitDir)
	if err != nil {
		return ""
	}
	if !info.IsDir() {
		raw, err := readSmallGitFile(gitDir, 1024)
		if err != nil {
			return ""
		}
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "gitdir:") {
			return ""
		}
		target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
		if !filepath.IsAbs(target) {
			target = filepath.Join(repoRoot, target)
		}
		gitDir = filepath.Clean(target)
	}
	headRaw, err := readSmallGitFile(filepath.Join(gitDir, "HEAD"), 1024)
	if err != nil {
		return ""
	}
	head := strings.TrimSpace(headRaw)
	if isHexSHA1(head) {
		return strings.ToLower(head)
	}
	if !strings.HasPrefix(head, "ref:") {
		return ""
	}
	ref := strings.TrimSpace(strings.TrimPrefix(head, "ref:"))
	if ref == "" || strings.Contains(ref, "..") {
		return ""
	}
	if loose, err := readSmallGitFile(filepath.Join(gitDir, filepath.FromSlash(ref)), 1024); err == nil {
		if sha := strings.TrimSpace(loose); isHexSHA1(sha) {
			return strings.ToLower(sha)
		}
	}
	packed, err := readSmallGitFile(filepath.Join(gitDir, "packed-refs"), 512<<10)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(packed, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == ref && isHexSHA1(fields[0]) {
			return strings.ToLower(fields[0])
		}
	}
	return ""
}

func readSmallGitFile(path string, limit int64) (string, error) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() > limit {
		if err != nil {
			return "", err
		}
		return "", os.ErrInvalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func isHexSHA1(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
