package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/diff"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/index"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/ingest"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/mapping"
)

type Request struct {
	RepositoryPath    string                `json:"repository_path"`
	OldBPMNPath       string                `json:"old_bpmn_path"`
	NewBPMNPath       string                `json:"new_bpmn_path"`
	RepositoryName    string                `json:"repository_name,omitempty"`
	Revision          string                `json:"revision,omitempty"`
	Method            domain.AnalysisMethod `json:"method,omitempty"`
	MappingConfigPath string                `json:"mapping_config_path,omitempty"`
	Ingest            ingest.Options        `json:"ingest,omitempty"`
	Retrieval         mapping.Options       `json:"retrieval,omitempty"`
	// MultiLevel links the diagram to the repository's other process models
	// through callActivity calledElement (L1 -> L2 -> L3). Off keeps the
	// single before/after analysis unchanged.
	MultiLevel bool `json:"multi_level,omitempty"`
	// RelatedBPMNPaths are other levels of the same process tree uploaded
	// with the analysis (for example the L3 models an L2 diagram calls).
	// They take precedence over repository models; MultiLevel is required.
	RelatedBPMNPaths []string `json:"related_bpmn_paths,omitempty"`
}

// QueryBridge annotates changes with code-vocabulary terms (BridgeTerms) and
// returns warnings plus method metadata. It must not fail the analysis.
type QueryBridge interface {
	Annotate(context.Context, []domain.Change, []domain.Artifact) ([]domain.Warning, map[string]string)
}

type Analyzer struct {
	// ConditionDeltaQueries annotates changed condition words for offline query studies.
	ConditionDeltaQueries bool
	IncludeSourceCallers  bool
	SourceCallers         func(domain.Change, []domain.Artifact) []domain.RelatedFile
	// Hierarchy optionally links multi-level BPMN (for example L1 -> L2 -> L3)
	// through repository process models. It annotates changed callActivities,
	// returns the diagram's placement, warnings and an identity that changes
	// when the scanned models change. It runs only for Request.MultiLevel.
	Hierarchy func(root string, related []string, oldGraph, newGraph *domain.Graph, changes []domain.Change, inputs ...string) (*domain.ProcessHierarchy, []domain.Warning, string)
	// BaselineContextHops enables bounded research-only context expansion. Zero is production.
	BaselineContextHops int
	// InvisibleTaskContext labels invisible prime tasks (skip, redo, switch)
	// drawn as direct flows or τ tasks, and adds the activities around them
	// to retrieval and planning context.
	InvisibleTaskContext bool
	// QueryBridge maps the changes' BPMN labels to the repository's code
	// words before retrieval. Nil leaves retrieval unchanged.
	QueryBridge QueryBridge
	// PairedFiles adds, ahead of source callers, files paired with a ranked
	// file (a test and the code it tests). Nil adds none.
	PairedFiles func(domain.Change, []domain.Artifact) []domain.RelatedFile
	// PairedFilePolicy names the PairedFiles rule in the method metadata.
	PairedFilePolicy string
	Resolver         mapping.Resolver
	// Indexers optionally supplies language adapters at the composition boundary.
	Indexers *index.Registry
}

