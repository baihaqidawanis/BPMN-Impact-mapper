// Package agenttools adapts approved ingestion/index snapshots to read-only agent
// tools. No live filesystem reads, repository execution or network after New.
package agenttools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/index"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/ingest"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/retrieval"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/textutil"
)

type Snapshot struct {
	artifacts []domain.Artifact
	identity  string
	files     map[string]string
	lexical   *retrieval.BM25
	warnings  []string

	schemaOnce  sync.Once
	schema      []planning.SchemaTable
	httpOnce    sync.Once
	httpErrors  []planning.HTTPErrorContract
	goOnce      sync.Once
	goMembers   *planning.GoMemberIndex
	identOnce   sync.Once
	idents      map[string]bool
	reachOnce   sync.Once
	reachIdx    *reachIndex
	scriptOnce  sync.Once
	scriptIdx   *scriptIndex
	callOnce    sync.Once
	callNames   map[string]map[string]bool // Go test file -> names it calls
	wiringNames map[string]bool            // names a package main calls
	declOnce    sync.Once
	declNames   map[string][]string      // Go production file -> functions and methods it declares
	funcCalls   map[string][]goFuncCalls // function or method name -> its production declarations
	routeOnce   sync.Once
	routeIdx    []goRoute // HTTP routes the Go production files register
	nameOnce    sync.Once
	prodNames   map[string]bool // identifiers Go production files use outside function declarations
	// prodNamesKnown is false when a Go production file does not parse.
	prodNamesKnown  bool
	clientIndexOnce sync.Once
	clientIndex     map[string]map[string][]string // Go file -> function -> script files reaching it
}

