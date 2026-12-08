import data from "@/data/e3-v5-results.json";
import styles from "./page.module.css";
import { ResultTabs } from "./ResultTabs";
import { ProgressPanel, RetrievalPanel, V7Panel } from "./panels";

// Temporary view of the E3 v5 campaign (Simple-ERP, 30 runs, build
// freeze-eval-v5). Data: experiments/eval-v5/results.json, copied to
// src/data when the page was made; rubric scores follow after blind grading.

type Run = {
  run: string; case: string; mode: string; seed: string; analysis_id: string; status: string; active_ms: string;
  detectors: string[]; files: { precision: number | null; recall: number; f1: number; new_files: string[] } | null;
};
type Test = { on: number[]; off: number[]; u: number; p: number };

const runs = (data.runs as Run[]).slice().sort((a, b) => Number(a.run) - Number(b.run));
const tests = data.tests as Record<string, Test>;
const PATTERN = ["skip", "redo", "switch", "nfc"];
const LABEL: Record<string, string> = {
  skip: "Skip τ Level 2", redo: "Redo τ", switch: "Switch τ", nfc: "NFC Level 3",
  "redo-holdout": "Redo Goods Receipt (held-out)", "switch-holdout": "Switch supplier payment (held-out)",
  "add-task": "Add task", "add-xor": "Add XOR", combined: "Combined", unchanged: "Control (no change)",
};

const mean = (xs: number[]) => (xs.length ? xs.reduce((s, x) => s + x, 0) / xs.length : 0);
const fmt = (x: number | null | undefined) => (x === null || x === undefined ? "–" : x.toFixed(2));
const minutes = (ms: string) => (ms ? (Number(ms) / 60000).toFixed(1) : "–");

function E3Panel() {
  const pattern = runs.filter(r => PATTERN.includes(r.case));
  const other = runs.filter(r => !PATTERN.includes(r.case));
  return (
    <>
      <header>
        <h2>E3 results · Simple-ERP</h2>
        <p>
          {runs.length} runs on build <code>freeze-eval-v5</code>, model <code>qwen3.5:35b-a3b-q4_K_M</code>, 8 December 2026.
          File F1 counts edits of existing files. Rubric scores are pending blind grading.
        </p>
      </header>

      <section>
        <h2>Pattern rules on vs off</h2>
        <table className={styles.table}>
          <thead>
            <tr><th>Case</th><th>F1 on (seed 42/43/44)</th><th>Mean on</th><th>F1 off (seed 42/43/44)</th><th>Mean off</th><th>U</th><th>p</th></tr>
          </thead>
          <tbody>
            {PATTERN.map(c => {
              const t = tests[`${c}/f1`];
              return (
                <tr key={c}>
                  <td>{LABEL[c]}</td>
                  <td>{t.on.map(fmt).join(" / ")}</td><td><b>{fmt(mean(t.on))}</b></td>
                  <td>{t.off.map(fmt).join(" / ")}</td><td>{fmt(mean(t.off))}</td>
                  <td>{t.u.toFixed(1)}</td><td>{t.p.toFixed(3)}</td>
                </tr>
              );
            })}
            {(() => {
              const t = tests["all pattern cases/f1"];
              return (
                <tr className={styles.total}>
                  <td>All four patterns (12 runs per mode)</td><td /><td><b>{fmt(mean(t.on))}</b></td><td /><td>{fmt(mean(t.off))}</td>
                  <td>{t.u.toFixed(1)}</td><td>{t.p.toFixed(3)}</td>
                </tr>
              );
            })()}
          </tbody>
        </table>
        <p className={styles.note}>Two-sided exact Mann-Whitney U. With three runs per mode the smallest possible p for one case is 0.10.</p>
      </section>

      <section>
        <h2>Held-out and generic cases (rules on, seed 42)</h2>
        <RunTable rows={other} />
      </section>

      <section>
        <h2>All pattern runs</h2>
        <RunTable rows={pattern} />
      </section>
    </>
  );
}

export default function ResultsPage() {
  return (
    <main className={styles.page}>
      <h1>BPMN Impact Mapper · results (temporary)</h1>
      <ResultTabs panels={[
        { id: "progress", label: "Progress since last week", content: <ProgressPanel /> },
        { id: "e3", label: "E3 planning (30 runs)", content: <E3Panel /> },
        { id: "retrieval", label: "Retrieval methods & RRF k", content: <RetrievalPanel /> },
        { id: "v7", label: "v7 cross-language retrieval", content: <V7Panel /> },
      ]} />
    </main>
  );
}

function RunTable({ rows }: { rows: Run[] }) {
  return (
    <table className={styles.table}>
      <thead>
        <tr><th>Run</th><th>Case</th><th>Rules</th><th>Seed</th><th>Status</th><th>P</th><th>R</th><th>F1</th><th>Minutes</th><th>Analysis</th></tr>
      </thead>
      <tbody>
        {rows.map(r => (
          <tr key={r.run}>
            <td>{r.run}</td><td>{LABEL[r.case] ?? r.case}</td><td>{r.mode}</td><td>{r.seed}</td><td>{r.status}</td>
            <td>{fmt(r.files?.precision)}</td><td>{fmt(r.files?.recall)}</td><td><b>{fmt(r.files?.f1)}</b></td>
            <td>{minutes(r.active_ms)}</td>
            <td>{r.analysis_id ? <a href={`/?analysis=${r.analysis_id}`}>open</a> : "–"}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
