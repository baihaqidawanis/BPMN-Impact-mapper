import data from "@/data/e3-v5-results.json";
import styles from "./ProgressReport.module.css";
import { TIP, Verdict } from "./Verdict";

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

export function E3Panel() {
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
            <tr><th>Case</th><th title={TIP.F1}>F1 on (seed 42/43/44)</th><th>Mean on</th><th title={TIP.F1}>F1 off (seed 42/43/44)</th><th>Mean off</th><th title={TIP.U}>U</th><th title={TIP.p}>p</th></tr>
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
        <Verdict tone="mixed">Promising, not yet proven. Rules on beat rules off in all four patterns (mean F1 0.79 vs 0.56, with fewer failed plans and shorter runs), but p = 0.119 is above 0.05, so 12 runs per mode are too few to call it significant. Redo is the weak case (0.44 even with rules on).</Verdict>
      </section>

      <section>
        <h2>Held-out and generic cases (rules on, seed 42)</h2>
        <RunTable rows={other} />
        <Verdict tone="mixed">New cases the rules were not built on: add task and combined reach F1 1.0 and add XOR 0.8; the two held-out pattern cases reach only 0.5 (redo finds its reference file but also edits two extra files; switch finds one of two). The control case correctly reports no change.</Verdict>
      </section>

      <section>
        <h2>All pattern runs</h2>
        <RunTable rows={pattern} />
      </section>
    </>
  );
}


function RunTable({ rows }: { rows: Run[] }) {
  return (
    <table className={styles.table}>
      <thead>
        <tr><th>Run</th><th>Case</th><th>Rules</th><th>Seed</th><th>Status</th><th title={TIP.P}>P</th><th title={TIP.R}>R</th><th title={TIP.F1}>F1</th><th>Minutes</th><th>Analysis</th></tr>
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
