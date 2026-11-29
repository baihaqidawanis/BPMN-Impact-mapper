"use client";

import { FormEvent, useEffect, useMemo, useState } from "react";
import { getAnalysis } from "@/lib/api";
import { analysisRepository } from "@/lib/analysis-repository";
import {
  compareBPMNVersions,
  getBPMNVersion,
  listVersionProcesses,
  saveBPMNVersion,
  type BpmnProcess,
  type BpmnVersion,
} from "@/lib/versions";
import type { AnalysisMethod, Report } from "@/lib/types";
import styles from "./VersionHistoryView.module.css";

interface Props {
  active: boolean;
  refreshKey: string;
  repositoryPath: string;
  baseline: File | null;
  edited: File | null;
  onOpenReport: (report: Report, repoPath?: string) => void;
}

function formatDate(iso?: string): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function VersionHistoryView({
  active,
  refreshKey,
  repositoryPath,
  baseline,
  edited,
  onOpenReport,
}: Props) {
  const [processes, setProcesses] = useState<BpmnProcess[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [search, setSearch] = useState("");
  const [selectedProcessID, setSelectedProcessID] = useState("");

  // Save version form state
  const [showSaveForm, setShowSaveForm] = useState(false);
  const [targetMode, setTargetMode] = useState<"existing" | "new">("new");
  const [targetProcessID, setTargetProcessID] = useState("");
  const [newRepo, setNewRepo] = useState("");
  const [newRepoPath, setNewRepoPath] = useState(repositoryPath);
  const [newProcessName, setNewProcessName] = useState("");
  const [versionLabel, setVersionLabel] = useState("");
  const [versionNote, setVersionNote] = useState("");
  const [versionLevel, setVersionLevel] = useState<string>("");
  const [pickedFile, setPickedFile] = useState<File | null>(null);
  const [saving, setSaving] = useState(false);

  // Compare state
  const [beforeID, setBeforeID] = useState("");
  const [afterID, setAfterID] = useState("");
  const [compareRepoPath, setCompareRepoPath] = useState(repositoryPath);
  const [compareRevision, setCompareRevision] = useState("");
  const [compareMethod, setCompareMethod] = useState<AnalysisMethod>("hybrid");
  const [compareTopK, setCompareTopK] = useState("10");
  const [comparing, setComparing] = useState(false);

  // Inspect version XML state
  const [inspecting, setInspecting] = useState<BpmnVersion | null>(null);
  const [openingAnalysisID, setOpeningAnalysisID] = useState("");

  async function reload(preferProcessID?: string) {
    setLoading(true);
    setError("");
    try {
      const list = await listVersionProcesses();
      setProcesses(list);
      const nextID =
        preferProcessID && list.some(p => p.id === preferProcessID)
          ? preferProcessID
          : selectedProcessID && list.some(p => p.id === selectedProcessID)
            ? selectedProcessID
            : list[0]?.id ?? "";
      setSelectedProcessID(nextID);
      if (list.length > 0 && !targetProcessID) {
        setTargetProcessID(nextID);
        setTargetMode("existing");
      }
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Version history could not be loaded.");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    if (active) void reload();
  }, [active, refreshKey]);

  useEffect(() => {
    if (repositoryPath && !newRepoPath) setNewRepoPath(repositoryPath);
    if (repositoryPath && !compareRepoPath) setCompareRepoPath(repositoryPath);
  }, [repositoryPath]);

  const selectedProcess = useMemo(
    () => processes.find(p => p.id === selectedProcessID) ?? null,
    [processes, selectedProcessID]
  );

  useEffect(() => {
    if (!selectedProcess) {
      setBeforeID("");
      setAfterID("");
      return;
    }
    if (selectedProcess.repository_path) {
      setCompareRepoPath(selectedProcess.repository_path);
    } else if (repositoryPath) {
      setCompareRepoPath(repositoryPath);
    }
    const vers = selectedProcess.versions;
    if (vers.length >= 2) {
      setBeforeID(prev => (vers.some(v => v.id === prev) ? prev : vers[0].id));
      setAfterID(prev => (vers.some(v => v.id === prev) ? prev : vers[vers.length - 1].id));
    } else if (vers.length === 1) {
      setBeforeID(vers[0].id);
      setAfterID("");
    } else {
      setBeforeID("");
      setAfterID("");
    }
    setInspecting(null);
  }, [selectedProcess?.id, selectedProcess?.versions.length]);

  const grouped = useMemo(() => {
    const q = search.trim().toLowerCase();
    const map = new Map<string, BpmnProcess[]>();
    for (const proc of processes) {
      if (q && ![proc.repository, proc.name, ...proc.versions.map(v => `${v.label} ${v.note ?? ""}`)].join(" ").toLowerCase().includes(q)) {
        continue;
      }
      const list = map.get(proc.repository) ?? [];
      list.push(proc);
      map.set(proc.repository, list);
    }
    return Array.from(map.entries());
  }, [processes, search]);

  async function handleSaveVersion(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!pickedFile) {
      setError("Choose a BPMN file first.");
      return;
    }
    setSaving(true);
    setError("");
    setNotice("");
    try {
      const xml = await pickedFile.text();
      const parsedLevel = versionLevel !== "" ? Number(versionLevel) : undefined;
      const useExisting = targetMode === "existing" && !!targetProcessID;
      const res = await saveBPMNVersion({
        process_id: useExisting ? targetProcessID : undefined,
        repository: useExisting ? undefined : newRepo.trim(),
        repository_path: newRepoPath.trim() || undefined,
        process_name: useExisting ? undefined : newProcessName.trim(),
        label: versionLabel.trim() || undefined,
        note: versionNote.trim() || undefined,
        level: parsedLevel,
        file_name: pickedFile.name,
        xml,
      });
      setNotice(
        res.deduplicated
          ? `Identical BPMN XML is already stored for "${res.process.name}" — reused existing version ${res.version.label}.`
          : `Saved ${res.version.label} to "${res.process.name}" (${res.process.repository}).`
      );
      setVersionLabel("");
      setVersionNote("");
      setPickedFile(null);
      setTargetMode("existing");
      setTargetProcessID(res.process.id);
      await reload(res.process.id);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not save BPMN version.");
    } finally {
      setSaving(false);
    }
  }

  async function handleCompare(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selectedProcess || !beforeID || !afterID) return;
    if (beforeID === afterID) {
      setError("Select two different versions for Before and After.");
      return;
    }
    const repoPathTrimmed = compareRepoPath.trim();
    if (!repoPathTrimmed) {
      setError("Enter a local repository path to run impact analysis.");
      return;
    }
    setComparing(true);
    setError("");
    setNotice("");
    try {
      const report = await compareBPMNVersions({
        process_id: selectedProcess.id,
        before_version_id: beforeID,
        after_version_id: afterID,
        repo_path: repoPathTrimmed,
        repository_name: selectedProcess.repository,
        revision: compareRevision.trim() || undefined,
        method: compareMethod,
        top_k: Number(compareTopK) || 10,
      });
      await reload(selectedProcess.id);
      onOpenReport(report, repoPathTrimmed);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Version comparison failed.");
    } finally {
      setComparing(false);
    }
  }

  async function handleInspect(versionID: string) {
    setError("");
    try {
      const full = await getBPMNVersion(versionID);
      setInspecting(full);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not open BPMN version XML.");
    }
  }

  function downloadVersionXML(ver: BpmnVersion) {
    const blob = new Blob([ver.xml], { type: "application/xml" });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = ver.file_name || `${ver.label}.bpmn`;
    link.click();
    URL.revokeObjectURL(url);
  }

  async function openLinkedAnalysis(analysisID: string) {
    setOpeningAnalysisID(analysisID);
    setError("");
    try {
      const saved = await getAnalysis(analysisID);
      const remembered = analysisRepository(analysisID);
      onOpenReport(saved, remembered || selectedProcess?.repository_path || compareRepoPath || undefined);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Saved analysis could not be opened.");
    } finally {
      setOpeningAnalysisID("");
    }
  }

  const beforeVersion = selectedProcess?.versions.find(v => v.id === beforeID);
  const afterVersion = selectedProcess?.versions.find(v => v.id === afterID);

  return (
    <section className={styles.wrap} aria-label="BPMN version history" data-testid="version-history-view">
      <div className={styles.topBar}>
        <p>
          Group BPMN revisions by repository and process. Pick any two saved versions of the same process to run impact analysis without re-uploading.
        </p>
        <div className={styles.topActions}>
          <button
            type="button"
            className={styles.primaryBtn}
            onClick={() => {
              setShowSaveForm(v => !v);
              if (!showSaveForm && selectedProcess) {
                setTargetMode("existing");
                setTargetProcessID(selectedProcess.id);
              }
            }}
          >
            {showSaveForm ? "Close save form" : "+ Save BPMN version"}
          </button>
          <button type="button" disabled={loading} onClick={() => void reload()}>
            Refresh
          </button>
        </div>
      </div>

      {notice && <p role="status" className={styles.notice}>{notice}</p>}
      {error && <p role="alert" className={styles.error}>{error}</p>}

      {showSaveForm && (
        <form className={styles.saveCard} onSubmit={e => void handleSaveVersion(e)} data-testid="save-version-form">
          <div className={styles.cardHead}>
            <h2>Save BPMN version</h2>
            <small>Confirm the target process — identical XML in the same process reuses its existing version.</small>
          </div>
          <div className={styles.formGrid}>
            <label className={styles.field}>
              <span>Target process</span>
              <select
                aria-label="Target process mode"
                value={targetMode === "existing" ? targetProcessID : "__new__"}
                onChange={e => {
                  if (e.target.value === "__new__") {
                    setTargetMode("new");
                  } else {
                    setTargetMode("existing");
                    setTargetProcessID(e.target.value);
                  }
                }}
              >
                <option value="__new__">+ Create new process…</option>
                {processes.map(proc => (
                  <option key={proc.id} value={proc.id}>
                    {proc.repository} / {proc.name} ({proc.versions.length} {proc.versions.length === 1 ? "version" : "versions"})
                  </option>
                ))}
              </select>
            </label>

            {targetMode === "new" && (
              <>
                <label className={styles.field}>
                  <span>Repository *</span>
                  <input
                    value={newRepo}
                    onChange={e => setNewRepo(e.target.value)}
                    required
                    placeholder="Simple-ERP"
                  />
                </label>
                <label className={styles.field}>
                  <span>Process name *</span>
                  <input
                    value={newProcessName}
                    onChange={e => setNewProcessName(e.target.value)}
                    required
                    placeholder="Review PR"
                  />
                </label>
              </>
            )}

            <label className={styles.field}>
              <span>Local repository path (optional)</span>
              <input
                value={newRepoPath}
                onChange={e => setNewRepoPath(e.target.value)}
                placeholder="C:\Simple-ERP"
              />
            </label>
            <label className={styles.field}>
              <span>Version label (optional, auto v1/v2…)</span>
              <input
                value={versionLabel}
                onChange={e => setVersionLabel(e.target.value)}
                placeholder="v1"
              />
            </label>
            <label className={styles.field}>
              <span>BPMN level (optional)</span>
              <select aria-label="BPMN level" value={versionLevel} onChange={e => setVersionLevel(e.target.value)}>
                <option value="">Unspecified</option>
                <option value="0">Level 0</option>
                <option value="1">Level 1</option>
                <option value="2">Level 2</option>
                <option value="3">Level 3</option>
              </select>
            </label>
            <label className={styles.field}>
              <span>Short note (optional)</span>
              <input
                value={versionNote}
                onChange={e => setVersionNote(e.target.value)}
                placeholder="Initial baseline or revision summary"
              />
            </label>
          </div>

          <div className={styles.fileRow}>
            <input
              type="file"
              aria-label="BPMN XML file"
              accept=".bpmn,.xml,text/xml,application/xml"
              onChange={e => setPickedFile(e.target.files?.[0] ?? null)}
            />
            {baseline && (
              <button type="button" onClick={() => setPickedFile(baseline)}>
                Use current Baseline ({baseline.name})
              </button>
            )}
            {edited && (
              <button type="button" onClick={() => setPickedFile(edited)}>
                Use current New BPMN ({edited.name})
              </button>
            )}
            <button type="submit" className={styles.primaryBtn} disabled={saving || !pickedFile}>
              {saving ? "Saving…" : "Save version"}
            </button>
          </div>
        </form>
      )}

      <div className={styles.layout}>
        <aside className={styles.sidebarCard} aria-label="Processes by repository">
          <div className={styles.cardHead}>
            <h2>Processes</h2>
            <small>{processes.length} total</small>
          </div>
          <input
            type="search"
            className={styles.searchInput}
            value={search}
            onChange={e => setSearch(e.target.value)}
            placeholder="Filter repository, process, or note…"
            aria-label="Filter processes"
          />
          {loading ? (
            <p className={styles.empty}>Loading version history…</p>
          ) : grouped.length === 0 ? (
            <p className={styles.empty}>
              No processes saved yet. Click <strong>+ Save BPMN version</strong> or link an existing Saved Analysis from History.
            </p>
          ) : (
            grouped.map(([repo, list]) => (
              <div key={repo} className={styles.repoGroup}>
                <span className={styles.repoLabel}>{repo}</span>
                <div className={styles.processList}>
                  {list.map(proc => (
                    <button
                      key={proc.id}
                      type="button"
                      className={styles.processBtn}
                      aria-current={proc.id === selectedProcessID ? "true" : undefined}
                      onClick={() => setSelectedProcessID(proc.id)}
                    >
                      <span className={styles.processName}>
                        <b>{proc.name}</b>
                        <small>
                          {proc.versions.length} {proc.versions.length === 1 ? "version" : "versions"}
                          {proc.level !== undefined ? ` · L${proc.level}` : ""}
                        </small>
                      </span>
                      <span className={styles.badge}>
                        {proc.versions[proc.versions.length - 1]?.label ?? "—"}
                      </span>
                    </button>
                  ))}
                </div>
              </div>
            ))
          )}
        </aside>

        <div className={styles.detailCard}>
          {!selectedProcess ? (
            <p className={styles.empty}>Select a process on the left to inspect its versions and compare revisions.</p>
          ) : (
            <>
              <div className={styles.cardHead}>
                <div>
                  <h2>
                    {selectedProcess.name}{" "}
                    {selectedProcess.level !== undefined && <span className={styles.badge}>L{selectedProcess.level}</span>}
                  </h2>
                  <small>
                    {selectedProcess.repository}
                    {selectedProcess.repository_path ? ` · ${selectedProcess.repository_path}` : ""}
                  </small>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    setTargetMode("existing");
                    setTargetProcessID(selectedProcess.id);
                    setShowSaveForm(true);
                  }}
                >
                  + Add version to {selectedProcess.name}
                </button>
              </div>

              <div className={styles.tableWrap}>
                <table className={styles.table}>
                  <thead>
                    <tr>
                      <th className={styles.radioCell}>Before</th>
                      <th className={styles.radioCell}>After</th>
                      <th>Version</th>
                      <th>Saved</th>
                      <th>Note</th>
                      <th>Linked analyses</th>
                      <th>XML</th>
                    </tr>
                  </thead>
                  <tbody>
                    {selectedProcess.versions.map(ver => (
                      <tr key={ver.id}>
                        <td className={styles.radioCell}>
                          <input
                            type="radio"
                            name="compare-before"
                            aria-label={`Select ${ver.label} as Before`}
                            checked={beforeID === ver.id}
                            onChange={() => setBeforeID(ver.id)}
                          />
                        </td>
                        <td className={styles.radioCell}>
                          <input
                            type="radio"
                            name="compare-after"
                            aria-label={`Select ${ver.label} as After`}
                            checked={afterID === ver.id}
                            onChange={() => setAfterID(ver.id)}
                          />
                        </td>
                        <td>
                          <strong>{ver.label}</strong>
                          {ver.level !== undefined && <> <span className={styles.badge}>L{ver.level}</span></>}
                          <div><small><code>{ver.xml_sha256.slice(0, 10)}</code></small></div>
                        </td>
                        <td>{formatDate(ver.saved_at)}</td>
                        <td>{ver.note || ver.file_name || "—"}</td>
                        <td>
                          {ver.analysis_ids && ver.analysis_ids.length > 0 ? (
                            <div className={styles.linkList}>
                              {ver.analysis_ids.map(aid => (
                                <button
                                  key={aid}
                                  type="button"
                                  className={styles.linkBtn}
                                  disabled={openingAnalysisID === aid}
                                  onClick={() => void openLinkedAnalysis(aid)}
                                  title={`Open saved analysis ${aid}`}
                                >
                                  {openingAnalysisID === aid ? "…" : aid.slice(0, 8)}
                                </button>
                              ))}
                            </div>
                          ) : (
                            "—"
                          )}
                        </td>
                        <td>
                          <button type="button" onClick={() => void handleInspect(ver.id)}>
                            Open XML
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {inspecting && (
                <div className={styles.xmlPreview} data-testid="version-xml-preview">
                  <div className={styles.cardHead}>
                    <h3>
                      {inspecting.label} XML <small>({inspecting.xml_sha256.slice(0, 12)})</small>
                    </h3>
                    <div className={styles.topActions}>
                      <button type="button" onClick={() => downloadVersionXML(inspecting)}>
                        Download .bpmn
                      </button>
                      <button type="button" onClick={() => setInspecting(null)}>
                        Close
                      </button>
                    </div>
                  </div>
                  <pre>{inspecting.xml}</pre>
                </div>
              )}

              <form className={styles.compareBox} onSubmit={e => void handleCompare(e)} data-testid="compare-versions-form">
                <div className={styles.compareSummary}>
                  <strong>Compare without re-upload:</strong>
                  <span className={styles.badge}>{beforeVersion?.label ?? "Pick Before"}</span>
                  <span aria-hidden="true">&#8594;</span>
                  <span className={styles.badge}>{afterVersion?.label ?? "Pick After"}</span>
                </div>
                <div className={styles.formGrid}>
                  <label className={styles.field}>
                    <span>Repository path *</span>
                    <input
                      value={compareRepoPath}
                      onChange={e => setCompareRepoPath(e.target.value)}
                      required
                      placeholder="C:\Simple-ERP"
                    />
                  </label>
                  <label className={styles.field}>
                    <span>Revision (optional)</span>
                    <input
                      value={compareRevision}
                      onChange={e => setCompareRevision(e.target.value)}
                      placeholder="commit or snapshot"
                    />
                  </label>
                  <label className={styles.field}>
                    <span>Mapping method</span>
                    <select
                      aria-label="Compare mapping method"
                      value={compareMethod}
                      onChange={e => setCompareMethod(e.target.value as AnalysisMethod)}
                    >
                      <option value="hybrid">Context-aware Hybrid</option>
                      <option value="bm25">BM25 lexical baseline</option>
                      <option value="fusion">BM25 + Semantic fusion</option>
                      <option value="semantic">Semantic baseline</option>
                    </select>
                  </label>
                  <label className={styles.field}>
                    <span>Top candidates</span>
                    <input
                      type="number"
                      min="1"
                      max="100"
                      value={compareTopK}
                      onChange={e => setCompareTopK(e.target.value)}
                    />
                  </label>
                </div>
                <div>
                  <button
                    type="submit"
                    className={styles.primaryBtn}
                    disabled={comparing || !beforeID || !afterID || beforeID === afterID || !compareRepoPath.trim()}
                  >
                    {comparing ? "Analyzing selected versions…" : "Run impact analysis on selected versions →"}
                  </button>
                </div>
              </form>
            </>
          )}
        </div>
      </div>
    </section>
  );
}
