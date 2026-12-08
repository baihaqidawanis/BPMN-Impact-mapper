package domain

type ChangeType string

const (
	AddTask                ChangeType = "ADD_TASK"
	RemoveTask             ChangeType = "REMOVE_TASK"
	ModifyTaskLabel        ChangeType = "MODIFY_TASK_LABEL"
	ModifyTaskType         ChangeType = "MODIFY_TASK_TYPE"
	ModifyActorRole        ChangeType = "MODIFY_ACTOR_ROLE"
	AddGateway             ChangeType = "ADD_GATEWAY"
	RemoveGateway          ChangeType = "REMOVE_GATEWAY"
	ModifyGatewayCondition ChangeType = "MODIFY_GATEWAY_CONDITION"
	ModifyGatewaySemantics ChangeType = "MODIFY_GATEWAY_SEMANTICS"
	ModifySequenceFlow     ChangeType = "MODIFY_SEQUENCE_FLOW"
	AddDataRequirement     ChangeType = "ADD_DATA_REQUIREMENT"
	RemoveDataRequirement  ChangeType = "REMOVE_DATA_REQUIREMENT"
	AddState               ChangeType = "ADD_STATE"
	ModifyTerminalOutcome  ChangeType = "MODIFY_TERMINAL_OUTCOME"
	UnresolvedMatch        ChangeType = "UNRESOLVED_MATCH"
)

type RequiredAction string

const (
	ActionAdd        RequiredAction = "ADD"
	ActionModify     RequiredAction = "MODIFY"
	ActionRemove     RequiredAction = "REMOVE"
	ActionVerify     RequiredAction = "VERIFY"
	ActionNoAction   RequiredAction = "NO_ACTION"
	ActionUnresolved RequiredAction = "UNRESOLVED"
)

type AnalysisMethod string

const (
	MethodHybrid        AnalysisMethod = "hybrid"
	MethodBM25          AnalysisMethod = "bm25"
	MethodSemantic      AnalysisMethod = "semantic"
	MethodFusion        AnalysisMethod = "fusion"
	MethodConfiguration AnalysisMethod = "configuration"
)

func (method AnalysisMethod) Valid() bool {
	switch method {
	case MethodHybrid, MethodBM25, MethodSemantic, MethodFusion, MethodConfiguration:
		return true
	default:
		return false
	}
}

type Element struct {
	ID               string   `json:"id"`
	Name             string   `json:"name,omitempty"`
	Type             string   `json:"type"`
	Actor            string   `json:"actor,omitempty"`
	State            string   `json:"state,omitempty"`
	Documentation    string   `json:"documentation,omitempty"`
	ProcessID        string   `json:"process_id,omitempty"`
	ParentID         string   `json:"parent_id,omitempty"`
	AttachedToRef    string   `json:"attached_to_ref,omitempty"`
	GatewayDirection string   `json:"gateway_direction,omitempty"`
	DefaultFlow      string   `json:"default_flow,omitempty"`
	EventDefinitions []string `json:"event_definitions,omitempty"`
	DataRequirements []string `json:"data_requirements,omitempty"`
	Incoming         []string `json:"incoming,omitempty"`
	Outgoing         []string `json:"outgoing,omitempty"`
	// CalledElement is the process ID a callActivity invokes, without any XML
	// namespace prefix. It links multi-level models (L1 -> L2 -> L3).
	CalledElement string `json:"called_element,omitempty"`
}

// ProcessRef identifies a BPMN process found among the repository's process
// models. Level is parsed from "level-N" folders or "-lN-" file names; -1
// means unknown.
type ProcessRef struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	File  string `json:"file,omitempty"`
	Level int    `json:"level"`
}

// CalledProcess is the process a changed callActivity invokes. Tasks lists the
// called process's named activities so retrieval can reach its implementation.
type CalledProcess struct {
	ProcessRef
	Resolved bool     `json:"resolved"`
	Tasks    []string `json:"tasks,omitempty"`
}

// CalledProcessTerms returns the called process name and task names when a
// changed callActivity resolves to a repository model; otherwise nil.
func (context *ChangeContext) CalledProcessTerms() []string {
	if context == nil || context.CalledProcess == nil || !context.CalledProcess.Resolved {
		return nil
	}
	terms := []string{context.CalledProcess.Name}
	return append(terms, context.CalledProcess.Tasks...)
}

// HierarchyLink is one callActivity that invokes a child process.
type HierarchyLink struct {
	Parent           ProcessRef `json:"parent"`
	CallActivityID   string     `json:"call_activity_id"`
	CallActivityName string     `json:"call_activity_name,omitempty"`
}

// ProcessHierarchy places the analysed diagram inside the repository's
// multi-level model: Paths run from the top-level process down to the direct
// parent, and Calls lists the child processes the changed diagram invokes.
type ProcessHierarchy struct {
	Process ProcessRef        `json:"process"`
	Paths   [][]HierarchyLink `json:"paths,omitempty"`
	Calls   []CalledProcess   `json:"calls,omitempty"`
	Models  int               `json:"models_scanned"`
	// Uploaded counts related-level models uploaded with the analysis.
	Uploaded int `json:"models_uploaded,omitempty"`
}

