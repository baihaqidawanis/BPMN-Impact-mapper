// Package hierarchy links multi-level BPMN models (for example L1 -> L2 -> L3)
// through callActivity calledElement references. It scans process models in
// the analysed repository read-only; it never diffs referenced models.
package hierarchy

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// Scan limits keep the scan bounded on large repositories.
const (
	MaxModels    = 2000
	MaxModelSize = 4 << 20
	MaxTasks     = 24
	MaxPaths     = 6
	MaxDepth     = 8
)

// Policy names the resolution rule recorded in analysis metadata.
const Policy = "callactivity-calledelement-repo-scan-v1"

var skippedDirectories = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true,
	".next": true, ".cache": true, "cache": true, "coverage": true, ".venv": true, "venv": true,
}

type process struct {
	ref      domain.ProcessRef
	tasks    []string
	uploaded bool
}

// UploadedPrefix labels models uploaded with the analysis as related levels,
// so reports can tell them apart from models found in the repository.
const UploadedPrefix = "uploaded/"

type caller struct {
	parent string // process ID of the calling model
	id     string
	name   string
}

// Index maps process IDs found in repository models to their files, tasks and
// callers.
type Index struct {
	processes map[string]process
	callers   map[string][]caller
	models    int
	uploaded  int
	digest    string
}

// Scan reads *.bpmn files under root. Files in skip (absolute or relative
// paths, typically the analysis inputs) are ignored. Unparseable models are
// skipped silently: a broken unrelated diagram must not fail the analysis.
func Scan(root string, skip ...string) *Index {
	return ScanWith(root, nil, skip...)
}

// ScanWith is Scan plus models uploaded with the analysis (related levels).
// An uploaded model wins over a repository model declaring the same process
// ID: the user chose it explicitly. Uploaded files are labelled
// UploadedPrefix + base name.
func ScanWith(root string, uploaded []string, skip ...string) *Index {
	index := &Index{processes: map[string]process{}, callers: map[string][]caller{}}
	skipped := map[string]bool{}
	for _, path := range skip {
		if path == "" {
			continue
		}
		if absolute, err := filepath.Abs(path); err == nil {
			skipped[strings.ToLower(filepath.Clean(absolute))] = true
		}
	}
	var files []string
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if path != root && skippedDirectories[strings.ToLower(entry.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".bpmn") || len(files) >= MaxModels {
			return nil
		}
		if absolute, err := filepath.Abs(path); err == nil && skipped[strings.ToLower(filepath.Clean(absolute))] {
			return nil
		}
		files = append(files, path)
		return nil
	})
	sort.Strings(files)
	hash := sha256.New()
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil || info.Size() > MaxModelSize {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		graph, err := bpmn.Parse(data, bpmn.Limits{})
		if err != nil {
			continue
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			relative = path
		}
		relative = filepath.ToSlash(relative)
		sum := sha256.Sum256(data)
		hash.Write([]byte(relative + "\x00" + hex.EncodeToString(sum[:]) + "\n"))
		index.models++
		index.add(relative, graph)
	}
	for _, path := range uploaded {
		info, err := os.Stat(path)
		if err != nil || info.Size() > MaxModelSize {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		graph, err := bpmn.Parse(data, bpmn.Limits{})
		if err != nil {
			continue
		}
		label := UploadedPrefix + filepath.Base(path)
		sum := sha256.Sum256(data)
		hash.Write([]byte(label + "\x00" + hex.EncodeToString(sum[:]) + "\n"))
		index.models++
		index.uploaded++
		index.addModel(label, graph, true)
	}
	index.digest = hex.EncodeToString(hash.Sum(nil))[:16]
	return index
}

func (index *Index) add(file string, graph *domain.Graph) {
	index.addModel(file, graph, false)
}

func (index *Index) addModel(file string, graph *domain.Graph, uploaded bool) {
	level := Level(file)
	replaced := map[string]bool{}
	for id, name := range graph.ProcessNames {
		if id == "" {
			continue
		}
		if existing, ok := index.processes[id]; ok {
			// Duplicate process IDs: an uploaded model beats a repository one;
			// otherwise keep the lexicographically first file.
			if existing.uploaded && !uploaded || existing.uploaded == uploaded && existing.ref.File <= file {
				continue
			}
			if uploaded && !existing.uploaded {
				replaced[id] = true
			}
		}
		index.processes[id] = process{ref: domain.ProcessRef{ID: id, Name: strings.TrimSpace(name), File: file, Level: level}, tasks: Tasks(graph, id), uploaded: uploaded}
	}
	if len(replaced) > 0 {
		// The replaced model's callActivities no longer describe that process.
		for key, list := range index.callers {
			kept := list[:0]
			for _, call := range list {
				if !replaced[call.parent] {
					kept = append(kept, call)
				}
			}
			index.callers[key] = kept
		}
	}
	for _, element := range graph.Elements {
		if element.Type != "callActivity" || element.CalledElement == "" {
			continue
		}
		if existing, ok := index.processes[element.ProcessID]; ok && existing.uploaded && !uploaded {
			continue // an uploaded model owns this process ID
		}
		index.callers[element.CalledElement] = append(index.callers[element.CalledElement], caller{parent: element.ProcessID, id: element.ID, name: element.Name})
	}
	for key := range index.callers {
		sort.Slice(index.callers[key], func(i, j int) bool {
			a, b := index.callers[key][i], index.callers[key][j]
			if a.parent != b.parent {
				return a.parent < b.parent
			}
			return a.id < b.id
		})
	}
}

