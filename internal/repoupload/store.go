// Package repoupload stores repository snapshots uploaded as ZIP archives so a
// server deployment (no shared filesystem with the user) can analyse them.
// Each archive is content-addressed, extracted once with zip-slip, symlink and
// size guards, and exposed as an ordinary read-only repository directory.
package repoupload

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalidArchive = errors.New("invalid repository archive")
	ErrTooLarge       = errors.New("repository archive exceeds the configured limit")
)

// Limits bound one upload. Zero values use the defaults.
type Limits struct {
	ArchiveBytes   int64 // compressed upload
	ExtractedBytes int64 // sum of uncompressed files
	FileBytes      int64 // one uncompressed file
	Files          int
}

func (l Limits) normalized() Limits {
	if l.ArchiveBytes <= 0 {
		l.ArchiveBytes = 200 << 20
	}
	if l.ExtractedBytes <= 0 {
		l.ExtractedBytes = 1 << 30
	}
	if l.FileBytes <= 0 {
		l.FileBytes = 64 << 20
	}
	if l.Files <= 0 {
		l.Files = 50000
	}
	return l
}

// Upload describes one stored snapshot. Path is the directory to analyse.
// A workspace snapshot (several archives, or one placed in a folder) lists
// its archives in Parts; its SHA256 then names the set of archives and their
// folders, not one archive.
type Upload struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Revision   string    `json:"revision,omitempty"`
	Path       string    `json:"repository_path"`
	Files      int       `json:"files"`
	Bytes      int64     `json:"bytes"`
	SHA256     string    `json:"sha256"`
	UploadedAt time.Time `json:"uploaded_at"`
	Parts      []Part    `json:"parts,omitempty"`
}

// Part is one archive of a workspace snapshot and the folder its tree was
// extracted to.
type Part struct {
	Folder   string `json:"folder"`
	Name     string `json:"name"`
	Revision string `json:"revision,omitempty"`
	Files    int    `json:"files"`
	Bytes    int64  `json:"bytes"`
	SHA256   string `json:"sha256"`
}

// MaxParts bounds the archives of one workspace upload.
const MaxParts = 8

type Store struct {
	Root   string
	Limits Limits
}