func (analyzer Analyzer) Analyze(ctx context.Context, request Request) (domain.Report, error) {
	if err := validateRequest(request); err != nil {
		return domain.Report{}, err
	}
	method := request.Method
	if method == "" {
		method = domain.MethodHybrid
	}
	request.Method = method
	if analyzer.Resolver == nil {
		return domain.Report{}, errors.New("analysis strategy resolver is not configured")
	}
	strategy, methodConfig, err := analyzer.Resolver.Resolve(method, request.MappingConfigPath)
	if err != nil {
		return domain.Report{}, err
	}
	ingestOptions := request.Ingest.Normalized()
	ingestOptions.Ignore = append([]string(nil), request.Ingest.Ignore...)
	ingestOptions.Ignore = appendInputExclusions(request.RepositoryPath, ingestOptions.Ignore, request.OldBPMNPath, request.NewBPMNPath, request.MappingConfigPath)
	inventory, err := ingest.Build(ctx, request.RepositoryPath, ingestOptions)
	if err != nil {
		return domain.Report{}, fmt.Errorf("inventory repository: %w", err)
	}
	oldData, err := readBPMN(request.OldBPMNPath)
	if err != nil {
		return domain.Report{}, fmt.Errorf("read old BPMN: %w", err)
	}
	newData, err := readBPMN(request.NewBPMNPath)
	if err != nil {
		return domain.Report{}, fmt.Errorf("read new BPMN: %w", err)
	}
	inventory = excludeMethodInputCopies(inventory, oldData, newData, methodConfig)
	if err := ctx.Err(); err != nil {
		return domain.Report{}, err
	}
	oldGraph, err := bpmn.Parse(oldData, bpmn.Limits{})
	if err != nil {
		return domain.Report{}, fmt.Errorf("parse old BPMN: %w", err)
	}
	newGraph, err := bpmn.Parse(newData, bpmn.Limits{})
	if err != nil {
		return domain.Report{}, fmt.Errorf("parse new BPMN: %w", err)
	}
	registry := index.DefaultRegistry()
	if analyzer.Indexers != nil {
		registry = *analyzer.Indexers
	}
	indexed := registry.Build(inventory)
	artifacts, indexWarnings := indexed.Artifacts, indexed.Warnings
	changes := diff.Compare(oldGraph, newGraph)
	if analyzer.InvisibleTaskContext {
		diff.AnnotateInvisibleTasks(oldGraph, newGraph, changes)
	}
	if analyzer.BaselineContextHops < 0 || analyzer.BaselineContextHops > 4 {
		return domain.Report{}, errors.New("baseline context hops must be between zero and four")
	}
	if analyzer.BaselineContextHops > 0 {
		diff.ExpandBaselineContext(oldGraph, newGraph, changes, analyzer.BaselineContextHops)
	}
	if analyzer.ConditionDeltaQueries {
		diff.AnnotateConditionDelta(oldGraph, newGraph, changes)
	}
	var processHierarchy *domain.ProcessHierarchy
	var hierarchyWarnings []domain.Warning
	hierarchyDigest := ""
	if request.MultiLevel {
		if analyzer.Hierarchy == nil {
			return domain.Report{}, errors.New("multi-level BPMN resolver is not configured")
		}
		processHierarchy, hierarchyWarnings, hierarchyDigest = analyzer.Hierarchy(inventory.Root, request.RelatedBPMNPaths, oldGraph, newGraph, changes, request.OldBPMNPath, request.NewBPMNPath)
	}
	var bridgeWarnings []domain.Warning
	var bridgeMetadata map[string]string
	if analyzer.QueryBridge != nil {
		bridgeWarnings, bridgeMetadata = analyzer.QueryBridge.Annotate(ctx, changes, artifacts)
		if err := ctx.Err(); err != nil {
			return domain.Report{}, err
		}
	}
	changes, retrievalWarnings, err := attachPrimaryChanges(ctx, strategy, changes, artifacts, request.Retrieval)
	if err != nil {
		return domain.Report{}, fmt.Errorf("apply %s mapping: %w", method, err)
	}
	retrievalWarnings = append(retrievalWarnings, bridgeWarnings...)
	if analyzer.IncludeSourceCallers {
		if analyzer.SourceCallers == nil {
			return domain.Report{}, errors.New("source-caller resolver is not configured")
		}
		for i := range changes {
			if err := ctx.Err(); err != nil {
				return domain.Report{}, err
			}
			ranked := map[string]int{}
			for position, candidate := range changes[i].Impacts {
				if ranked[candidate.File] == 0 {
					ranked[candidate.File] = position + 1
				}
			}
			for _, file := range analyzer.SourceCallers(changes[i], artifacts) {
				file.RankedPosition = ranked[file.File]
				changes[i].RelatedFiles = append(changes[i].RelatedFiles, file)
			}
		}
	}
	if analyzer.PairedFiles != nil {
		for i := range changes {
			paired := analyzer.PairedFiles(changes[i], artifacts)
			if len(paired) > 0 {
				changes[i].RelatedFiles = append(paired, changes[i].RelatedFiles...)
			}
		}
	}
	name := strings.TrimSpace(request.RepositoryName)
	if name == "" {
		name = filepath.Base(inventory.Root)
	}
	revision := strings.TrimSpace(request.Revision)
	if revision == "" {
		if detected := ingest.DetectGitRevision(inventory.Root); detected != "" {
			revision = detected
		} else {
			revision = "unspecified"
		}
	}
	warnings := make([]domain.Warning, 0, len(inventory.Warnings)+len(indexWarnings)+len(retrievalWarnings))
	for _, warning := range inventory.Warnings {
		warnings = append(warnings, domain.Warning{Code: "INGEST_SKIPPED", Message: warning})
	}
	for _, warning := range indexWarnings {
		warnings = append(warnings, domain.Warning{Code: "INDEX_FALLBACK", Message: warning})
	}
	warnings = append(warnings, retrievalWarnings...)
	warnings = append(warnings, hierarchyWarnings...)
	for _, candidate := range diff.NonFreeChoiceCandidates(oldGraph, newGraph) {
		warnings = append(warnings, domain.Warning{Code: "NFC_CANDIDATE", Message: candidate.Message()})
	}
	for _, item := range []struct {
		name  string
		graph *domain.Graph
	}{{"baseline", oldGraph}, {"changed", newGraph}} {
		for _, warning := range item.graph.Warnings {
			warnings = append(warnings, domain.Warning{Code: "BPMN_PARTIAL_SUPPORT", Message: item.name + ": " + warning})
		}
	}
	sort.Slice(warnings, func(i, j int) bool {
		if warnings[i].Code != warnings[j].Code {
			return warnings[i].Code < warnings[j].Code
		}
		return warnings[i].Message < warnings[j].Message
	})
	fingerprint := inputFingerprint(name, revision, oldData, newData, inventory, request.Ingest)
	var methodMetadata map[string]string
	if provider, ok := strategy.(mapping.MetadataProvider); ok {
		methodMetadata = provider.MethodMetadata()
	}
	if methodMetadata == nil {
		methodMetadata = make(map[string]string)
	}
	methodMetadata["change_policy"] = "gateway-condition-flow-grouping-v6-reroute-context"
	if analyzer.IncludeSourceCallers {
		methodMetadata["source_caller_policy"] = "top5-unique-name2-reverse3-cap128-related3-v1"
	}
	if analyzer.InvisibleTaskContext {
		methodMetadata["invisible_task_policy"] = diff.InvisibleRuleVersion()
	}
	for key, value := range bridgeMetadata {
		methodMetadata[key] = value
	}
	if analyzer.PairedFiles != nil {
		methodMetadata["paired_file_policy"] = analyzer.PairedFilePolicy
	}
	if analyzer.ConditionDeltaQueries {
		methodMetadata["condition_query_policy"] = "per-flow-token-delta-gateway-label-v1-full-fallback"
	}
	if analyzer.BaselineContextHops > 0 {
		methodMetadata["baseline_context_policy"] = fmt.Sprintf("nearest-existing-task-v1-hops%d-cap128-anchors2", analyzer.BaselineContextHops)
	}
	if hierarchyDigest != "" {
		methodMetadata["process_hierarchy"] = hierarchyDigest
	}
	if len(oldGraph.Warnings) > 0 || len(newGraph.Warnings) > 0 {
		methodMetadata["bpmn_capability_policy"] = "partial-semantics-diagnostics-v1"
	}
	if method != domain.MethodConfiguration {
		if methodMetadata == nil {
			methodMetadata = make(map[string]string)
		}
		methodMetadata["flow_label_policy"] = "explicit-condition-direct-source-reference-v1"
	}
	methodIdentity := methodConfig
	if len(methodMetadata) > 0 {
		methodIdentity, _ = json.Marshal(struct {
			Resolver []byte            `json:"resolver"`
			Runtime  map[string]string `json:"runtime"`
		}{methodConfig, methodMetadata})
	}
	return domain.Report{
		SourceAnalysis:   indexed.Files,
		AnalysisID:       analysisID(fingerprint, request, methodIdentity, registry.Identity()),
		InputFingerprint: fingerprint,
		Method:           method, MethodMetadata: methodMetadata,
		Repository: domain.Repository{Name: name, Revision: revision},
		Changes:    changes, Warnings: warnings,
		Hierarchy: processHierarchy,
	}, nil
}