type Flow struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	SourceRef string `json:"source_ref"`
	TargetRef string `json:"target_ref"`
	Condition string `json:"condition,omitempty"`
	// Documentation is read for invisible-task context only; flow change
	// detection compares endpoints, label and condition.
	Documentation string `json:"documentation,omitempty"`
}

type Graph struct {
	ProcessNames map[string]string
	Elements     map[string]*Element
	Flows        map[string]*Flow
	Incoming     map[string][]string
	Outgoing     map[string][]string
	Warnings     []string
}

type Symbol struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Receiver  string `json:"receiver,omitempty"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
}

type Artifact struct {
	ID        string
	File      string
	Module    string
	Layer     string
	Language  string
	Symbol    Symbol
	Content   string
	Tokens    []string
	Relations []SourceRelation
}

type Evidence struct {
	Type     string `json:"type"`
	Location string `json:"location"`
	Excerpt  string `json:"excerpt"`
}

type ScoreBreakdown struct {
	EvidenceScore *float64 `json:"evidence_score,omitempty"`
	Dependency    float64  `json:"dependency,omitempty"`
	Semantic      float64  `json:"semantic,omitempty"`
	RRF           float64  `json:"rrf,omitempty"`
	TraceID       float64  `json:"trace_id"`
	Symbol        float64  `json:"symbol"`
	Path          float64  `json:"path"`
	Lexical       float64  `json:"lexical"`
	Structured    float64  `json:"structured"`
	BM25          float64  `json:"bm25"`
	Total         float64  `json:"total"`
}

type Impact struct {
	Module         string         `json:"module"`
	Layer          string         `json:"layer"`
	File           string         `json:"file"`
	Symbol         string         `json:"symbol,omitempty"`
	RequiredAction RequiredAction `json:"required_action"`
	Evidence       []Evidence     `json:"evidence"`
	ScoreBreakdown ScoreBreakdown `json:"score_breakdown"`
	Confidence     float64        `json:"confidence"`
}

type ChangePattern string

const (
	PatternInsertTask           ChangePattern = "INSERT_TASK"
	PatternRemoveTaskWithRewire ChangePattern = "REMOVE_TASK_WITH_REWIRE"
	PatternAddGatewayBranch     ChangePattern = "ADD_GATEWAY_BRANCH"
	PatternMoveTask             ChangePattern = "MOVE_TASK"
	PatternRemoveGatewayBranch  ChangePattern = "REMOVE_GATEWAY_BRANCH"
	PatternModifyGatewayBranch  ChangePattern = "MODIFY_GATEWAY_BRANCH"
)

type ElementContext struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Type string `json:"type"`
}

type ChangeContext struct {
	BranchChanges   []BranchChange   `json:"branch_changes,omitempty"`
	ConditionDelta  []string         `json:"condition_delta,omitempty"`
	BaselineAnchors []BaselineAnchor `json:"baseline_anchors,omitempty"`
	ProcessName     string           `json:"process_name,omitempty"`
	Pattern         ChangePattern    `json:"pattern"`
	Predecessors    []ElementContext `json:"predecessors,omitempty"`
	Successors      []ElementContext `json:"successors,omitempty"`
	BranchTerms     []string         `json:"branch_terms,omitempty"`
	RelatedFlowIDs  []string         `json:"related_flow_ids,omitempty"`
	// CalledProcess is set when the changed element is a callActivity whose
	// calledElement resolves to a process model in the repository.
	CalledProcess *CalledProcess `json:"called_process,omitempty"`
	// InvisibleTask is set when the change introduces an invisible prime task
	// (skip, redo or switch) recognised from the activity-graph structure.
	InvisibleTask *InvisibleTask `json:"invisible_task,omitempty"`
}

// Invisible prime task kinds (Sungkono et al.). Non-prime stacks are not
// labelled here.
const (
	InvisibleSkip   = "skip"
	InvisibleRedo   = "redo"
	InvisibleSwitch = "switch"
)

// InvisibleActivity is a named activity an invisible task routes around,
// back to, from or into. Role is skipped, repeated, from, to or before.
type InvisibleActivity struct {
	ElementContext
	Role          string `json:"role"`
	CalledElement string `json:"called_element,omitempty"`
	// CalledTasks are the task names of the process a callActivity invokes,
	// filled when multi-level BPMN resolution is enabled.
	CalledTasks []string `json:"called_tasks,omitempty"`
}

// InvisibleTask describes one invisible prime task: a direct sequence flow
// (or an unnamed / "τ" task) between a choice and a point that no named
// activity connects it to.
type InvisibleTask struct {
	Kind        string              `json:"kind"`
	Rule        string              `json:"rule"`
	FlowIDs     []string            `json:"flow_ids"`
	Source      ElementContext      `json:"source"`
	Target      ElementContext      `json:"target"`
	Description string              `json:"description,omitempty"`
	Activities  []InvisibleActivity `json:"activities,omitempty"`
}

// InvisibleTaskTerms returns the names that give an unnamed invisible task
// its meaning: the flow description, the activities around it and, when
// resolved, the tasks of called processes.
func (context *ChangeContext) InvisibleTaskTerms() []string {
	if context == nil || context.InvisibleTask == nil {
		return nil
	}
	tau := context.InvisibleTask
	terms := []string{tau.Description}
	for _, activity := range tau.Activities {
		terms = append(terms, activity.Name)
		terms = append(terms, activity.CalledTasks...)
	}
	return terms
}

type BaselineAnchor struct {
	ElementContext
	Direction string   `json:"direction"`
	Hops      int      `json:"hops"`
	FlowPath  []string `json:"flow_path"`
}

type Change struct {
	RelatedFiles     []RelatedFile  `json:"related_files,omitempty"`
	ChangeType       ChangeType     `json:"change_type"`
	OldElement       *Element       `json:"old_element"`
	NewElement       *Element       `json:"new_element"`
	PartOf           string         `json:"part_of,omitempty"`
	Impacts          []Impact       `json:"impacts"`
	UnresolvedImpact []string       `json:"unresolved_impacts"`
	Reason           string         `json:"reason,omitempty"`
	Context          *ChangeContext `json:"context,omitempty"`
	// BridgeTerms are code-vocabulary words a language model chose for the
	// change's BPMN labels (query bridge). Retrieval adds them to the query so
	// labels in another language or register still meet the code's words.
	BridgeTerms []string `json:"bridge_terms,omitempty"`
}

// RelatedFile is an unranked source association, not a proven required change.
type RelatedFile struct {
	RankedPosition int        `json:"ranked_position,omitempty"`
	File           string     `json:"file"`
	Module         string     `json:"module"`
	Layer          string     `json:"layer"`
	SeedFile       string     `json:"seed_file"`
	SeedFunction   string     `json:"seed_function"`
	Hops           int        `json:"hops"`
	Evidence       []Evidence `json:"evidence"`
	// Origin names the relation that found the file; empty means a source
	// caller.
	Origin string `json:"origin,omitempty"`
}

type BranchChange struct {
	FlowID       string `json:"flow_id"`
	OldCondition string `json:"old_condition,omitempty"`
	NewCondition string `json:"new_condition,omitempty"`
	OldLabel     string `json:"old_label,omitempty"`
	NewLabel     string `json:"new_label,omitempty"`
	OldTarget    string `json:"old_target,omitempty"`
	NewTarget    string `json:"new_target,omitempty"`
}

type Repository struct {
	Name     string `json:"name"`
	Revision string `json:"revision"`
}

type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ProcessContext is private analysis input, excluded from shareable impact reports.
type ProcessContext struct {
	Before *Graph `json:"before"`
	After  *Graph `json:"after"`
	// DisablePatternRules turns off the pattern-specific detectors and
	// guards (Skip/Redo/Switch/NFC) for ablation runs. Model prompts never
	// carry it: the LLM adapter re-creates the context from both graphs.
	DisablePatternRules bool `json:"disable_pattern_rules,omitempty"`
}
type BPMNPair struct {
	AnalysisID       string `json:"analysis_id"`
	InputFingerprint string `json:"input_fingerprint"`
	BeforeXML        string `json:"before_xml"`
	AfterXML         string `json:"after_xml"`
}
type Report struct {
	ProcessContext   *ProcessContext   `json:"-"`
	SourceAnalysis   []FileAnalysis    `json:"source_analysis,omitempty"`
	AnalysisID       string            `json:"analysis_id"`
	InputFingerprint string            `json:"input_fingerprint"`
	Method           AnalysisMethod    `json:"method"`
	MethodMetadata   map[string]string `json:"method_metadata,omitempty"`
	Repository       Repository        `json:"repository"`
	Changes          []Change          `json:"changes"`
	Warnings         []Warning         `json:"warnings"`
	// Hierarchy is set when the repository holds linked multi-level models.
	Hierarchy *ProcessHierarchy `json:"hierarchy,omitempty"`
}

type ReportSummary struct {
	ChangeLabel      string         `json:"change_label,omitempty"`
	AnalysisID       string         `json:"analysis_id"`
	InputFingerprint string         `json:"input_fingerprint"`
	Method           AnalysisMethod `json:"method"`
	Repository       Repository     `json:"repository"`
	Changes          int            `json:"changes"`
	Candidates       int            `json:"candidates"`
	Unresolved       int            `json:"unresolved"`
	Warnings         int            `json:"warnings"`
	CreatedAt        string         `json:"created_at,omitempty"`
}
