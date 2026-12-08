// Package querybridge maps BPMN labels to the words a repository's code uses.
//
// BPMN labels are written for the business ("Setujui permintaan cuti"), code
// for the compiler (Service.Review, LeaveRequest). When the two differ in
// language or register, lexical and English-only semantic retrieval find no
// shared words. The bridge asks a language model to pick, for every label,
// words from the repository's own identifier vocabulary. Only words that are
// in that vocabulary are kept, so the model cannot add terms the code does
// not contain. The bridge is generic: it holds no glossary and no
// repository-specific word.
package querybridge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/textutil"
)

// Version names the bridge design. It is part of the analysis identity.
const Version = "repo-vocabulary-llm-v2"

const (
	defaultMaxVocabulary     = 600
	defaultMaxTermsPerChange = 16
	defaultMaxWordsPerLabel  = 6
	defaultMaxDocumentShare  = 0.4
	labelRunes               = 200
	labelsPerCall            = 60
)

// Generator returns the model's JSON answer for one prompt.
type Generator interface {
	Generate(ctx context.Context, system, user string, schema map[string]any) (string, error)
	Identity() string
}

// Bridge annotates changes with code-vocabulary terms.
type Bridge struct {
	Generator Generator
	// Zero values use the defaults above.
	MaxVocabulary     int
	MaxTermsPerChange int
	MaxDocumentShare  float64
	// Store, when set, keeps answers across restarts (see CacheStore).
	Store CacheStore
	// OnStoreError, when set, is told about a failed cache write; the
	// analysis continues with the model's answer.
	OnStoreError func(error)

	mu    sync.Mutex
	cache map[string]map[string][]string
}

// cacheIdentity names the model and the options that shape its answer.
// Generators without options fall back to the model name.
func (b *Bridge) cacheIdentity() string {
	if g, ok := b.Generator.(interface{ CacheIdentity() string }); ok {
		return g.CacheIdentity()
	}
	return b.Generator.Identity()
}

// Annotate sets BridgeTerms on every change it can bridge. It never fails the
// analysis: when the model is unavailable it returns a warning and leaves the
// changes as they were. The metadata records the design, model and
// vocabulary size.
func (b *Bridge) Annotate(ctx context.Context, changes []domain.Change, artifacts []domain.Artifact) ([]domain.Warning, map[string]string) {
	if b == nil || b.Generator == nil || len(changes) == 0 {
		return nil, nil
	}
	vocabulary := Vocabulary(artifacts, b.maxDocumentShare(), b.maxVocabulary())
	metadata := map[string]string{"query_bridge_policy": fmt.Sprintf("%s;model=%s;vocabulary=%d", Version, b.Generator.Identity(), len(vocabulary))}
	if len(vocabulary) == 0 {
		return []domain.Warning{{Code: "QUERY_BRIDGE_SKIPPED", Message: "the repository has no identifier vocabulary to bridge BPMN labels to"}}, metadata
	}
	perChange := make([][]string, len(changes))
	var labels []string
	seen := map[string]bool{}
	for i := range changes {
		perChange[i] = Labels(changes[i])
		for _, label := range perChange[i] {
			if !seen[label] {
				seen[label] = true
				labels = append(labels, label)
			}
		}
	}
	if len(labels) == 0 {
		return nil, metadata
	}
	sort.Strings(labels)
	words, err := b.words(ctx, labels, vocabulary)
	if err != nil {
		return []domain.Warning{{Code: "QUERY_BRIDGE_UNAVAILABLE", Message: "query bridge skipped: " + err.Error()}}, metadata
	}
	limit := b.maxTermsPerChange()
	bridged := 0
	for i := range changes {
		own := map[string]bool{}
		for _, label := range perChange[i] {
			for _, token := range textutil.Tokenize(label) {
				own[token] = true
			}
		}
		var terms []string
		added := map[string]bool{}
		for _, label := range perChange[i] {
			for _, word := range words[label] {
				if own[word] || added[word] || len(terms) == limit {
					continue
				}
				added[word] = true
				terms = append(terms, word)
			}
		}
		changes[i].BridgeTerms = terms
		if len(terms) > 0 {
			bridged++
		}
	}
	metadata["query_bridge_changes"] = fmt.Sprintf("%d/%d", bridged, len(changes))
	metadata["query_bridge_terms"] = termsDigest(changes)
	return nil, metadata
}

// termsDigest fingerprints the words given to each change, so the analysis
// identity changes whenever the bridge output does.
func termsDigest(changes []domain.Change) string {
	hash := sha256.New()
	for _, change := range changes {
		encoded, _ := json.Marshal(change.BridgeTerms)
		hash.Write(encoded)
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil))[:16]
}