var (
	commitHash  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	validID     = regexp.MustCompile(`^[0-9a-f]{16}$`)
	validFolder = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*)*$`)
)

// Save reads one ZIP archive and returns its stored snapshot. The same archive
// bytes always map to the same ID; a second upload reuses the first.
func (s Store) Save(ctx context.Context, body io.Reader, filename string) (Upload, error) {
	w, err := s.NewWorkspace()
	if err != nil {
		return Upload{}, err
	}
	defer w.Close()
	if err := w.Add(body, filename, ""); err != nil {
		return Upload{}, err
	}
	return w.Commit(ctx)
}

// Workspace collects the archives of one upload. Separate repositories of
// one system (a frontend and a backend repository, say) are uploaded as one
// workspace, each archive into its own folder, so the analysis reads one tree
// as it would for a single repository that holds both folders.
type Workspace struct {
	store  Store
	limits Limits
	dir    string
	total  int64
	parts  []spooledPart
}

type spooledPart struct {
	folder, filename, file, sum string
}

// NewWorkspace starts an upload; Close it when done.
func (s Store) NewWorkspace() (*Workspace, error) {
	if err := os.MkdirAll(s.Root, 0o700); err != nil {
		return nil, fmt.Errorf("create upload root: %w", err)
	}
	dir, err := os.MkdirTemp(s.Root, ".upload-")
	if err != nil {
		return nil, fmt.Errorf("create upload directory: %w", err)
	}
	return &Workspace{store: s, limits: s.Limits.normalized(), dir: dir}, nil
}

// Close removes the spooled archives.
func (w *Workspace) Close() { _ = os.RemoveAll(w.dir) }

// Add spools one archive. folder is where its tree goes in the snapshot: a
// relative path such as "frontend" or "apps/web", or "" for the root, which
// only a workspace of one archive may use. The archive byte limit applies to
// all archives of the workspace together.
func (w *Workspace) Add(body io.Reader, filename, folder string) error {
	if len(w.parts) == MaxParts {
		return fmt.Errorf("%w: more than %d archives", ErrTooLarge, MaxParts)
	}
	clean, err := cleanFolder(folder)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(w.dir, "part-*.zip")
	if err != nil {
		return fmt.Errorf("create upload file: %w", err)
	}
	hash := sha256.New()
	remaining := w.limits.ArchiveBytes - w.total
	written, copyErr := io.Copy(io.MultiWriter(f, hash), io.LimitReader(body, remaining+1))
	closeErr := f.Close()
	if copyErr != nil {
		return fmt.Errorf("store uploaded archive: %w", copyErr)
	}
	if closeErr != nil {
		return errors.New("store uploaded archive")
	}
	if written > remaining {
		return fmt.Errorf("%w: archives larger than %d bytes", ErrTooLarge, w.limits.ArchiveBytes)
	}
	w.total += written
	w.parts = append(w.parts, spooledPart{folder: clean, filename: filename, file: f.Name(), sum: hex.EncodeToString(hash.Sum(nil))})
	return nil
}

// Commit checks the folders, extracts every archive and publishes the
// snapshot. The same archives in the same folders give the same snapshot in
// any upload order; one archive at the root keeps the ID of its bytes alone.
func (w *Workspace) Commit(ctx context.Context) (Upload, error) {
	s := w.store
	parts := append([]spooledPart(nil), w.parts...)
	if len(parts) == 0 {
		return Upload{}, fmt.Errorf("%w: no archive", ErrInvalidArchive)
	}
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].folder < parts[j].folder })
	if err := checkFolders(parts); err != nil {
		return Upload{}, err
	}
	root := len(parts) == 1 && parts[0].folder == ""
	sum := parts[0].sum
	if !root {
		h := sha256.New()
		_, _ = io.WriteString(h, "workspace-v1\n")
		for _, p := range parts {
			_, _ = fmt.Fprintf(h, "%s\x00%s\n", p.folder, p.sum)
		}
		sum = hex.EncodeToString(h.Sum(nil))
	}
	id := sum[:16]
	if existing, err := s.Get(id); err == nil {
		return existing, nil
	}
	staging, err := os.MkdirTemp(s.Root, ".extract-")
	if err != nil {
		return Upload{}, fmt.Errorf("create extraction directory: %w", err)
	}
	defer os.RemoveAll(staging)
	src := filepath.Join(staging, "src")
	upload := Upload{ID: id, SHA256: sum}
	remaining := w.limits
	var names []string
	for _, p := range parts {
		reader, err := zip.OpenReader(p.file)
		if err != nil {
			return Upload{}, fmt.Errorf("%w: %s is not a ZIP file", ErrInvalidArchive, path.Base(strings.ReplaceAll(p.filename, "\\", "/")))
		}
		files, total, err := extract(ctx, &reader.Reader, filepath.Join(src, filepath.FromSlash(p.folder)), remaining)
		name, revision := archiveName(p.filename, &reader.Reader), archiveRevision(reader.Comment)
		_ = reader.Close()
		if err != nil {
			return Upload{}, err
		}
		remaining.Files -= files
		remaining.ExtractedBytes -= total
		upload.Files += files
		upload.Bytes += total
		if root {
			upload.Name, upload.Revision = name, revision
			continue
		}
		names = append(names, name)
		upload.Parts = append(upload.Parts, Part{Folder: p.folder, Name: name, Revision: revision, Files: files, Bytes: total, SHA256: p.sum})
	}
	if !root {
		upload.Name = strings.Join(names, " + ")
		upload.Revision = workspaceRevision(upload.Parts)
	}
	upload.UploadedAt = time.Now().UTC()
	meta, _ := json.MarshalIndent(upload, "", "  ")
	if err := os.WriteFile(filepath.Join(staging, "meta.json"), meta, 0o600); err != nil {
		return Upload{}, errors.New("write upload metadata")
	}
	final := filepath.Join(s.Root, id)
	if err := os.Rename(staging, final); err != nil {
		if existing, getErr := s.Get(id); getErr == nil {
			return existing, nil // a concurrent upload of the same archive won
		}
		return Upload{}, errors.New("publish extracted repository")
	}
	return s.Get(id)
}

// Get returns a stored snapshot by ID.
func (s Store) Get(id string) (Upload, error) {
	if !validID.MatchString(id) {
		return Upload{}, os.ErrNotExist
	}
	dir := filepath.Join(s.Root, id)
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return Upload{}, err
	}
	var upload Upload
	if err := json.Unmarshal(data, &upload); err != nil || upload.ID != id {
		return Upload{}, ErrInvalidArchive
	}
	upload.Path = filepath.Join(dir, "src")
	return upload, nil
}

// List returns stored snapshots, newest first.
func (s Store) List() ([]Upload, error) {
	entries, err := os.ReadDir(s.Root)
	if errors.Is(err, os.ErrNotExist) {
		return []Upload{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Upload{}
	for _, e := range entries {
		if u, err := s.Get(e.Name()); err == nil {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UploadedAt.After(out[j].UploadedAt) })
	return out, nil
}

// Contains reports whether repo lies inside the upload root.
func (s Store) Contains(repo string) bool {
	return within(repo, s.Root)
}

// Lookup returns the stored snapshot whose analysable directory is repo.
func (s Store) Lookup(repo string) (Upload, bool) {
	abs, err := filepath.Abs(repo)
	if err != nil || filepath.Base(abs) != "src" {
		return Upload{}, false
	}
	dir := filepath.Dir(abs)
	if !within(dir, s.Root) {
		return Upload{}, false
	}
	u, err := s.Get(filepath.Base(dir))
	return u, err == nil
}

// RevisionFor returns the recorded commit of an uploaded snapshot directory,
// or "" when repo is not an upload or the archive carried no commit.
func (s Store) RevisionFor(repo string) string {
	u, _ := s.Lookup(repo)
	return u.Revision
}

// cleanFolder turns a folder name into a relative slash path of plain
// segments (letters, digits, '.', '_', '-'); "" is the root.
func cleanFolder(folder string) (string, error) {
	f := strings.Trim(strings.ReplaceAll(strings.TrimSpace(folder), "\\", "/"), "/")
	if f == "" {
		return "", nil
	}
	clean, ok := safeRelative(f)
	if !ok || clean != f || len(clean) > 100 || !validFolder.MatchString(clean) {
		return "", fmt.Errorf("%w: folder %q must be a relative path of letters, digits, '.', '_' and '-'", ErrInvalidArchive, folder)
	}
	return clean, nil
}

// checkFolders requires a folder for every archive of a workspace with more
// than one, and folders that neither repeat nor contain one another (case is
// ignored, as on Windows and macOS file systems).
func checkFolders(parts []spooledPart) error {
	for i, p := range parts {
		if p.folder == "" {
			if len(parts) > 1 {
				return fmt.Errorf("%w: name a folder for each of the %d archives", ErrInvalidArchive, len(parts))
			}
			continue
		}
		a := strings.ToLower(p.folder)
		for _, q := range parts[:i] {
			b := strings.ToLower(q.folder)
			if a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/") {
				return fmt.Errorf("%w: folders %q and %q overlap", ErrInvalidArchive, q.folder, p.folder)
			}
		}
	}
	return nil
}

// workspaceRevision lists each folder's commit when any archive carried one.
func workspaceRevision(parts []Part) string {
	var out []string
	known := false
	for _, p := range parts {
		revision := p.Revision
		if revision == "" {
			revision = "unspecified"
		} else {
			known = true
		}
		out = append(out, p.Folder+"@"+revision)
	}
	if !known {
		return ""
	}
	return strings.Join(out, ", ")
}

func within(child, root string) bool {
	c, err1 := filepath.Abs(child)
	r, err2 := filepath.Abs(root)
	if err1 != nil || err2 != nil {
		return false
	}
	if ec, err := filepath.EvalSymlinks(c); err == nil {
		c = ec
	}
	if er, err := filepath.EvalSymlinks(r); err == nil {
		r = er
	}
	rel, err := filepath.Rel(r, c)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// archiveRevision reads the commit that `git archive` (used by GitHub and
// GitLab "Download ZIP") writes as the ZIP comment.
func archiveRevision(comment string) string {
	c := strings.ToLower(strings.TrimSpace(comment))
	if commitHash.MatchString(c) {
		return c
	}
	return ""
}

func archiveName(filename string, r *zip.Reader) string {
	if top := commonTopDir(r); top != "" {
		return top
	}
	base := path.Base(strings.ReplaceAll(filename, "\\", "/"))
	return strings.TrimSuffix(base, path.Ext(base))
}

// commonTopDir returns the single top-level directory shared by every entry
// (GitHub/GitLab wrap the tree in "<repo>-<ref>/"), or "".
func commonTopDir(r *zip.Reader) string {
	top := ""
	for _, f := range r.File {
		name := strings.TrimLeft(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if name == "" {
			continue
		}
		first, _, found := strings.Cut(name, "/")
		if !found && !f.FileInfo().IsDir() {
			return "" // a file at the archive root
		}
		if top == "" {
			top = first
		} else if first != top {
			return ""
		}
	}
	return top
}

func extract(ctx context.Context, r *zip.Reader, dest string, limits Limits) (int, int64, error) {
	if len(r.File) > limits.Files*2 {
		return 0, 0, fmt.Errorf("%w: more than %d entries", ErrTooLarge, limits.Files)
	}
	strip := commonTopDir(r)
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return 0, 0, errors.New("create repository directory")
	}
	files := 0
	var total int64
	for _, f := range r.File {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if _, ok := safeRelative(name); !ok && name != strip+"/" {
			return 0, 0, fmt.Errorf("%w: unsafe entry path %q", ErrInvalidArchive, f.Name)
		}
		if strip != "" {
			name = strings.TrimPrefix(strings.TrimLeft(name, "/"), strip+"/")
		}
		if name == "" || name == strip {
			continue
		}
		clean, ok := safeRelative(name)
		if !ok {
			return 0, 0, fmt.Errorf("%w: unsafe entry path %q", ErrInvalidArchive, f.Name)
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 || mode&(os.ModeDevice|os.ModeNamedPipe|os.ModeSocket) != 0 {
			continue // never materialise links or special files
		}
		target := filepath.Join(dest, filepath.FromSlash(clean))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				return 0, 0, errors.New("create repository directory")
			}
			continue
		}
		files++
		if files > limits.Files {
			return 0, 0, fmt.Errorf("%w: more than %d files", ErrTooLarge, limits.Files)
		}
		if f.UncompressedSize64 > uint64(limits.FileBytes) {
			return 0, 0, fmt.Errorf("%w: %q larger than %d bytes", ErrTooLarge, clean, limits.FileBytes)
		}
		n, err := writeEntry(f, target, limits.FileBytes)
		if err != nil {
			return 0, 0, err
		}
		total += n
		if total > limits.ExtractedBytes {
			return 0, 0, fmt.Errorf("%w: extracted size over %d bytes", ErrTooLarge, limits.ExtractedBytes)
		}
	}
	if files == 0 {
		return 0, 0, fmt.Errorf("%w: archive contains no files", ErrInvalidArchive)
	}
	return files, total, nil
}

// safeRelative rejects absolute, drive-qualified and parent-escaping paths.
func safeRelative(name string) (string, bool) {
	if strings.ContainsRune(name, 0) || strings.HasPrefix(name, "/") || (len(name) >= 2 && name[1] == ':') {
		return "", false
	}
	clean := path.Clean(name)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	for _, part := range strings.Split(clean, "/") {
		if part == ".." {
			return "", false
		}
	}
	return clean, true
}

func writeEntry(f *zip.File, target string, maxBytes int64) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return 0, errors.New("create repository directory")
	}
	in, err := f.Open()
	if err != nil {
		return 0, fmt.Errorf("%w: unreadable entry %q", ErrInvalidArchive, f.Name)
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, fmt.Errorf("%w: duplicate entry %q", ErrInvalidArchive, f.Name)
	}
	// The declared size can lie; the copy is bounded independently (zip bomb).
	n, copyErr := io.Copy(out, io.LimitReader(in, maxBytes+1))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		return 0, fmt.Errorf("%w: corrupt entry %q", ErrInvalidArchive, f.Name)
	}
	if n > maxBytes {
		return 0, fmt.Errorf("%w: %q larger than %d bytes", ErrTooLarge, f.Name, maxBytes)
	}
	return n, nil
}
