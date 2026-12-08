export type AnalysisMethod = "hybrid" | "fusion" | "bm25" | "semantic" | "configuration";

export interface ElementRef {
  id: string;
  name?: string;
  type: string;
  actor?: string;
  documentation?: string;
	process_id?: string;
	parent_id?: string;
	attached_to_ref?: string;
	gateway_direction?: string;
	default_flow?: string;
	event_definitions?: string[];
	called_element?: string;
}

/** A process model found in the analysed repository; level -1 means unknown. */
export interface ProcessRef {
	id: string;
	name?: string;
	file?: string;
	level: number;
}

export interface CalledProcess extends ProcessRef {
	resolved: boolean;
	tasks?: string[];
}

export interface HierarchyLink {
	parent: ProcessRef;
	call_activity_id: string;
	call_activity_name?: string;
}

/** Multi-level BPMN placement: call chains from the top process down to the direct parent. */
export interface ProcessHierarchy {
	process: ProcessRef;
	paths?: HierarchyLink[][];
	calls?: CalledProcess[];
	models_scanned: number;
	models_uploaded?: number;
}

export interface ChangeContext {
	branch_changes?: { flow_id: string; old_condition?: string; new_condition?: string; old_label?: string; new_label?: string }[];
	process_name?: string;
	branch_terms?: string[];
	pattern: "INSERT_TASK" | "REMOVE_TASK_WITH_REWIRE" | "ADD_GATEWAY_BRANCH" | string;
	predecessors?: ElementRef[];
	successors?: ElementRef[];
	related_flow_ids?: string[];
	called_process?: CalledProcess;
	invisible_task?: InvisibleTask;
}

/** Invisible prime task (τ) recognised by the backend rule book. */
export interface InvisibleTask {
	kind: "skip" | "redo" | "switch" | string;
	rule: string;
	flow_ids: string[];
	source: ElementRef;
	target: ElementRef;
	description?: string;
	activities?: (ElementRef & { role: string; called_element?: string; called_tasks?: string[] })[];
}

export interface Evidence {
  type: string;
  location: string;
  excerpt: string;
}

export interface ScoreBreakdown {
  evidence_score?: number;
  dependency?: number;
  semantic?: number;
  rrf?: number;
  trace_id: number;
  symbol: number;
  path: number;
  lexical: number;
  structured: number;
  bm25: number;
  total: number;
}

export interface Impact {
  module: string;
  layer: string;
  file: string;
  symbol?: string;
  required_action: string;
  evidence: Evidence[];
  score_breakdown: ScoreBreakdown;
  confidence: number;
}

export interface Change {
	 related_files?: { file: string; module: string; layer: string; seed_file: string; seed_function: string; hops: number; ranked_position?: number; evidence: Evidence[]; origin?: "paired-file" }[];
  change_type: string;
  old_element: ElementRef | null;
  new_element: ElementRef | null;
  part_of?: string;
  impacts: Impact[];
  unresolved_impacts: string[];
  reason?: string;
	context?: ChangeContext;
  /** Code-vocabulary words the query bridge chose for this change's BPMN labels. */
  bridge_terms?: string[];
}

export interface Warning {
  code: string;
  message: string;
}

export interface Report {
  source_analysis?: { file: string; language: string; adapter: string; capabilities: string[]; fallback?: boolean }[];
  analysis_id: string;
  input_fingerprint: string;
  method: AnalysisMethod;
  method_metadata?: Record<string, string>;
  repository: { name: string; revision: string };
  changes: Change[];
  warnings: Warning[];
  hierarchy?: ProcessHierarchy;
}

export interface ReportSummary {
  change_label?: string;
  analysis_id: string;
  input_fingerprint: string;
  method: AnalysisMethod;
  repository: { name: string; revision: string };
  changes: number;
  candidates: number;
  unresolved: number;
  warnings: number;
  created_at?: string;
}

export interface APIErrorPayload {
  error?: { code?: string; message?: string };
}

export interface ReviewerExpectedImpact {
  file: string;
  symbol?: string;
  module?: string;
  layer?: string;
  required_action: string;
}

export interface ReviewerCase {
  change_type: string;
  element_id: string;
  expected: ReviewerExpectedImpact[];
}

export interface ReviewerAnnotation {
  version: "1";
  reviewer_id: string;
  cases: ReviewerCase[];
}
