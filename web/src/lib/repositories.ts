// Repository snapshots uploaded as ZIP archives. The server returns the
// directory it extracted to; callers pass that as repo_path like a local path.
export interface RepositoryUpload {
  id: string;
  name: string;
  revision?: string;
  repository_path: string;
  files: number;
  bytes: number;
  sha256: string;
  uploaded_at: string;
}

export interface RepositorySources {
  uploads_enabled: boolean;
  local_paths_allowed: boolean;
  uploads: RepositoryUpload[];
}

async function responseJSON<T>(response: Response): Promise<T> {
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(data.error?.message ?? `Request failed (${response.status}).`);
  return data as T;
}

export async function listRepositorySources(): Promise<RepositorySources> {
  return responseJSON(await fetch("/backend/api/v1/repositories", { cache: "no-store" }));
}

export async function uploadRepository(archive: File): Promise<RepositoryUpload> {
  const body = new FormData();
  body.set("archive", archive);
  return responseJSON(await fetch("/backend/api/v1/repositories", { method: "POST", body }));
}
