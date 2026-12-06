"use client";

import { ChangeEvent, FormEvent, useEffect, useState } from "react";
import { checkSemanticRuntime, type SemanticCapability } from "@/lib/api";
import { listRepositorySources, uploadRepository, type RepositorySources, type RepositoryUpload } from "@/lib/repositories";
import type { AnalysisMethod } from "@/lib/types";
import styles from "./AnalysisForm.module.css";

interface Props {
  completedRepository?: { name: string; revision: string };
  repositoryPath?: string;
  onRepositoryPath?: (path: string) => void;
  enableResearch?: boolean;
  loading: boolean;
  onSubmit: (formData: FormData) => Promise<void>;
  baseline: File | null;
  edited: File | null;
  onBaseline: (file: File | null) => void;
  onEdited: (file: File | null) => void;
  onOpenEditor: () => void;
}

export function AnalysisForm({
  completedRepository,
  repositoryPath: sharedPath,
  onRepositoryPath,
  enableResearch = true,
  loading,
  onSubmit,
  baseline,
  edited,
  onBaseline,
  onEdited,
  onOpenEditor,
}: Props) {
  const [researchSelected, setResearchMode] = useState(false);
  const researchMode = enableResearch && researchSelected;
  const [method, setMethod] = useState<AnalysisMethod>("hybrid");
  const [compareMethods, setCompareMethods] = useState(false);
  const [multiLevel, setMultiLevel] = useState(false);
  const [relatedFiles, setRelatedFiles] = useState<File[]>([]);
  const [localPath, setLocalPath] = useState("");
  const repositoryPath = sharedPath ?? localPath;
  function setRepositoryPath(path: string) {
    setLocalPath(path);
    onRepositoryPath?.(path);
  }
  const [repositoryName, setRepositoryName] = useState("");
  const [revision, setRevision] = useState("");
  useEffect(() => {
    if (!completedRepository) return;
    setRepositoryName(completedRepository.name);
    setRevision(completedRepository.revision === "unspecified" ? "" : completedRepository.revision);
  }, [completedRepository]);
  const [sources, setSources] = useState<RepositorySources | null>(null);
  const [uploading, setUploading] = useState(false);
  const [uploadMessage, setUploadMessage] = useState("");
  useEffect(() => {
    let active = true;
    listRepositorySources().then(value => { if (active) setSources(value); }).catch(() => undefined);
    return () => { active = false; };
  }, []);
  const localPathsAllowed = sources?.local_paths_allowed ?? true;
  function selectUpload(upload: RepositoryUpload) {
    setRepositoryPath(upload.repository_path);
    setRepositoryName(upload.name);
    setRevision(upload.revision ?? "");
    setUploadMessage(`${upload.name} · ${upload.files} files${upload.revision ? ` · ${upload.revision.slice(0, 12)}` : ""}`);
  }
  async function uploadArchive(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) return;
    setUploading(true);
    setUploadMessage(`Uploading ${file.name}…`);
    try {
      const upload = await uploadRepository(file);
      selectUpload(upload);
      setSources(current => current && {
        ...current,
        uploads: [upload, ...current.uploads.filter(item => item.id !== upload.id)],
      });
    } catch (error) {
      setUploadMessage(error instanceof Error ? error.message : "Upload failed.");
    } finally {
      setUploading(false);
    }
  }
  const [semanticStatus, setSemanticStatus] = useState<SemanticCapability | null>(null);
  const [semanticChecking, setSemanticChecking] = useState(false);

  async function verifySemanticRuntime() {
    setSemanticChecking(true);
    try {
      const capability = await checkSemanticRuntime();
      setSemanticStatus(capability);
      return capability.available;
    } catch (error) {
      setSemanticStatus({
        available: false,
        message: error instanceof Error ? error.message : "Semantic runtime could not be checked.",
      });
      return false;
    } finally {
      setSemanticChecking(false);
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const formData = new FormData(event.currentTarget);
    for (const name of ["repo_path", "repository_name", "revision"]) {
      formData.set(name, String(formData.get(name) ?? "").trim());
    }
    if (edited) formData.set("new_bpmn", edited);
    if (baseline) formData.set("old_bpmn", baseline);
    formData.delete("related_bpmn");
    if (multiLevel) for (const file of relatedFiles) formData.append("related_bpmn", file, file.name);
    const needsSemantic = (researchMode && compareMethods) || !researchMode || method !== "bm25";
    if (needsSemantic && !semanticStatus?.available && !(await verifySemanticRuntime())) return;
    await onSubmit(formData);
  }

  function useManualFiles(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    if (!file) return;
    if (event.target.name === "old_bpmn") onBaseline(file);
    else onEdited(file);
  }

  const readyCount = Number(!!repositoryPath.trim()) + Number(!!baseline) + Number(!!edited);

  return (
    <aside className={styles.panel} aria-label="Configure analysis">
      <form onSubmit={event => void submit(event)} className={styles.form}>
        <div className={styles.splitGrid}>
          <div className={styles.primaryCol}>
            <fieldset className={styles.section} disabled={loading || semanticChecking || uploading}>
              <legend className={styles.srOnly}>Repository</legend>
              <div className={styles.sectionBody}>
                <label className={styles.field}>
                  <span>{localPathsAllowed ? "Repository path" : "Repository snapshot"} <b>*</b></span>
                  <input
                    className={styles.codeInput}
                    name="repo_path"
                    value={repositoryPath}
                    onChange={event => setRepositoryPath(event.target.value)}
                    readOnly={!localPathsAllowed}
                    required
                    placeholder={localPathsAllowed ? "C:\\path\\to\\repository" : "Upload a ZIP snapshot below"}
                    autoComplete="off"
                  />
                </label>
                {sources?.uploads_enabled && (
                  <div className={styles.uploadRow}>
                    <label className={styles.uploadButton}>
                      {uploading ? "Uploading…" : "Upload repository ZIP"}
                      <input type="file" accept=".zip,application/zip" onChange={event => void uploadArchive(event)} disabled={uploading} />
                    </label>
                    {sources.uploads.length > 0 && (
                      <select
                        className={styles.uploadSelect}
                        aria-label="Previously uploaded snapshots"
                        value={sources.uploads.find(item => item.repository_path === repositoryPath)?.id ?? ""}
                        onChange={event => {
                          const upload = sources.uploads.find(item => item.id === event.target.value);
                          if (upload) selectUpload(upload);
                        }}
                      >
                        <option value="">Previous uploads…</option>
                        {sources.uploads.map(item => (
                          <option key={item.id} value={item.id}>
                            {item.name}{item.revision ? ` @ ${item.revision.slice(0, 8)}` : ""} · {new Date(item.uploaded_at).toLocaleString()}
                          </option>
                        ))}
                      </select>
                    )}
                    {uploadMessage && <small className={styles.uploadStatus} role="status">{uploadMessage}</small>}
                  </div>
                )}

                <details className={styles.metadata}>
                  <summary>Name &amp; revision <span>Optional</span></summary>
                  <div className={styles.grid}>
                    <label className={styles.field}>
                      <span>Repository name</span>
                      <input name="repository_name" value={repositoryName} onChange={event => setRepositoryName(event.target.value)} placeholder="Example ERP" />
                    </label>
                    <label className={styles.field}>
                      <span>Revision</span>
                      <input className={styles.codeInput} name="revision" value={revision} onChange={event => setRevision(event.target.value)} placeholder="commit or snapshot" />
                    </label>
                  </div>
                </details>
              </div>
            </fieldset>

            <fieldset className={styles.section} disabled={loading || semanticChecking}>
              <legend className={styles.srOnly}>Process versions</legend>
              <div className={styles.sectionBody}>
                <div className={styles.filePair}>
                  <BpmnFileField name="old_bpmn" label="Baseline BPMN" hint="Before" file={baseline} onChange={useManualFiles} />
                  <span className={styles.pairArrow} aria-hidden="true">&#8594;</span>
                  <BpmnFileField key={`${baseline?.name}-${baseline?.lastModified}`} name="new_bpmn" label="New BPMN" hint="After" file={edited} onChange={useManualFiles} />
                </div>
                <div className={styles.canvasRow}>
                  <button className={styles.canvasLink} type="button" disabled={loading || !baseline} onClick={onOpenEditor}>
                    Edit or compare in Canvas <span aria-hidden="true">&#8594;</span>
                  </button>
                  {edited && <p className={styles.fileReady} role="status">Ready: <code>{edited.name}</code></p>}
                </div>
              </div>
            </fieldset>
          </div>

          <div className={styles.launchpad}>
            <div className={styles.readiness}>
              <ul className={styles.readinessList} aria-label="Input readiness">
                <li data-ready={!!repositoryPath.trim()}>Repository</li>
                <li data-ready={!!baseline}>Baseline</li>
                <li data-ready={!!edited}>New BPMN</li>
              </ul>
              <p className={styles.note}>{readyCount === 3 ? "All inputs ready · Context-Aware Hybrid" : `${readyCount}/3 inputs ready`}</p>
            </div>

            <button className={styles.submit} disabled={loading || semanticChecking} type="submit">
              {loading ? "Analyzing…" : "Run impact analysis"}<span aria-hidden="true">&#8594;</span>
            </button>

            <input type="hidden" name="method" value={researchMode ? method : "hybrid"} />

            <details className={styles.advanced} open={researchMode || semanticStatus?.available === false || undefined}>
              <summary>
                Search options
                <span>{researchMode ? method : "Hybrid · Top 10"}</span>
              </summary>
              <fieldset className={styles.launchSection} disabled={loading || semanticChecking}>
                <legend className={styles.srOnly}>Search settings</legend>
                <div className={styles.sectionBody}>
                  {enableResearch && (
                    <div className={styles.modeSwitch} role="group" aria-label="Analysis mode">
                      <button type="button" aria-pressed={!researchMode} onClick={() => { setResearchMode(false); setMethod("hybrid"); setCompareMethods(false); }}>Product</button>
                      <button type="button" aria-pressed={researchMode} onClick={() => setResearchMode(true)}>Research</button>
                    </div>
                  )}
                  <div className={styles.launchFields}>
                    {researchMode && (
                      <label className={styles.field}>
                        <span>Experimental method</span>
                        <select aria-label="Experimental method" value={method} onChange={event => setMethod(event.target.value as AnalysisMethod)}>
                          <option value="hybrid">BPMN-context-aware hybrid</option>
                          <option value="fusion">BM25 + Semantic fusion (RRF)</option>
                          <option value="bm25">BM25 lexical baseline</option>
                          <option value="semantic">Semantic embedding baseline</option>
                        </select>
                      </label>
                    )}
                    <label className={styles.field}>
                      <span>Top candidates</span>
                      <input name="top_k" type="number" min="1" max="100" defaultValue="10" />
                    </label>
                  </div>
                  <label className={styles.checkField}>
                    <input name="multi_level" type="checkbox" value="true" checked={multiLevel} onChange={event => setMultiLevel(event.target.checked)} />
                    <span>
                      <b>Multi-level BPMN</b>
                      <small>Link this diagram to its other levels (L0 → L1 → L2 → L3) through call activities.</small>
                    </span>
                  </label>
                  {multiLevel && (
                    <div className={styles.relatedLevels}>
                      <label className={styles.uploadButton}>
                        Add related levels
                        <input
                          type="file"
                          accept=".bpmn,application/xml,text/xml"
                          multiple
                          aria-label="Related level BPMN files"
                          onChange={event => {
                            const picked = Array.from(event.target.files ?? []);
                            setRelatedFiles(current => {
                              const byName = new Map(current.map(file => [file.name, file]));
                              for (const file of picked) byName.set(file.name, file);
                              return Array.from(byName.values()).slice(0, 16);
                            });
                            event.target.value = "";
                          }}
                        />
                      </label>
                      <small>
                        Upload the subprocess levels this diagram calls (for example every L3 called by an L2) or its parent levels.
                        Uploaded models take precedence; missing ones are looked up in the repository.
                      </small>
                      {relatedFiles.length > 0 && (
                        <ul className={styles.relatedList} aria-label="Related levels">
                          {relatedFiles.map(file => (
                            <li key={file.name}>
                              <code>{file.name}</code>
                              <button type="button" aria-label={`Remove ${file.name}`} onClick={() => setRelatedFiles(current => current.filter(item => item.name !== file.name))}>×</button>
                            </li>
                          ))}
                        </ul>
                      )}
                    </div>
                  )}
                  {researchMode && (
                    <label className={styles.checkField}>
                      <input name="compare_methods" type="checkbox" checked={compareMethods} onChange={event => setCompareMethods(event.target.checked)} />
                      <span><b>Compare all 4 methods</b></span>
                    </label>
                  )}
                  {((researchMode && compareMethods) || !researchMode || method !== "bm25") && (
                    <div className={styles.runtimeCheck} data-state={semanticStatus ? (semanticStatus.available ? "ready" : "unavailable") : "unchecked"}>
                      <div>
                        <b>Semantic runtime</b>
                        <small role="status">{semanticChecking ? "Checking…" : semanticStatus?.message ?? "Local embedding"}</small>
                        {semanticStatus?.available && semanticStatus.model && <small className={styles.modelTag}>{semanticStatus.model}</small>}
                      </div>
                      <button type="button" disabled={loading || semanticChecking} onClick={() => void verifySemanticRuntime()}>
                        {semanticChecking ? "Checking…" : "Check runtime"}
                      </button>
                    </div>
                  )}
                </div>
              </fieldset>
            </details>
          </div>
        </div>
      </form>
    </aside>
  );
}

function BpmnFileField({
  name,
  label,
  hint,
  file,
  onChange,
}: {
  name: string;
  label: string;
  hint: string;
  file: File | null;
  onChange: (event: ChangeEvent<HTMLInputElement>) => void;
}) {
  return (
    <label className={styles.fileField}>
      <span><b>{label}</b><small>{hint}</small></span>
      <span className={styles.filePicker} data-loaded={!!file}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" aria-hidden="true">
          <path d="M6 3h8l4 4v14H6zM14 3v5h4M9 12h6m-6 4h4" />
        </svg>
        <span className={styles.fileName}>{file?.name || "Choose BPMN"}</span>
        <span className={styles.fileAction}>{file ? "Replace" : "Browse"}</span>
        <input name={name} type="file" aria-label={label} accept=".bpmn,.xml,text/xml,application/xml" required={!file} onChange={onChange} />
      </span>
    </label>
  );
}