func (b *Bridge) words(ctx context.Context, labels, vocabulary []string) (map[string][]string, error) {
	allowed := make(map[string]bool, len(vocabulary))
	for _, word := range vocabulary {
		allowed[word] = true
	}
	result := map[string][]string{}
	for start := 0; start < len(labels); start += labelsPerCall {
		end := min(start+labelsPerCall, len(labels))
		batch := labels[start:end]
		user := userPrompt(vocabulary, batch)
		key := cacheKey(b.cacheIdentity(), user)
		if cached, ok := b.cached(key); ok {
			for label, words := range cached {
				result[label] = words
			}
			continue
		}
		answer, err := b.Generator.Generate(ctx, systemPrompt, user, answerSchema)
		if err != nil {
			return nil, err
		}
		parsed, err := parseAnswer(answer, batch, allowed)
		if err != nil {
			return nil, err
		}
		b.store(key, parsed)
		for label, words := range parsed {
			result[label] = words
		}
	}
	return result, nil
}

const systemPrompt = `You connect business process labels to the words of one code base.
The labels come from a BPMN diagram and may be in any language. The vocabulary lists the words that occur in the code base's function, type and file names.
For each label, choose up to six vocabulary words that a programmer of this code base would use for the same business object, action, actor or state. Prefer the words for the object and the action. Choose only words from the vocabulary, spelled exactly as listed. Give an empty list when no word fits.`

var answerSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"labels": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"index": map[string]any{"type": "integer"},
					"words": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
				"required": []string{"index", "words"},
			},
		},
	},
	"required": []string{"labels"},
}

func userPrompt(vocabulary, labels []string) string {
	var b strings.Builder
	b.WriteString("Vocabulary: ")
	b.WriteString(strings.Join(vocabulary, ", "))
	b.WriteString("\n\nLabels:\n")
	for i, label := range labels {
		fmt.Fprintf(&b, "%d. %s\n", i+1, label)
	}
	b.WriteString("\nAnswer with one entry per label, using the label's number as index.")
	return b.String()
}

func parseAnswer(answer string, labels []string, allowed map[string]bool) (map[string][]string, error) {
	var decoded struct {
		Labels []struct {
			Index int      `json:"index"`
			Words []string `json:"words"`
		} `json:"labels"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(answer)), &decoded); err != nil {
		return nil, fmt.Errorf("decode model answer: %w", err)
	}
	result := map[string][]string{}
	for _, entry := range decoded.Labels {
		if entry.Index < 1 || entry.Index > len(labels) {
			continue
		}
		label := labels[entry.Index-1]
		for _, word := range entry.Words {
			word = strings.ToLower(strings.TrimSpace(word))
			if !allowed[word] || contains(result[label], word) || len(result[label]) == defaultMaxWordsPerLabel {
				continue
			}
			result[label] = append(result[label], word)
		}
	}
	return result, nil
}

// Labels returns the BPMN texts retrieval reads for a change: the changed
// elements' names, states and documentation, the process name, the
// neighbouring activities and the activities around an invisible task.
func Labels(change domain.Change) []string {
	var raw []string
	for _, element := range []*domain.Element{change.OldElement, change.NewElement} {
		if element == nil {
			continue
		}
		raw = append(raw, element.Name, element.State, element.Documentation)
		raw = append(raw, element.DataRequirements...)
	}
	if c := change.Context; c != nil {
		raw = append(raw, c.ProcessName)
		raw = append(raw, c.InvisibleTaskTerms()...)
		raw = append(raw, c.CalledProcessTerms()...)
		for _, element := range append(append([]domain.ElementContext{}, c.Predecessors...), c.Successors...) {
			raw = append(raw, element.Name)
		}
		for _, branch := range c.BranchChanges {
			raw = append(raw, branch.OldCondition, branch.NewCondition, branch.OldLabel, branch.NewLabel)
		}
	}
	var labels []string
	seen := map[string]bool{}
	for _, text := range raw {
		text = strings.Join(strings.Fields(text), " ")
		if runes := []rune(text); len(runes) > labelRunes {
			text = string(runes[:labelRunes])
		}
		if !hasLetter(text) || seen[text] {
			continue
		}
		seen[text] = true
		labels = append(labels, text)
	}
	return labels
}

// Vocabulary returns the words of the repository's symbol, receiver and file
// names, and of the names declared in files indexed as text (DeclaredNames). Words found in more than maxShare of the files, short words and
// programming keywords are left out; the most widely used of the rest are
// kept up to limit, then sorted.
func Vocabulary(artifacts []domain.Artifact, maxShare float64, limit int) []string {
	files := map[string]bool{}
	frequency := map[string]map[string]bool{}
	add := func(file, text string) {
		for _, word := range textutil.Tokenize(text) {
			if len(word) < 3 || !hasLetter(word) || isDigits(word) || codeWords[word] {
				continue
			}
			if frequency[word] == nil {
				frequency[word] = map[string]bool{}
			}
			frequency[word][file] = true
		}
	}
	for _, artifact := range artifacts {
		files[artifact.File] = true
		add(artifact.File, artifact.Symbol.Name)
		add(artifact.File, artifact.Symbol.Receiver)
		base := path.Base(artifact.File)
		add(artifact.File, strings.TrimSuffix(base, path.Ext(base)))
		add(artifact.File, path.Base(path.Dir(artifact.File)))
		if artifact.Symbol.Name == "" {
			for _, name := range DeclaredNames(artifact.Content) {
				add(artifact.File, name)
			}
		}
	}
	type entry struct {
		word  string
		files int
	}
	var entries []entry
	for word, in := range frequency {
		if len(files) >= 10 && float64(len(in)) > maxShare*float64(len(files)) {
			continue
		}
		entries = append(entries, entry{word, len(in)})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].files != entries[j].files {
			return entries[i].files > entries[j].files
		}
		return entries[i].word < entries[j].word
	})
	if len(entries) > limit {
		entries = entries[:limit]
	}
	words := make([]string, len(entries))
	for i, e := range entries {
		words[i] = e.word
	}
	sort.Strings(words)
	return words
}

// declarationPatterns find the names a file declares in languages the Go
// parser does not read: functions, classes, interfaces, types and enums
// (TypeScript, JavaScript, Python, Java, C#, Kotlin, Rust, PHP), functions
// assigned to a constant (React components, handlers) and SQL tables, views
// and routines. Plain variables, fields and constants are not declarations
// here, the same as on the Go side.
var declarationPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\b(?:function|class|interface|type|enum|def|fn|fun|struct|trait|record)\s+([A-Za-z_$][\w$]*)`),
	regexp.MustCompile(`\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?::[^=;]+)?=\s*(?:async\s+)?(?:function\b|\([^()]*\)\s*(?::[^=]+)?=>|[A-Za-z_$][\w$]*\s*=>)`),
	regexp.MustCompile(`\b(?:public|private|protected|internal)\s+(?:(?:static|async|override|virtual|abstract|final)\s+)*[\w<>\[\],.?]+\s+([A-Za-z_]\w*)\s*\(`),
	regexp.MustCompile(`(?i)\bcreate\s+(?:or\s+replace\s+)?(?:table|view|function|procedure|type)\s+(?:if\s+not\s+exists\s+)?(?:\w+\.)?"?(\w+)`),
}