// excludeMethodInputCopies removes byte-identical copies of inference inputs
// from the retrieval corpus. This complements path exclusion when the web
// adapter stores uploaded BPMN documents outside the analyzed repository.
func excludeMethodInputCopies(inventory ingest.Inventory, inputs ...[]byte) ingest.Inventory {
	hashes := make(map[[sha256.Size]byte]bool, len(inputs))
	for _, input := range inputs {
		if len(input) > 0 {
			hashes[sha256.Sum256(input)] = true
		}
	}
	if len(hashes) == 0 {
		return inventory
	}
	allowed := make([]ingest.File, 0, len(inventory.Files))
	for _, file := range inventory.Files {
		if hashes[sha256.Sum256(file.Content)] {
			inventory.Bytes -= int64(len(file.Content))
			inventory.Warnings = append(inventory.Warnings, "skipped method input copy: "+file.RelativePath)
			continue
		}
		allowed = append(allowed, file)
	}
	inventory.Files = allowed
	sort.Strings(inventory.Warnings)
	return inventory
}

func validateRequest(request Request) error {
	if strings.TrimSpace(request.RepositoryPath) == "" || strings.TrimSpace(request.OldBPMNPath) == "" || strings.TrimSpace(request.NewBPMNPath) == "" {
		return errors.New("repository, old BPMN, and new BPMN paths are required")
	}
	method := request.Method
	if method == "" {
		method = domain.MethodHybrid
	}
	if !method.Valid() {
		return fmt.Errorf("unsupported analysis method %q", method)
	}
	if method == domain.MethodConfiguration && strings.TrimSpace(request.MappingConfigPath) == "" {
		return errors.New("mapping configuration path is required for configuration method")
	}
	if method != domain.MethodConfiguration && strings.TrimSpace(request.MappingConfigPath) != "" {
		return errors.New("mapping configuration is only valid for configuration method")
	}
	if len(request.RelatedBPMNPaths) > 0 && !request.MultiLevel {
		return errors.New("related BPMN levels require multi-level analysis")
	}
	if len(request.RelatedBPMNPaths) > MaxRelatedBPMN {
		return fmt.Errorf("at most %d related BPMN levels are allowed", MaxRelatedBPMN)
	}
	return nil
}