// Models reports how many process models were parsed.
func (index *Index) Models() int {
	if index == nil {
		return 0
	}
	return index.models
}

// Digest identifies the scanned models (paths and content hashes).
func (index *Index) Digest() string {
	if index == nil {
		return ""
	}
	return index.digest
}

var (
	levelFolder = regexp.MustCompile(`(?i)(?:^|/)level-?(\d+)(?:[/_-]|$)`)
	levelName   = regexp.MustCompile(`(?i)(?:^|[/_-])l(\d+)(?:[-_.])`)
)

// Level reads the model level from a "level-N" folder or an "-lN-" file name;
// it returns -1 when neither is present.
func Level(file string) int {
	file = filepath.ToSlash(file)
	for _, pattern := range []*regexp.Regexp{levelFolder, levelName} {
		if match := pattern.FindStringSubmatch(file); match != nil {
			if value, err := strconv.Atoi(match[1]); err == nil {
				return value
			}
		}
	}
	return -1
}

// Tasks lists the distinct named activities of processID in graph, sorted.
func Tasks(graph *domain.Graph, processID string) []string {
	seen := map[string]bool{}
	var out []string
	for _, element := range graph.Elements {
		if element.ProcessID != processID || !activity(element.Type) {
			continue
		}
		name := strings.Join(strings.Fields(element.Name), " ")
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		out = append(out, name)
	}
	sort.Strings(out)
	if len(out) > MaxTasks {
		out = out[:MaxTasks]
	}
	return out
}

func activity(kind string) bool {
	switch kind {
	case "task", "userTask", "serviceTask", "manualTask", "scriptTask", "businessRuleTask", "sendTask", "receiveTask", "callActivity", "subProcess":
		return true
	}
	return false
}

// Called resolves a calledElement to the repository process it names.
func (index *Index) Called(calledElement string) domain.CalledProcess {
	called := domain.CalledProcess{ProcessRef: domain.ProcessRef{ID: calledElement, Level: -1}}
	if index == nil {
		return called
	}
	if found, ok := index.processes[calledElement]; ok {
		called.ProcessRef = found.ref
		called.Resolved = true
		called.Tasks = append([]string(nil), found.tasks...)
	}
	return called
}

// Paths returns call chains from top-level processes down to the direct
// parents of processID. Cycles are cut and the output is bounded.
func (index *Index) Paths(processID string) [][]domain.HierarchyLink {
	if index == nil {
		return nil
	}
	var out [][]domain.HierarchyLink
	var walk func(id string, suffix []domain.HierarchyLink, visiting map[string]bool)
	walk = func(id string, suffix []domain.HierarchyLink, visiting map[string]bool) {
		if len(out) >= MaxPaths {
			return
		}
		callers := index.callers[id]
		if len(callers) == 0 || len(suffix) >= MaxDepth {
			if len(suffix) > 0 {
				out = append(out, append([]domain.HierarchyLink(nil), suffix...))
			}
			return
		}
		for _, call := range callers {
			if visiting[call.parent] {
				continue
			}
			parent := domain.ProcessRef{ID: call.parent, Level: -1}
			if found, ok := index.processes[call.parent]; ok {
				parent = found.ref
			}
			link := domain.HierarchyLink{Parent: parent, CallActivityID: call.id, CallActivityName: call.name}
			visiting[call.parent] = true
			walk(call.parent, append([]domain.HierarchyLink{link}, suffix...), visiting)
			delete(visiting, call.parent)
		}
	}
	walk(processID, nil, map[string]bool{processID: true})
	return out
}