func digest(v any) string {
	data, _ := json.Marshal(v)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func New(ctx context.Context, repo string, options ingest.Options) (*Snapshot, error) {
	inv, err := ingest.Build(ctx, repo, options)
	if err != nil {
		return nil, err
	}
	registry := index.SourceContextRegistry()
	result := registry.Build(inv)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, warning := range inv.Warnings {
		if !strings.HasPrefix(warning, "skipped oversized file: ") {
			return nil, errors.New("source tool inventory has exclusions or warnings; approve a clean scope first")
		}
	}
	identity := digest(struct {
		ToolVersion string
		Registry    string
		Artifacts   []domain.Artifact
		Warnings    []string
	}{"agent-source-tools-v18-table-use", registry.Identity(), result.Artifacts, append(result.Warnings, inv.Warnings...)})
	files := make(map[string]string, len(inv.Files))
	for _, file := range inv.Files {
		files[file.RelativePath] = string(file.Content)
	}
	return &Snapshot{artifacts: result.Artifacts, identity: identity, files: files, lexical: retrieval.NewBM25(result.Artifacts), warnings: inv.Warnings}, nil
}

func (s *Snapshot) Identity() string { return s.identity }

func (s *Snapshot) Warnings() []string { return s.warnings }

// HasProductionCaller reports whether any non-test production artifact outside
// file references file (or file+symbol when symbol != "") via static in-memory
// AST call-graph relations.
func (s *Snapshot) HasProductionCaller(file, symbol string) bool {
	if s == nil || file == "" {
		return false
	}
	targets := map[string]bool{}
	for _, a := range s.artifacts {
		if a.File != file {
			continue
		}
		if symbol == "" || matchesSourceName(a, symbol) {
			targets[a.ID] = true
		}
	}
	if len(targets) == 0 {
		return false
	}
	for _, a := range s.artifacts {
		if a.File == file || isTestArtifactFile(a.File) {
			continue
		}
		for _, r := range a.Relations {
			if targets[r.TargetID] {
				return true
			}
		}
	}
	return false
}

func isTestArtifactFile(file string) bool {
	lf := strings.ToLower(strings.ReplaceAll(file, "\\", "/"))
	return strings.HasSuffix(lf, "_test.go") ||
		strings.Contains("/"+lf, "/test/") ||
		strings.Contains("/"+lf, "/tests/") ||
		strings.Contains(lf, ".test.") ||
		strings.Contains(lf, ".spec.")
}

// MigrationHeads returns the highest-numbered historical .up.sql file per
// directory across the approved read-only source snapshot.
func (s *Snapshot) MigrationHeads() []string {
	type head struct {
		num  int
		file string
	}
	byDir := map[string]head{}
	for file := range s.files {
		if !planning.IsHistoricalMigration(file) || !strings.HasSuffix(strings.ToLower(file), ".up.sql") {
			continue
		}
		base := path.Base(file)
		var num int
		if _, err := fmt.Sscanf(base, "%d", &num); err != nil || num <= 0 {
			continue
		}
		dir := path.Dir(file)
		if cur, ok := byDir[dir]; !ok || num > cur.num || (num == cur.num && file > cur.file) {
			byDir[dir] = head{num: num, file: file}
		}
	}
	out := make([]string, 0, len(byDir))
	for _, h := range byDir {
		out = append(out, h.file)
	}
	sort.Strings(out)
	return out
}

// SchemaFacts extracts compact CREATE/ALTER TABLE DDL statements containing
// CHECK constraints or *_lines definitions from approved .up.sql migrations
// for host-side post-batch validation (never injected into batch prompts).
func (s *Snapshot) SchemaFacts() []planning.SchemaFact {
	files := make([]string, 0, len(s.files))
	for file := range s.files {
		if strings.HasSuffix(strings.ToLower(file), ".up.sql") {
			files = append(files, file)
		}
	}
	sort.Strings(files)
	var out []planning.SchemaFact
	for _, file := range files {
		for _, rawStmt := range strings.Split(s.files[file], ";") {
			stmt := strings.Join(strings.Fields(rawStmt), " ")
			if stmt == "" {
				continue
			}
			upper := strings.ToUpper(stmt)
			idx := strings.Index(upper, "CREATE TABLE ")
			if idx < 0 {
				idx = strings.Index(upper, "ALTER TABLE ")
			}
			if idx < 0 {
				continue
			}
			stmt = stmt[idx:]
			upper = upper[idx:]
			if !strings.Contains(upper, "CHECK") && !strings.Contains(upper, "_LINES") {
				continue
			}
			if len(stmt) > 420 {
				stmt = stmt[:420]
			}
			out = append(out, planning.SchemaFact{File: file, Excerpt: stmt})
		}
	}
	return out
}

// SchemaTables reconstructs the current table/column catalog from approved
// .up.sql migrations in the read-only snapshot (cached per snapshot).
func (s *Snapshot) SchemaTables() []planning.SchemaTable {
	if s == nil {
		return nil
	}
	s.schemaOnce.Do(func() { s.schema = planning.ParseSchemaTables(s.files) })
	return s.schema
}

// HTTPErrorContracts lists the error classes source HTTP clients throw on a
// failed request (cached per snapshot).
func (s *Snapshot) HTTPErrorContracts() []planning.HTTPErrorContract {
	if s == nil {
		return nil
	}
	s.httpOnce.Do(func() { s.httpErrors = planning.ParseHTTPErrorContracts(s.files) })
	return s.httpErrors
}

// GoMemberIndex indexes Go struct members and variable types of the snapshot
// (cached per snapshot).
func (s *Snapshot) GoMemberIndex() *planning.GoMemberIndex {
	if s == nil {
		return nil
	}
	s.goOnce.Do(func() { s.goMembers = planning.ParseGoMembers(s.files) })
	return s.goMembers
}

// ContainsSourceIdentifier reports whether name occurs as a whole identifier in
// any non-documentation source file of the snapshot (case-insensitive).
func (s *Snapshot) ContainsSourceIdentifier(name string) bool {
	if s == nil || name == "" {
		return false
	}
	s.identOnce.Do(func() {
		s.idents = map[string]bool{}
		for file, content := range s.files {
			if !sourceIdentifierFile(file) {
				continue
			}
			lower := strings.ToLower(content)
			start := -1
			for i := 0; i <= len(lower); i++ {
				if i < len(lower) && identByte(lower[i]) {
					if start < 0 {
						start = i
					}
					continue
				}
				if start >= 0 {
					s.idents[lower[start:i]] = true
					start = -1
				}
			}
		}
	})
	return s.idents[strings.ToLower(name)]
}

func sourceIdentifierFile(file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".go", ".sql", ".ts", ".tsx", ".js", ".jsx", ".py", ".java", ".kt", ".cs", ".rb", ".php", ".rs":
		return true
	}
	return false
}

func identByte(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
}

