// Repository snapshots uploaded as ZIP archives. The server returns the
// directory it extracted to; callers pass that as repo_path like a local path.
// A workspace snapshot joins separate repositories of one system (frontend,
// backend, …), each extracted into its own folder; parts lists them.
export interface RepositoryUploadPart {
  folder: string;
  name: string;
  revision?: string;
  files: number;
  bytes: number;
  sha256: string;
}

export interface RepositoryUpload {
  id: string;
  name: string;
  revision?: string;
  repository_path: string;
  files: number;
  bytes: number;
  sha256: string;
  uploaded_at: string;
  parts?: RepositoryUploadPart[];
}

// The folder names the server accepts: relative paths of letters, digits,
// '.', '_' and '-', such as "frontend" or "apps/web".
export const WORKSPACE_FOLDER = /^[A-Za-z0-9_][A-Za-z0-9._-]*(\/[A-Za-z0-9_][A-Za-z0-9._-]*)*$/;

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

// uploadWorkspace sends several repository archives as one snapshot. Each
// "folder" field names where the archive after it is extracted.
export async function uploadWorkspace(parts: { archive: File; folder: string }[]): Promise<RepositoryUpload> {
  const body = new FormData();
  for (const part of parts) {
    body.append("folder", part.folder);
    body.append("archive", part.archive);
  }
  return responseJSON(await fetch("/backend/api/v1/repositories", { method: "POST", body }));
}

// suggestedFolder is a starting folder name for an archive: its file name
// without the extension, limited to the accepted characters.
export function suggestedFolder(fileName: string): string {
  const stem = fileName.replace(/\.zip$/i, "").replace(/[^A-Za-z0-9._-]+/g, "-").replace(/^[.-]+|-+$/g, "");
  return stem || "repository";
}

// workspaceProblem returns why the folders cannot form one workspace, or "".
export function workspaceProblem(folders: string[]): string {
  const seen: { folder: string; lower: string }[] = [];
  for (const raw of folders) {
    const folder = raw.trim().replace(/^\/+|\/+$/g, "");
    if (!folder) return "Name a folder for every archive.";
    if (!WORKSPACE_FOLDER.test(folder)) return `Folder "${raw}" may contain only letters, digits, '.', '_', '-' and '/'.`;
    const lower = folder.toLowerCase();
    const clash = seen.find(other => other.lower === lower || lower.startsWith(`${other.lower}/`) || other.lower.startsWith(`${lower}/`));
    if (clash) return `Folders "${clash.folder}" and "${folder}" overlap; give each archive its own folder.`;
    seen.push({ folder, lower });
  }
  return "";
}