// MaxRelatedBPMN bounds the related levels uploaded with one analysis.
const MaxRelatedBPMN = 16

func inputFingerprint(name, revision string, oldData, newData []byte, inventory ingest.Inventory, options ingest.Options) string {
	options = options.Normalized()
	hash := sha256.New()
	writeHash(hash, []byte(name))
	writeHash(hash, []byte(revision))
	writeHash(hash, oldData)
	writeHash(hash, newData)
	for _, file := range inventory.Files {
		writeHash(hash, []byte(file.RelativePath))
		writeHash(hash, file.Content)
	}
	options.Ignore = append([]string(nil), options.Ignore...)
	sort.Strings(options.Ignore)
	encoded, _ := json.Marshal(options)
	writeHash(hash, encoded)
	return hex.EncodeToString(hash.Sum(nil)[:16])
}

func analysisID(fingerprint string, request Request, methodConfig []byte, indexIdentity string) string {
	hash := sha256.New()
	writeHash(hash, []byte(indexIdentity))
	writeHash(hash, []byte("engine-3.5k-activity-type-diff"))
	writeHash(hash, []byte(fingerprint))
	writeHash(hash, []byte(request.Method))
	writeHash(hash, methodConfig)
	encoded, _ := json.Marshal(request.Retrieval)
	writeHash(hash, encoded)
	return hex.EncodeToString(hash.Sum(nil)[:16])
}

type hashWriter interface{ Write([]byte) (int, error) }

func writeHash(hash hashWriter, value []byte) {
	_, _ = hash.Write([]byte(fmt.Sprintf("%d:", len(value))))
	_, _ = hash.Write(value)
}
