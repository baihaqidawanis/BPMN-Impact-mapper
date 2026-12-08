export type ReviewMode = "focused" | "light" | "ultra-light" | "full";
/** Ultra Light strategy, chosen per run. */
export type ReviewStrategy = "detailed" | "standard" | "fast";

import type { ChangePlan, FullReviewProgress, PlanningContext, ProviderIdentity } from "./planning";

export interface AgentCapability { enabled: boolean; available: boolean; provider?: ProviderIdentity; role_models?:Partial<Record<"analyst"|"planner"|"reviewer",ProviderIdentity>>; message: string }
export interface AgentSession {
  active_ms?: number;
  change_index?: number;
  focused_review?: {combined_review_only?:boolean; batches_prepared?:number; outcome_counts_available?:boolean; batches_approved?:number; batches_needing_review?:number; batches_total:number; batches_reviewed:number; candidates_total:number; candidates_processed:number};
  mode?: ReviewMode; strategy?: ReviewStrategy; full_review?: FullReviewProgress;
  session_id: string; analysis_id: string; status: string; role: string;
  turns: number; tools: number; revisions: number; provider: ProviderIdentity;
  message?: string; plan?: ChangePlan; context?: PlanningContext;
  decisions?: Array<{ file: string; symbol?: string; verdict: string; rationale: string; evidence_ids: string[] }>;
  events?: Array<{ sequence: number; role: string; kind: string }>;
  source_activity?: Array<{ change_index: number; tool: string; query?: string; file?: string; function?: string; files: string[]; error?: string; truncated?: boolean; next_line?: number }>;
  issues?: string[];
  source_warnings?: string[];
}
async function responseJSON<T>(response: Response): Promise<T> {
  const data = await response.json();
  if (!response.ok) throw new Error(data.error?.message ?? `Request failed (${response.status}).`);
  return data as T;
}
export async function checkAgent(): Promise<AgentCapability> {
  return responseJSON(await fetch("/backend/api/v1/capabilities/agents/check", { method: "POST" }));
}
export async function startAgent(analysisID: string, repositoryPath: string, changeIndex: number, sessionID?: string, mode: ReviewMode = "focused", strategy?: ReviewStrategy): Promise<AgentSession> {
  return responseJSON(await fetch(`/backend/api/v1/analyses/${encodeURIComponent(analysisID)}/agent-sessions`, {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ repository_path: repositoryPath, change_index: changeIndex, session_id: sessionID, mode, strategy }),
  }));
}
export interface AgentSessionSummary {
  session_id: string;
  analysis_id: string;
  status: string;
  mode: ReviewMode;
  strategy?: ReviewStrategy;
  model: string;
  turns: number;
  revisions: number;
  active_ms?: number;
  change_index?: number;
  plan_id?: string;
  edit_files: number;
  updated_at: string;
}
export async function listAnalysisAgentSessions(analysisID: string, signal?: AbortSignal): Promise<AgentSessionSummary[]> {
  const data = await responseJSON<{ sessions: AgentSessionSummary[] }>(
    await fetch(`/backend/api/v1/analyses/${encodeURIComponent(analysisID)}/agent-sessions`, { cache: "no-store", signal })
  );
  return data.sessions ?? [];
}
export async function getAgent(id: string, signal: AbortSignal): Promise<AgentSession> {
  return responseJSON(await fetch(`/backend/api/v1/agent-sessions/${encodeURIComponent(id)}`, { cache: "no-store", signal }));
}

export async function stopAgent(id: string): Promise<void> {
 await responseJSON(await fetch(`/backend/api/v1/agent-sessions/${encodeURIComponent(id)}`, {method:"DELETE"}));
}

export interface AgentRoleSettings { model:string; thinking:boolean; profile:"baseline"|"coding" }
export interface AgentSettings { analyst:AgentRoleSettings; planner:AgentRoleSettings; reviewer:AgentRoleSettings; context:number; output:number }
export async function getAgentSettings():Promise<AgentSettings> {
 return responseJSON(await fetch("/backend/api/v1/agent-settings",{cache:"no-store"}));
}
export async function applyAgentSettings(settings:AgentSettings):Promise<AgentSettings> {
 return responseJSON(await fetch("/backend/api/v1/agent-settings",{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify(settings)}));
}

export async function getAgentModels():Promise<{models:string[]}> {
 return responseJSON(await fetch("/backend/api/v1/agent-models",{cache:"no-store"}));
}

export async function exportAgentDraft(id:string):Promise<ChangePlan> {
 return responseJSON(await fetch(`/backend/api/v1/agent-sessions/${encodeURIComponent(id)}/draft-plan`,{method:"POST"}));
}

/** A model the Ollama server holds in GPU memory; ours marks this backend's models. */
export interface LoadedModel { name:string; size_bytes:number; vram_bytes:number; expires_at?:string; ours:boolean }
export interface ModelMemory { models:LoadedModel[]; our_models:string[]; busy:boolean; keep_alive?:string; idle_unload?:string }
export async function getModelMemory():Promise<ModelMemory> {
 return responseJSON(await fetch("/backend/api/v1/agent-memory",{cache:"no-store"}));
}
/** Unloads this backend's models through the Ollama API; no process is stopped. */
export async function freeModelMemory():Promise<{freed:string[]; memory?:ModelMemory}> {
 return responseJSON(await fetch("/backend/api/v1/agent-memory",{method:"POST"}));
}