// Describe places the changed diagram in the hierarchy. It returns nil when
// the diagram has neither known parents nor callActivities.
func (index *Index) Describe(changed *domain.Graph, file string) *domain.ProcessHierarchy {
	if index == nil || changed == nil {
		return nil
	}
	ids := make([]string, 0, len(changed.ProcessNames))
	for id := range changed.ProcessNames {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return nil
	}
	main := ids[0]
	ref := domain.ProcessRef{ID: main, Name: strings.TrimSpace(changed.ProcessNames[main]), Level: Level(file)}
	if found, ok := index.processes[main]; ok {
		ref.File = found.ref.File
		if ref.Level < 0 {
			ref.Level = found.ref.Level
		}
	}
	result := &domain.ProcessHierarchy{Process: ref, Models: index.models, Uploaded: index.uploaded}
	for _, id := range ids {
		result.Paths = append(result.Paths, index.Paths(id)...)
	}
	calls := map[string]bool{}
	elementIDs := make([]string, 0, len(changed.Elements))
	for id := range changed.Elements {
		elementIDs = append(elementIDs, id)
	}
	sort.Strings(elementIDs)
	for _, id := range elementIDs {
		element := changed.Elements[id]
		if element.Type != "callActivity" || element.CalledElement == "" || calls[element.CalledElement] {
			continue
		}
		calls[element.CalledElement] = true
		called := index.Called(element.CalledElement)
		called.Tasks = nil // keep the report compact; per-change context carries tasks
		result.Calls = append(result.Calls, called)
	}
	if len(result.Paths) == 0 && len(result.Calls) == 0 {
		return nil
	}
	return result
}

// AnnotateChanges sets Context.CalledProcess on changes whose element is a
// callActivity, and reports callActivities whose target changed between the
// two diagrams (the element diff does not compare calledElement).
func (index *Index) AnnotateChanges(oldGraph, newGraph *domain.Graph, changes []domain.Change) []domain.Warning {
	if index == nil {
		return nil
	}
	for i := range changes {
		// Invisible tasks that skip or switch around callActivities borrow the
		// called processes' task names.
		if context := changes[i].Context; context != nil && context.InvisibleTask != nil {
			for j := range context.InvisibleTask.Activities {
				activity := &context.InvisibleTask.Activities[j]
				if activity.CalledElement == "" {
					continue
				}
				if called := index.Called(activity.CalledElement); called.Resolved {
					activity.CalledTasks = append([]string{called.Name}, called.Tasks...)
				}
			}
		}
		element := changes[i].NewElement
		if element == nil || element.Type != "callActivity" {
			element = changes[i].OldElement
		}
		if element == nil || element.Type != "callActivity" || element.CalledElement == "" {
			continue
		}
		called := index.Called(element.CalledElement)
		if changes[i].Context == nil {
			changes[i].Context = &domain.ChangeContext{}
		}
		changes[i].Context.CalledProcess = &called
	}
	var warnings []domain.Warning
	if oldGraph == nil || newGraph == nil {
		return warnings
	}
	ids := make([]string, 0, len(newGraph.Elements))
	for id := range newGraph.Elements {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		after, before := newGraph.Elements[id], oldGraph.Elements[id]
		if before == nil || after.Type != "callActivity" || before.Type != "callActivity" || before.CalledElement == after.CalledElement {
			continue
		}
		warnings = append(warnings, domain.Warning{Code: "CALL_ACTIVITY_RETARGETED", Message: "call activity " + id + " now calls " + after.CalledElement + " instead of " + before.CalledElement + "; review both called processes"})
	}
	return warnings
}

// Resolve scans root, annotates changes and describes newGraph. The returned
// identity ("policy@digest") is empty when no hierarchy link was used, so
// single-level analyses keep their previous analysis identity.
func Resolve(root string, related []string, oldGraph, newGraph *domain.Graph, changes []domain.Change, inputs ...string) (*domain.ProcessHierarchy, []domain.Warning, string) {
	models := ScanWith(root, related, inputs...)
	file := ""
	if len(inputs) > 1 {
		file = inputs[1]
	}
	described := models.Describe(newGraph, file)
	warnings := models.AnnotateChanges(oldGraph, newGraph, changes)
	warnings = append(warnings, models.Unresolved(newGraph)...)
	used := described != nil || len(warnings) > 0 || len(related) > 0
	for _, change := range changes {
		if change.Context != nil && change.Context.CalledProcess != nil {
			used = true
		}
	}
	if !used {
		return nil, nil, ""
	}
	return described, warnings, Policy + "@" + models.Digest()
}

// Unresolved warns about callActivities in graph whose called process is in
// neither the uploaded related levels nor the repository: the lower level
// that implements them is missing from the analysis.
func (index *Index) Unresolved(graph *domain.Graph) []domain.Warning {
	if index == nil || graph == nil {
		return nil
	}
	seen := map[string]bool{}
	ids := make([]string, 0, len(graph.Elements))
	for id := range graph.Elements {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var warnings []domain.Warning
	for _, id := range ids {
		element := graph.Elements[id]
		if element == nil || element.Type != "callActivity" || element.CalledElement == "" || seen[element.CalledElement] {
			continue
		}
		seen[element.CalledElement] = true
		if _, ok := index.processes[element.CalledElement]; ok {
			continue
		}
		name := strings.TrimSpace(element.Name)
		if name == "" {
			name = id
		}
		warnings = append(warnings, domain.Warning{Code: "CALL_ACTIVITY_UNRESOLVED", Message: "call activity \"" + name + "\" calls process " + element.CalledElement + ", which was not found; upload that level's BPMN as a related level"})
	}
	return warnings
}
