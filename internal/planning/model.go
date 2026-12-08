package planning

import (
	"context"
	"sort"
	"time"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
)

const BundleVersion = "1"

type Verdict string

const (
	VerdictRelevant Verdict = "RELEVANT"
	VerdictWeak     Verdict = "WEAK"
	VerdictReject   Verdict = "REJECT"
)

type Status string

const (
	StatusDisabled    Status = "DISABLED"
	StatusComplete    Status = "COMPLETE"
	StatusNeedsReview Status = "NEEDS_REVIEW"
)

type Limits struct {
	CandidatesPerChange  int
	RelatedPerChange     int
	EvidencePerCandidate int
	ExcerptRunes         int
	GroupGatewayChanges  bool
	GroupGatewayBranches bool
	// GroupRetargetFlows folds an existing flow whose only change is a new
	// target that was itself added into that added element's unit. Opt-in.
	GroupRetargetFlows bool
	// DisablePatternRules marks the bundle's process context for an
	// ablation run without pattern-specific detectors and guards.
	DisablePatternRules bool
	// PairedPerChange admits up to this many "paired-file" related files
	// (the test of a ranked code file, the code of a ranked test) to a change
	// even when RelatedPerChange admits none, so a test reaches the Analyst
	// together with the code it tests. PairedPlacement chooses where they go.
	PairedPerChange int
	PairedPlacement PairedPlacement
}

// PairedPlacement places a paired file in a change's candidate list.
type PairedPlacement int

const (
	// PairedAppend puts paired files after the ranked candidates.
	PairedAppend PairedPlacement = iota
	// PairedAfterSeed puts each paired file right after its ranked partner.
	PairedAfterSeed
)

func DefaultLimits() Limits {
	return Limits{CandidatesPerChange: 10, RelatedPerChange: 3, EvidencePerCandidate: 8, ExcerptRunes: 240}
}

type EvidenceItem struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Location string `json:"location"`
	Excerpt  string `json:"excerpt"`
}

type Candidate struct {
	File            string                `json:"file"`
	Symbol          string                `json:"symbol,omitempty"`
	Module          string                `json:"module"`
	Layer           string                `json:"layer"`
	SuggestedAction domain.RequiredAction `json:"suggested_action"`
	RetrievalScore  *float64              `json:"retrieval_score,omitempty"`
	Origin          string                `json:"origin,omitempty"`
	// PairedWith names the ranked file a "paired-file" candidate belongs to
	// (its code or its test).
	PairedWith string         `json:"paired_with,omitempty"`
	Evidence   []EvidenceItem `json:"evidence"`
}

type ChangeInput struct {
	SupportingFlowIDs []string              `json:"supporting_flow_ids,omitempty"`
	Before            *ElementInput         `json:"before,omitempty"`
	After             *ElementInput         `json:"after,omitempty"`
	BranchChanges     []domain.BranchChange `json:"branch_changes,omitempty"`
	ContextTruncated  bool                  `json:"context_truncated,omitempty"`
	ContextIncomplete bool                  `json:"context_incomplete,omitempty"`
	ChangeType        domain.ChangeType     `json:"change_type"`
	ElementID         string                `json:"element_id"`
	ElementName       string                `json:"element_name,omitempty"`
	Reason            string                `json:"reason,omitempty"`
	// CalledProcess is the repository process a changed callActivity invokes
	// (multi-level BPMN); nil for other elements.
	CalledProcess *domain.CalledProcess `json:"called_process,omitempty"`
	// InvisibleTask labels an invisible prime task (skip, redo, switch)
	// recognised by the rule book, with the activities around it.
	InvisibleTask *domain.InvisibleTask `json:"invisible_task,omitempty"`
	Candidates    []Candidate           `json:"candidates"`
}

type ElementInput struct {
	GatewayDirection string   `json:"gateway_direction,omitempty"`
	DefaultFlow      string   `json:"default_flow,omitempty"`
	AttachedToRef    string   `json:"attached_to_ref,omitempty"`
	EventDefinitions []string `json:"event_definitions,omitempty"`
	ID               string   `json:"id"`
	Name             string   `json:"name,omitempty"`
	Type             string   `json:"type"`
	Actor            string   `json:"actor,omitempty"`
	State            string   `json:"state,omitempty"`
	Documentation    string   `json:"documentation,omitempty"`
	DataRequirements []string `json:"data_requirements,omitempty"`
}

type RepositoryOverview struct {
	File      string `json:"file"`
	Summary   string `json:"summary"`
	Truncated bool   `json:"truncated"`
}
type ReadmeInput struct {
	File      string `json:"file"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated"`
}
type EvidenceBundle struct {
	RepositoryOverview *RepositoryOverview    `json:"repository_overview,omitempty"`
	ProcessContext     *domain.ProcessContext `json:"process_context,omitempty"`
	// BranchOutcomes lists every path of the BPMN decisions near the changes
	// with its before/after status, derived from the process graphs only.
	BranchOutcomes    []string              `json:"branch_outcomes,omitempty"`
	Warnings          []domain.Warning      `json:"warnings,omitempty"`
	WarningsTruncated bool                  `json:"warnings_truncated,omitempty"`
	Version           string                `json:"version"`
	ContextID         string                `json:"context_id"`
	AnalysisID        string                `json:"analysis_id"`
	InputFingerprint  string                `json:"input_fingerprint"`
	Method            domain.AnalysisMethod `json:"method"`
	Repository        domain.Repository     `json:"repository"`
	Changes           []ChangeInput         `json:"changes"`
}

