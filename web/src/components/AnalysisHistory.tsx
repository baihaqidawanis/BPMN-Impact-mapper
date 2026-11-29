"use client";

import { FormEvent, useEffect, useState } from "react";
import { deleteAnalysis, getAnalysis, listAnalyses } from "@/lib/api";
import { linkAnalysisToVersions, listVersionProcesses, type BpmnProcess } from "@/lib/versions";
import { analysisRepository } from "@/lib/analysis-repository";
import type { Report, ReportSummary } from "@/lib/types";
import styles from "./AnalysisHistory.module.css";

export function AnalysisHistory({
  refreshKey,
  onOpen,
  onOpenVersionHistory,
}: {
  refreshKey: string;
  onOpen: (report: Report) => void;
  onOpenVersionHistory?: () => void;
}) {
  const [items, setItems] = useState<ReportSummary[]>([]);
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState("");
  const [loading, setLoading] = useState(true);
  const [refresh, setRefresh] = useState(0);
  const [query, setQuery] = useState("");
  const [method, setMethod] = useState("");
  const [sortBy, setSortBy] = useState<"newest" | "oldest" | "name">("newest");

  // Explicit link-to-version-history state
  const [linkingItem, setLinkingItem] = useState<ReportSummary | null>(null);
  const [processes, setProcesses] = useState<BpmnProcess[]>([]);
  const [linkTargetMode, setLinkTargetMode] = useState<"existing" | "new">("new");
  const [linkProcessID, setLinkProcessID] = useState("");
  const [linkRepo, setLinkRepo] = useState("");
  const [linkProcessName, setLinkProcessName] = useState("");
  const [linkLevel, setLinkLevel] = useState("");
  const [linkBeforeLabel, setLinkBeforeLabel] = useState("");
  const [linkAfterLabel, setLinkAfterLabel] = useState("");
  const [linkBusy, setLinkBusy] = useState(false);

  useEffect(() => {
    let active = true;
    setLoading(true);
    void listAnalyses()
      .then(values => {
        if (active) {
          setItems(values);
          setSelected(prev => {
            const valid = new Set(values.map(v => v.analysis_id));
            const next = new Set<string>();
            for (const id of prev) if (valid.has(id)) next.add(id);
            return next;
          });
          setError("");
        }
      })
      .catch(reason => {
        if (active) setError(reason instanceof Error ? reason.message : "Saved analyses could not be loaded.");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [refreshKey, refresh]);

  async function startLink(item: ReportSummary) {
    setLinkingItem(item);
    setError("");
    setNotice("");
    setLinkRepo(item.repository.name || "");
    setLinkProcessName(item.change_label || "");
    setLinkLevel("");
    setLinkBeforeLabel("");
    setLinkAfterLabel("");
    try {
      const list = await listVersionProcesses();
      setProcesses(list);
      if (list.length > 0) {
        setLinkTargetMode("existing");
        setLinkProcessID(list[0].id);
      } else {
        setLinkTargetMode("new");
        setLinkProcessID("");
      }
    } catch {
      setProcesses([]);
      setLinkTargetMode("new");
    }
  }

  async function submitLink(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!linkingItem) return;
    setLinkBusy(true);
    setError("");
    setNotice("");
    try {
      const useExisting = linkTargetMode === "existing" && !!linkProcessID;
      const res = await linkAnalysisToVersions({
        analysis_id: linkingItem.analysis_id,
        process_id: useExisting ? linkProcessID : undefined,
        repository: useExisting ? undefined : linkRepo.trim(),
        repository_path: analysisRepository(linkingItem.analysis_id) || undefined,
        process_name: useExisting ? undefined : linkProcessName.trim(),
        level: linkLevel !== "" ? Number(linkLevel) : undefined,
        before_label: linkBeforeLabel.trim() || undefined,
        after_label: linkAfterLabel.trim() || undefined,
      });
      setNotice(
        `Linked analysis ${linkingItem.analysis_id.slice(0, 8)} to "${res.process.name}" (${res.process.repository}): Before = ${res.before_version.label}${res.before_deduplicated ? " (reused)" : ""}, After = ${res.after_version.label}${res.after_deduplicated ? " (reused)" : ""}.`
      );
      setLinkingItem(null);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not link saved analysis to version history.");
    } finally {
      setLinkBusy(false);
    }
  }

  async function open(id: string) {
    setBusy(id);
    setError("");
    try {
      onOpen(await getAnalysis(id));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Analysis unavailable.");
    } finally {
      setBusy("");
    }
  }

  function toggleOne(id: string) {
    setSelected(prev => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  const search = query.trim().toLowerCase();
  const visible = items
    .filter(
      item =>
        (!method || item.method === method) &&
        [item.change_label, item.repository.name, item.repository.revision, item.method, item.analysis_id]
          .join(" ")
          .toLowerCase()
          .includes(search)
    )
    .sort((a, b) => {
      if (sortBy === "name") {
        const left = (a.change_label || a.repository.name || a.analysis_id).toLowerCase();
        const right = (b.change_label || b.repository.name || b.analysis_id).toLowerCase();
        return left.localeCompare(right);
      }
      const ta = a.created_at ? Date.parse(a.created_at) : 0;
      const tb = b.created_at ? Date.parse(b.created_at) : 0;
      if (ta !== tb) return sortBy === "newest" ? tb - ta : ta - tb;
      return a.analysis_id.localeCompare(b.analysis_id);
    });

  function formatTimestamp(iso?: string): string {
    if (!iso) return "";
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return "";
    return date.toLocaleString("id-ID", {
      weekday: "short",
      day: "2-digit",
      month: "short",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  }

  const allVisibleSelected = visible.length > 0 && visible.every(item => selected.has(item.analysis_id));

  function toggleAllVisible() {
    setSelected(prev => {
      const next = new Set(prev);
      if (allVisibleSelected) {
        for (const item of visible) next.delete(item.analysis_id);
      } else {
        for (const item of visible) next.add(item.analysis_id);
      }
      return next;
    });
  }

  async function deleteSelected() {
    const ids = Array.from(selected);
    if (ids.length === 0) return;
    if (!window.confirm(`Delete ${ids.length} selected saved ${ids.length === 1 ? "analysis" : "analyses"}? This cannot be undone.`)) {
      return;
    }
    setDeleting(true);
    setError("");
    const failures: string[] = [];
    for (const id of ids) {
      try {
        await deleteAnalysis(id);
      } catch (reason) {
        failures.push(`${id.slice(0, 8)}: ${reason instanceof Error ? reason.message : "Delete failed."}`);
      }
    }
    setDeleting(false);
    setSelected(new Set());
    if (failures.length > 0) setError(failures.join(" · "));
    setRefresh(n => n + 1);
  }

  return (
    <section className={styles.panel} aria-label="Saved analysis history" data-testid="analysis-history">
      <div className={styles.filters}>
        <label className={styles.searchLabel}>
          <span className={styles.srOnly}>Find reports</span>
          <input
            type="search"
            value={query}
            onChange={e => setQuery(e.target.value)}
            placeholder="Search change name, repository, revision or ID…"
          />
        </label>
        <div className={styles.filterActions}>
          <label htmlFor="history-method-filter" className={styles.srOnly}>Mapping method</label>
          <select id="history-method-filter" aria-label="Mapping method" value={method} onChange={e => setMethod(e.target.value)}>
            <option value="">All methods</option>
            {[...new Set(items.map(item => item.method))].sort().map(value => (
              <option key={value} value={value}>
                {({ bm25: "BM25", semantic: "Semantic", fusion: "BM25 + Semantic", hybrid: "Context-aware Hybrid", configuration: "Configuration (legacy)" })[value] || value}
              </option>
            ))}
          </select>
          <label htmlFor="history-sort-order" className={styles.srOnly}>Sort reports</label>
          <select id="history-sort-order" aria-label="Sort reports" value={sortBy} onChange={e => setSortBy(e.target.value as "newest" | "oldest" | "name")}>
            <option value="newest">Newest first</option>
            <option value="oldest">Oldest first</option>
            <option value="name">Name (A-Z)</option>
          </select>
          {(query || method) && (
            <button
              type="button"
              onClick={() => {
                setQuery("");
                setMethod("");
              }}
            >
              Clear filters
            </button>
          )}
          {selected.size > 0 && (
            <button
              type="button"
              className={styles.deleteBtn}
              disabled={loading || deleting || !!busy}
              onClick={() => void deleteSelected()}
            >
              {deleting ? "Deleting…" : `Delete selected (${selected.size})`}
            </button>
          )}
          <button type="button" disabled={loading || deleting || !!busy} onClick={() => setRefresh(n => n + 1)}>
            Refresh history
          </button>
        </div>
      </div>

      <p role="status" className={styles.count}>
        {loading ? "Loading saved reports…" : `Showing ${visible.length} of ${items.length} saved reports.${selected.size > 0 ? ` ${selected.size} selected.` : ""}`}
      </p>

      {notice && (
        <div role="status" className={styles.noticeRow}>
          <span>{notice}</span>
          {onOpenVersionHistory && (
            <button type="button" onClick={onOpenVersionHistory}>
              Open Version History →
            </button>
          )}
        </div>
      )}
      {error && <p role="alert" className={styles.error}>{error}</p>}

      {linkingItem && (
        <form className={styles.linkPanel} onSubmit={e => void submitLink(e)} data-testid="link-analysis-form">
          <div className={styles.linkHead}>
            <strong>
              Link saved analysis <code>{linkingItem.analysis_id.slice(0, 8)}</code> to Version History
            </strong>
            <button type="button" onClick={() => setLinkingItem(null)}>Cancel</button>
          </div>
          <div className={styles.linkGrid}>
            <label>
              <span>Target process</span>
              <select
                aria-label="Link target process"
                value={linkTargetMode === "existing" ? linkProcessID : "__new__"}
                onChange={e => {
                  if (e.target.value === "__new__") setLinkTargetMode("new");
                  else {
                    setLinkTargetMode("existing");
                    setLinkProcessID(e.target.value);
                  }
                }}
              >
                <option value="__new__">+ Create new process…</option>
                {processes.map(proc => (
                  <option key={proc.id} value={proc.id}>
                    {proc.repository} / {proc.name} ({proc.versions.length} versions)
                  </option>
                ))}
              </select>
            </label>
            {linkTargetMode === "new" && (
              <>
                <label>
                  <span>Repository *</span>
                  <input value={linkRepo} onChange={e => setLinkRepo(e.target.value)} required placeholder="Simple-ERP" />
                </label>
                <label>
                  <span>Process name *</span>
                  <input value={linkProcessName} onChange={e => setLinkProcessName(e.target.value)} required placeholder="Review PR" />
                </label>
              </>
            )}
            <label>
              <span>BPMN level (optional)</span>
              <select aria-label="Link BPMN level" value={linkLevel} onChange={e => setLinkLevel(e.target.value)}>
                <option value="">Unspecified</option>
                <option value="0">Level 0</option>
                <option value="1">Level 1</option>
                <option value="2">Level 2</option>
                <option value="3">Level 3</option>
              </select>
            </label>
            <label>
              <span>Before label (optional)</span>
              <input value={linkBeforeLabel} onChange={e => setLinkBeforeLabel(e.target.value)} placeholder="auto v1" />
            </label>
            <label>
              <span>After label (optional)</span>
              <input value={linkAfterLabel} onChange={e => setLinkAfterLabel(e.target.value)} placeholder="auto v2" />
            </label>
          </div>
          <div className={styles.linkFoot}>
            <small>Both saved Before and After BPMN XML files will be stored (or reused if already saved for this process).</small>
            <button type="submit" disabled={linkBusy}>
              {linkBusy ? "Linking…" : "Confirm link to version history"}
            </button>
          </div>
        </form>
      )}
      {!loading && !error && !items.length && <p className={styles.empty}>No saved reports yet.</p>}
      {!loading && !!items.length && !visible.length && (
        <p className={styles.empty}>No matching reports. Change the search or clear filters.</p>
      )}

      {visible.length > 0 && (
        <div className={styles.body}>
          <div className={styles.tableHead}>
            <input
              type="checkbox"
              className={styles.checkbox}
              aria-label="Select all visible saved analyses"
              checked={allVisibleSelected}
              disabled={deleting}
              onChange={toggleAllVisible}
            />
            <span>Report</span>
            <span>Saved</span>
            <span>Changes</span>
            <span>Candidates</span>
            <span>Unresolved</span>
            <span />
          </div>
          {visible.map(item => (
            <article key={item.analysis_id} data-selected={selected.has(item.analysis_id) || undefined}>
              <input
                type="checkbox"
                className={styles.checkbox}
                aria-label={`Select ${item.change_label || item.repository.name || item.analysis_id}`}
                checked={selected.has(item.analysis_id)}
                disabled={deleting}
                onChange={() => toggleOne(item.analysis_id)}
              />
              <div className={styles.reportCell}>
                <b>{item.change_label || item.repository.name || "Unnamed repository"}</b>
                <small>
                  {[
                    item.change_label && item.repository.name,
                    item.repository.revision === "unspecified" ? "Local snapshot" : item.repository.revision,
                    item.method,
                  ]
                    .filter(Boolean)
                    .join(" · ")}{" "}
                  · <code title={item.analysis_id}>{item.analysis_id.slice(0, 8)}</code>
                </small>
              </div>
              <span className={styles.dateCell}>{formatTimestamp(item.created_at) || "—"}</span>
              <span className={styles.numCell}>{item.changes}</span>
              <span className={styles.numCell}>{item.candidates}</span>
              <span className={styles.numCell} data-warn={item.unresolved > 0 || undefined}>
                {item.unresolved}
              </span>
              <div className={styles.rowActions}>
                <button type="button" className={styles.linkActionBtn} disabled={Boolean(busy) || deleting} onClick={() => void startLink(item)}>
                  Link versions
                </button>
                <button type="button" className={styles.openBtn} disabled={Boolean(busy) || deleting} onClick={() => void open(item.analysis_id)}>
                  {busy === item.analysis_id ? "Opening…" : "Open report"}
                </button>
              </div>
            </article>
          ))}
        </div>
      )}
    </section>
  );
}
