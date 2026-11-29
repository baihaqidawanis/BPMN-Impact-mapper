import type { AnalysisMethod, APIErrorPayload, Report } from "./types";

export interface BpmnVersionSummary {
  id: string;
  process_id: string;
  sequence: number;
  label: string;
  note?: string;
  level?: number;
  file_name?: string;
  xml_sha256: string;
  saved_at: string;
  analysis_ids?: string[];
}

export interface BpmnVersion extends BpmnVersionSummary {
  xml: string;
}

export interface BpmnProcess {
  id: string;
  repository: string;
  repository_path?: string;
  name: string;
  level?: number;
  created_at: string;
  updated_at: string;
  versions: BpmnVersionSummary[];
}

export interface SaveVersionPayload {
  process_id?: string;
  repository?: string;
  repository_path?: string;
  process_name?: string;
  label?: string;
  note?: string;
  level?: number;
  file_name?: string;
  xml: string;
}

export interface SaveVersionResponse {
  process: BpmnProcess;
  version: BpmnVersionSummary;
  deduplicated: boolean;
}

export interface CompareVersionsPayload {
  process_id: string;
  before_version_id: string;
  after_version_id: string;
  repo_path: string;
  repository_name?: string;
  revision?: string;
  method?: AnalysisMethod;
  top_k?: number;
}

export interface LinkAnalysisPayload {
  analysis_id: string;
  process_id?: string;
  repository?: string;
  repository_path?: string;
  process_name?: string;
  before_label?: string;
  after_label?: string;
  before_note?: string;
  after_note?: string;
  level?: number;
}

export interface LinkAnalysisResponse {
  process: BpmnProcess;
  before_version: BpmnVersionSummary;
  after_version: BpmnVersionSummary;
  before_deduplicated: boolean;
  after_deduplicated: boolean;
}

async function readErrorMessage(response: Response, fallback: string): Promise<string> {
  try {
    const payload = (await response.json()) as APIErrorPayload;
    if (payload.error?.message) return payload.error.message;
  } catch {
    // Keep generic fallback.
  }
  return fallback;
}

export async function listVersionProcesses(): Promise<BpmnProcess[]> {
  const response = await fetch("/backend/api/v1/bpmn-versions/processes", { cache: "no-store" });
  if (!response.ok) throw new Error(await readErrorMessage(response, "Version history could not be loaded."));
  const payload = (await response.json()) as { processes: BpmnProcess[] };
  return payload.processes ?? [];
}

export async function saveBPMNVersion(payload: SaveVersionPayload): Promise<SaveVersionResponse> {
  const response = await fetch("/backend/api/v1/bpmn-versions/versions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) throw new Error(await readErrorMessage(response, `Could not save version (${response.status}).`));
  return (await response.json()) as SaveVersionResponse;
}

export async function getBPMNVersion(versionID: string): Promise<BpmnVersion> {
  const response = await fetch(`/backend/api/v1/bpmn-versions/versions/${encodeURIComponent(versionID)}`, { cache: "no-store" });
  if (!response.ok) throw new Error(await readErrorMessage(response, "BPMN version could not be loaded."));
  return (await response.json()) as BpmnVersion;
}

export async function compareBPMNVersions(payload: CompareVersionsPayload): Promise<Report> {
  const response = await fetch("/backend/api/v1/bpmn-versions/compare", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) throw new Error(await readErrorMessage(response, `Version comparison failed (${response.status}).`));
  return (await response.json()) as Report;
}

export async function linkAnalysisToVersions(payload: LinkAnalysisPayload): Promise<LinkAnalysisResponse> {
  const response = await fetch("/backend/api/v1/bpmn-versions/link-analysis", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) throw new Error(await readErrorMessage(response, `Could not link saved analysis (${response.status}).`));
  return (await response.json()) as LinkAnalysisResponse;
}