type ProviderIdentity struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	PromptVersion string `json:"prompt_version"`
}

type Policy struct {
	VerifyTimeout time.Duration
	LayerTimeout  time.Duration
	ReviewTimeout time.Duration
}

func DefaultPolicy() Policy {
	return Policy{VerifyTimeout: 45 * time.Second, LayerTimeout: 90 * time.Second, ReviewTimeout: 60 * time.Second}
}

type CandidateDecision struct {
	ChangeType  domain.ChangeType `json:"change_type"`
	ElementID   string            `json:"element_id"`
	File        string            `json:"file"`
	Symbol      string            `json:"symbol,omitempty"`
	Verdict     Verdict           `json:"verdict"`
	Rationale   string            `json:"rationale"`
	EvidenceIDs []string          `json:"evidence_ids"`
}

type VerificationRequest struct {
	Change ChangeInput `json:"change"`
}

type VerificationResponse struct {
	RepositorySummary string              `json:"repository_summary,omitempty"`
	Decisions         []CandidateDecision `json:"decisions"`
}

type LayerPlanningRequest struct {
	Layer     string              `json:"layer"`
	Bundle    EvidenceBundle      `json:"bundle"`
	Decisions []CandidateDecision `json:"decisions"`
}

type FilePlan struct {
	CurrentBehavior  string                `json:"current_behavior,omitempty"`
	TargetBehavior   string                `json:"target_behavior,omitempty"`
	DesignRationale  string                `json:"design_rationale,omitempty"`
	Assumptions      []string              `json:"assumptions,omitempty"`
	ChangeType       domain.ChangeType     `json:"change_type"`
	ElementID        string                `json:"element_id"`
	File             string                `json:"file"`
	Symbol           string                `json:"symbol,omitempty"`
	Module           string                `json:"module"`
	Layer            string                `json:"layer"`
	Action           domain.RequiredAction `json:"action"`
	Summary          string                `json:"summary"`
	Steps            []string              `json:"steps"`
	ProposedChanges  []string              `json:"proposed_changes,omitempty"`
	AcceptanceChecks []string              `json:"acceptance_checks,omitempty"`
	EvidenceIDs      []string              `json:"evidence_ids"`
}

type LayerPlanningResponse struct {
	Plans []FilePlan `json:"plans"`
}

type ReviewRequest struct {
	Bundle EvidenceBundle `json:"bundle"`
	Draft  []FilePlan     `json:"draft"`
}

type ReviewResponse struct {
	Approved bool       `json:"approved"`
	Issues   []string   `json:"issues"`
	Revised  []FilePlan `json:"revised,omitempty"`
}

type ChangeCoverage struct {
	ElementName string            `json:"element_name,omitempty"`
	ChangeType  domain.ChangeType `json:"change_type"`
	ElementID   string            `json:"element_id"`
	Relevant    int               `json:"relevant"`
	Weak        int               `json:"weak"`
	Rejected    int               `json:"rejected"`
	Plans       int               `json:"plans"`
	Status      string            `json:"status"`
}
type ChangePlan struct {
	Provenance       *RunProvenance      `json:"provenance,omitempty"`
	ReviewFindings   []FileReviewFinding `json:"review_findings,omitempty"`
	ChangeCoverage   []ChangeCoverage    `json:"change_coverage,omitempty"`
	FullReview       *FullReviewProgress `json:"full_review,omitempty"`
	Version          string              `json:"version"`
	PlanID           string              `json:"plan_id"`
	AnalysisID       string              `json:"analysis_id"`
	InputFingerprint string              `json:"input_fingerprint"`
	ContextID        string              `json:"context_id"`
	Provider         ProviderIdentity    `json:"provider"`
	Status           Status              `json:"status"`
	Plans            []FilePlan          `json:"plans"`
	ReviewIssues     []string            `json:"review_issues"`
}

type PlanSummary struct {
	PlanID     string           `json:"plan_id"`
	AnalysisID string           `json:"analysis_id"`
	ContextID  string           `json:"context_id"`
	Provider   ProviderIdentity `json:"provider"`
	Status     Status           `json:"status"`
	Files      int              `json:"files"`
}

func Summarize(plan ChangePlan) PlanSummary {
	return PlanSummary{
		PlanID: plan.PlanID, AnalysisID: plan.AnalysisID, ContextID: plan.ContextID,
		Provider: plan.Provider, Status: plan.Status, Files: len(ProposedFiles(plan.Plans)),
	}
}

// ProposedFiles is an unranked set of files with proposed edits. A source-backed
// NO_ACTION assessment is reviewed context, not a predicted changed file.
func ProposedFiles(plans []FilePlan) []string {
	seen := map[string]bool{}
	for _, p := range plans {
		if p.Action != domain.ActionNoAction && p.File != "" {
			seen[p.File] = true
		}
	}
	files := make([]string, 0, len(seen))
	for file := range seen {
		files = append(files, file)
	}
	sort.Strings(files)
	return files
}

type Provider interface {
	Identity() ProviderIdentity
	Enabled() bool
	VerifyCandidates(context.Context, VerificationRequest) (VerificationResponse, error)
	PlanLayer(context.Context, LayerPlanningRequest) (LayerPlanningResponse, error)
	ReviewPlan(context.Context, ReviewRequest) (ReviewResponse, error)
}
