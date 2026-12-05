package planning

import (
	"runtime/debug"
	"sort"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

// RunProvenance records immutable build, repository, model, sampling, and
// pattern-detector metadata on exported ChangePlans so every evaluation artifact
// can be traced to the exact Mapper commit and case-study snapshot.
type RunProvenance struct {
	MapperCommit       string   `json:"mapper_commit,omitempty"`
	MapperDirty        string   `json:"mapper_dirty"`
	MapperBuildSource  string   `json:"mapper_build_source"`
	RepositoryRevision string   `json:"repository_revision,omitempty"`
	PlanningProtocol   string   `json:"planning_protocol,omitempty"`
	ReviewMode         string   `json:"review_mode,omitempty"`
	ModelDigest        string   `json:"model_digest,omitempty"`
	Seed               *int     `json:"seed,omitempty"`
	ActiveDetectors    []string `json:"active_detectors"`
	// PatternRules is "off" for ablation runs without pattern detectors.
	PatternRules string `json:"pattern_rules,omitempty"`
	// AnalystParallel is the number of BPMN changes analysed at once (file
	// strategy); empty means sequential.
	AnalystParallel int `json:"analyst_parallel,omitempty"`
	// Strategy is the Ultra Light strategy (detailed, standard or fast).
	Strategy string `json:"strategy,omitempty"`
}

// ModelProvenanceProvider is optionally implemented by AgentModel adapters to
// expose the pinned model digest and effective sampling seed.
type ModelProvenanceProvider interface {
	ModelProvenance() (digest string, seed *int)
}

// PlanningContractDigest returns a deterministic hash of the planning engine's
// protocol versions and role instructions so prompt_version changes whenever
// planning contracts change.
func PlanningContractDigest() string {
	return agentDigest([]any{
		"planning-contract-v1",
		AgentProtocolVersion,
		FocusedProtocolVersion,
		UltraLightChangeProtocol,
		UltraLightFileProtocol,
		UltraLightFastProtocol,
		AgentInstructions(Analyst),
		AgentInstructions(Planner),
		AgentInstructions(Reviewer),
	})[:16]
}

// ActivePatternDetectors reports which structural BPMN pattern detectors fire
// on pc. An empty slice indicates a general BPMN change with no specialized
// pattern detector active.
func ActivePatternDetectors(pc *domain.ProcessContext) []string {
	out := []string{}
	if pc == nil {
		return out
	}
	if hasEveryZeroDifference(pc, ChangeInput{}) {
		out = append(out, "skip_zero_bypass")
	}
	if hasClientOnlyRetryLoop(pc) {
		out = append(out, "redo_client_retry")
	}
	if hasServerOnlyCrossBranchSwitch(pc) {
		out = append(out, "switch_server_commit")
	}
	if hasHTTPBoundaryRejectionSwitch(pc) {
		out = append(out, "switch_http_boundary")
	}
	if hasCrossRequestStoredRouteNFC(pc) {
		out = append(out, "nfc_stored_route")
	}
	sort.Strings(out)
	return out
}

// Mapper build-identity values. Dirty is a tri-state string because `go run`
// and `go test` binaries carry no vcs stamp: an unstamped build must never be
// mistaken for a clean commit.
const (
	MapperDirtyTrue    = "true"
	MapperDirtyFalse   = "false"
	MapperDirtyUnknown = "unknown"

	MapperBuildStamped      = "go-build-vcs"
	MapperBuildHeadFallback = "git-head-fallback"
	MapperBuildUnidentified = "unidentified"
)

// MapperBuild identifies the running Mapper binary.
type MapperBuild struct {
	Commit string
	Dirty  string
	Source string
}

// StampedMapperBuild reads vcs.revision and vcs.modified embedded by `go build`.
// Without a stamp it reports Dirty=unknown; the caller may fill Commit from a
// .git/HEAD fallback (outside this I/O-free package) but must keep Dirty unknown.
func StampedMapperBuild() MapperBuild {
	build := MapperBuild{Dirty: MapperDirtyUnknown, Source: MapperBuildUnidentified}
	info, ok := debug.ReadBuildInfo()
	if !ok || info == nil {
		return build
	}
	modified := ""
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			build.Commit = strings.TrimSpace(s.Value)
		case "vcs.modified":
			modified = strings.TrimSpace(s.Value)
		}
	}
	if build.Commit == "" {
		return build
	}
	build.Source = MapperBuildStamped
	switch modified {
	case "true":
		build.Dirty = MapperDirtyTrue
	case "false":
		build.Dirty = MapperDirtyFalse
	}
	return build
}

// BuildRunProvenance constructs a RunProvenance manifest for an agent session
// or exported ChangePlan without mutating bundle or ContextID. detectedRevision
// is used only when the bundle carries no repository revision.
func BuildRunProvenance(build MapperBuild, detectedRevision string, bundle EvidenceBundle, mode string, model AgentModel) *RunProvenance {
	repoRev := strings.TrimSpace(bundle.Repository.Revision)
	if repoRev == "" || repoRev == "unspecified" {
		if detected := strings.TrimSpace(detectedRevision); detected != "" {
			repoRev = detected
		}
	}
	dirty := build.Dirty
	if dirty != MapperDirtyTrue && dirty != MapperDirtyFalse {
		dirty = MapperDirtyUnknown
	}
	source := build.Source
	if source == "" {
		source = MapperBuildUnidentified
	}
	var digest string
	var seed *int
	if model != nil {
		if mp, ok := model.(ModelProvenanceProvider); ok {
			digest, seed = mp.ModelProvenance()
		}
	}
	protocol := AgentProtocolVersion
	switch mode {
	case "ultra-light":
		protocol = UltraLightChangeProtocol
	case "light":
		protocol = "focused-light-v2-source-roles"
	case "focused":
		protocol = FocusedProtocolVersion
	}
	return &RunProvenance{
		MapperCommit:       build.Commit,
		MapperDirty:        dirty,
		MapperBuildSource:  source,
		RepositoryRevision: repoRev,
		PlanningProtocol:   protocol,
		ReviewMode:         mode,
		ModelDigest:        digest,
		Seed:               seed,
		ActiveDetectors:    ActivePatternDetectors(bundle.ProcessContext),
		PatternRules:       patternRulesLabel(bundle.ProcessContext),
	}
}

func patternRulesLabel(pc *domain.ProcessContext) string {
	if patternRulesDisabled(pc) {
		return "off"
	}
	return ""
}