// CheckBundle prevents old/invented seed files or named functions from entering
// a live session. It does not prove an older report's every excerpt is current;
// callers must use an analysis produced against this source revision.
func (s *Snapshot) CheckBundle(bundle planning.EvidenceBundle) error {
	for _, change := range bundle.Changes {
		for _, c := range change.Candidates {
			found := false
			for _, a := range s.artifacts {
				if a.File == c.File && (c.Symbol == "" || matchesSourceName(a, c.Symbol)) {
					found = true
					break
				}
			}
			if !found {
				return errors.New("planning seed file/function absent from approved source snapshot; rerun analysis")
			}
		}
	}
	return nil
}

func safeFile(file string) bool {
	if file == "" || strings.ContainsAny(file, "\\:\x00") || strings.HasPrefix(file, "/") {
		return false
	}
	for _, part := range strings.Split(file, "/") {
		if part == ".." || part == "." || part == "" {
			return false
		}
	}
	return true
}

func (s *Snapshot) Execute(ctx context.Context, q planning.ToolRequest) (planning.ToolResult, error) {
	out := planning.ToolResult{Candidates: []planning.Candidate{}}
	if len(q.Query) > 200 || len(q.File) > 500 || len(q.Symbol) > 200 {
		return out, errors.New("tool arguments too large")
	}
	if q.Offset < 0 || q.Offset > 10000 {
		return out, errors.New("search offset outside bounds")
	}
	if q.Name == "read_source" {
		result, err := s.readSource(ctx, q)
		if err == nil {
			result = s.withFunctionScopes(q, result)
		}
		return result, err
	}
	if q.Name == "inspect_source" {
		result, err := s.inspectSource(ctx, q)
		if err == nil {
			result = s.withCallLiterals(ctx, q, result)
			result = s.withFunctionScopes(q, result)
		}
		return result, err
	}
	if q.Name != "search_source" && (!safeFile(q.File) || q.Symbol == "") {
		return out, errors.New("exact relative file/function required")
	}
	var target string
	if q.Name == "find_callers" {
		for _, a := range s.artifacts {
			if a.File == q.File && matchesSourceName(a, q.Symbol) {
				if target != "" {
					return out, errors.New("ambiguous target")
				}
				target = a.ID
			}
		}
		if target == "" {
			return out, errors.New("unknown target")
		}
	}
	type hit struct {
		a                 domain.Artifact
		score             float64
		location, excerpt string
	}
	var hits []hit
	tokens := strings.Fields(strings.ToLower(q.Query))
	if q.Name == "search_source" && (len(tokens) == 0 || len(tokens) > 12) {
		return out, errors.New("bounded nonempty search query required")
	}
	scores := map[string]float64{}
	if q.Name == "search_source" {
		for _, ranked := range s.lexical.Search(textutil.Tokenize(q.Query)) {
			scores[ranked.Artifact.ID] = ranked.Score
		}
	}
	for _, a := range s.artifacts {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if !safeFile(a.File) {
			continue
		}
		h := hit{a: a, location: fmt.Sprintf("%s:%d", a.File, max(1, a.Symbol.StartLine)), excerpt: a.Content}
		switch q.Name {
		case "search_source":
			h.score = scores[a.ID]
			if h.score == 0 {
				continue
			}
			for i, line := range strings.Split(a.Content, "\n") {
				match := false
				for _, token := range tokens {
					if strings.Contains(strings.ToLower(line), token) {
						match = true
					}
				}
				if match {
					h.location = fmt.Sprintf("%s:%d", a.File, max(1, a.Symbol.StartLine)+i)
					h.excerpt = line
					break
				}
			}
		case "read_function":
			if a.File != q.File || !matchesSourceName(a, q.Symbol) || (a.Symbol.Kind != "function" && a.Symbol.Kind != "method") {
				continue
			}
		case "find_callers":
			found := false
			for _, r := range a.Relations {
				if r.TargetID == target {
					h.location = r.Location
					h.excerpt = r.Excerpt
					found = true
					break
				}
			}
			if !found {
				continue
			}
		default:
			return out, errors.New("unknown source tool")
		}
		hits = append(hits, h)
	}
	if q.Name == "read_function" && len(hits) != 1 {
		return out, errors.New("unknown or ambiguous function")
	}
	// A Go package artifact represents whole-file text, not another function.
	// Prefer named hits in that same file; retain file-level fallback otherwise.
	specific := map[string]bool{}
	for _, h := range hits {
		if h.a.Symbol.Kind == "function" || h.a.Symbol.Kind == "method" || h.a.Symbol.Kind == "type" {
			specific[h.a.File] = true
		}
	}
	filtered := hits[:0]
	for _, h := range hits {
		if h.a.Symbol.Kind == "package" && specific[h.a.File] {
			continue
		}
		if h.a.Symbol.Kind == "package" {
			h.a.Symbol.Name = ""
		} else if h.a.Symbol.Receiver != "" {
			h.a.Symbol.Name = h.a.Symbol.Receiver + "." + h.a.Symbol.Name
		}
		filtered = append(filtered, h)
	}
	hits = filtered
	sort.Slice(hits, func(i, j int) bool {
		if q.Name == "search_source" {
			leftDoc, rightDoc := sourceDocumentation(hits[i].a), sourceDocumentation(hits[j].a)
			if leftDoc != rightDoc {
				return !leftDoc
			}
		}
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		if hits[i].a.File != hits[j].a.File {
			return hits[i].a.File < hits[j].a.File
		}
		return hits[i].a.Symbol.Name < hits[j].a.Symbol.Name
	})
	if q.Name == "search_source" {
		// Different functions in the same file must not fill a repository
		// discovery page. A later offset can reach beyond the initial results.
		unique := hits[:0]
		seenFiles := map[string]bool{}
		for _, h := range hits {
			if !seenFiles[h.a.File] {
				unique = append(unique, h)
				seenFiles[h.a.File] = true
			}
		}
		hits = unique
		if q.Offset >= len(hits) {
			hits = nil
		} else {
			hits = hits[q.Offset:]
		}
	}
	if len(hits) > 3 {
		hits = hits[:3]
		out.Truncated = true
		if q.Name == "search_source" {
			out.NextOffset = q.Offset + len(hits)
		}
	}
	if q.Name == "search_source" {
		out.Note = "BM25 word retrieval over the approved source snapshot; matching implementation, configuration and test files are listed before documentation. Documentation remains available on later pages or by direct approved source reads. Text matches are discovery hints, not proven dependencies."
	}
	for _, h := range hits {
		runes := []rune(strings.TrimSpace(h.excerpt))
		if len(runes) > 240 {
			runes = runes[:240]
			out.Truncated = true
		}
		e := planning.EvidenceItem{Type: "SOURCE_TOOL", Location: h.location, Excerpt: string(runes)}
		e.ID = digest(e)[:24]
		evidence := []planning.EvidenceItem{e}
		if q.Name != "find_callers" && h.a.Symbol.StartLine > 0 && (h.a.Symbol.Kind == "function" || h.a.Symbol.Kind == "method" || h.a.Symbol.Kind == "type") {
			lines := strings.Split(s.files[h.a.File], "\n")
			if h.a.Symbol.StartLine <= len(lines) {
				text := []rune(strings.TrimSpace(lines[h.a.Symbol.StartLine-1]))
				if len(text) > 240 {
					text = text[:240]
					out.Truncated = true
				}
				declaration := planning.EvidenceItem{Type: "SOURCE_DECLARATION", Location: fmt.Sprintf("%s:%d", h.a.File, h.a.Symbol.StartLine), Excerpt: string(text)}
				declaration.ID = digest(declaration)[:24]
				if declaration.Location == e.Location && declaration.Excerpt == e.Excerpt {
					evidence = nil
				}
				evidence = append(evidence, declaration)
			}
		}
		out.Candidates = append(out.Candidates, planning.Candidate{File: h.a.File, Symbol: h.a.Symbol.Name, Module: h.a.Module, Layer: h.a.Layer, SuggestedAction: domain.ActionVerify, Origin: "agent-source-tool", Evidence: evidence})
	}
	return s.withDeclarationFacts(out), nil
}

func sourceDocumentation(a domain.Artifact) bool {
	if a.Layer == "documentation" {
		return true
	}
	switch strings.ToLower(path.Ext(a.File)) {
	case ".md", ".rst", ".adoc", ".bpmn":
		return true
	default:
		return false
	}
}

func matchesSourceName(a domain.Artifact, name string) bool {
	return a.Symbol.Name == name || (a.Symbol.Receiver != "" && a.Symbol.Receiver+"."+a.Symbol.Name == name)
}