// DeclaredNames returns the declared names in a piece of source text, in
// order of appearance and without repeats.
func DeclaredNames(content string) []string {
	var names []string
	seen := map[string]bool{}
	for _, pattern := range declarationPatterns {
		for _, match := range pattern.FindAllStringSubmatch(content, -1) {
			if name := match[1]; !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return names
}

// codeWords are programming keywords and plumbing words that name no business
// concept in any repository.
var codeWords = map[string]bool{
	"func": true, "function": true, "const": true, "var": true, "let": true, "type": true, "interface": true,
	"struct": true, "class": true, "return": true, "nil": true, "null": true, "true": true, "false": true,
	"string": true, "int": true, "bool": true, "error": true, "err": true, "ctx": true, "context": true,
	"get": true, "set": true, "new": true, "the": true, "and": true, "for": true, "with": true, "from": true,
	"index": true, "main": true, "init": true, "test": true, "tests": true, "spec": true, "mock": true,
	"src": true, "lib": true, "app": true, "internal": true, "pkg": true, "cmd": true, "util": true,
	"utils": true, "helper": true, "helpers": true, "impl": true, "default": true, "props": true,
	"tsx": true, "jsx": true, "json": true, "http": true, "api": true,
}

func (b *Bridge) cached(key string) (map[string][]string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if value, ok := b.cache[key]; ok {
		return value, true
	}
	if b.Store == nil {
		return nil, false
	}
	value, ok := b.Store.Load(key)
	if ok {
		b.remember(key, value)
	}
	return value, ok
}

func (b *Bridge) store(key string, value map[string][]string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.remember(key, value)
	if b.Store != nil {
		if err := b.Store.Save(key, value); err != nil && b.OnStoreError != nil {
			b.OnStoreError(err)
		}
	}
}

func (b *Bridge) remember(key string, value map[string][]string) {
	if b.cache == nil {
		b.cache = map[string]map[string][]string{}
	}
	b.cache[key] = value
}

func cacheKey(model, prompt string) string {
	sum := sha256.Sum256([]byte(Version + "\x00" + model + "\x00" + systemPrompt + "\x00" + prompt))
	return hex.EncodeToString(sum[:])
}

func (b *Bridge) maxVocabulary() int {
	if b.MaxVocabulary > 0 {
		return b.MaxVocabulary
	}
	return defaultMaxVocabulary
}

func (b *Bridge) maxTermsPerChange() int {
	if b.MaxTermsPerChange > 0 {
		return b.MaxTermsPerChange
	}
	return defaultMaxTermsPerChange
}

func (b *Bridge) maxDocumentShare() float64 {
	if b.MaxDocumentShare > 0 {
		return b.MaxDocumentShare
	}
	return defaultMaxDocumentShare
}

func hasLetter(s string) bool {
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 127 {
			return true
		}
	}
	return false
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
