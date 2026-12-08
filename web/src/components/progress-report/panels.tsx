import styles from "./ProgressReport.module.css";
import { TIP, Verdict } from "./Verdict";

const Head = ({ cols }: { cols: string[] }) => (
  <thead><tr>{cols.map(c => <th key={c} title={TIP[c]}>{c}</th>)}</tr></thead>
);

// Numbers below are copied from saved outputs:
// - methods and ablation: outputs/rrf-k-sweep-poc7-2026-12-05 (k60) and outputs/hybrid-ablation-2026-12-07
// - RRF k: outputs/rrf-k-sweep-poc7-2026-12-05/RINGKASAN.md
// - encoder and v7: docs/EVALUATION-FREEZE-v6.md and docs/EVALUATION-FREEZE-v7.md

export function ProgressPanel() {
  const days: { date: string; items: string[] }[] = [
    { date: "2 Dec", items: ["Planner quality and efficiency fixes on the development set", "Repository ZIP upload and deploy package for the lab server"] },
    { date: "4 Dec", items: ["Planning per file (Ultra Light v10), checklist, SQL write facts, BPMN annotations"] },
    { date: "5 Dec", items: ["Three review modes: Detailed, Standard, Fast", "Lecturer requests started: retrieval per method, RRF k sensitivity, multi-level BPMN (feature built)"] },
    { date: "6 Dec", items: ["Invisible task (τ) rule book: skip, redo, switch drawn as direct flows", "RRF k = 60 kept after the sweep"] },
    { date: "7 Dec", items: ["Validators for SQL columns and Go struct members", "Hybrid component ablation and τ retrieval benchmark", "Evaluation design E1–E3 and first frozen builds"] },
    { date: "8 Dec", items: ["Frozen build freeze-eval-v5: E3 30 runs on Simple-ERP, 8 runs on Simple-Cuti", "v6 pattern-rule fixes and two new held-out cases (frozen, not run)", "Encoder comparison MiniLM vs multilingual E5: MiniLM kept", "v7 query bridge and paired files: Simple-Cuti 5/10 → 9/10 reference files reaching the planner; frozen as freeze-eval-v7"] },
  ];
  const requests: [string, string, string][] = [
    ["Retrieval per method (BM25, Semantic, Fusion, Hybrid)", "Done", "7 cases, see the Retrieval tab"],
    ["RRF k sensitivity", "Done for k = 20, 60, 80", "Hybrid MAP 0.329 / 0.326 / 0.326; k = 60 kept"],
    ["Multi-level BPMN", "Feature done", "Labelled on/off evaluation planned after the v7 test"],
    ["Planning evaluation on a frozen build", "Done (F1)", "Blind rubric grading in progress"],
    ["Cross-repository check", "Done (descriptive)", "Simple-Cuti; low recall traced to label/code language"],
  ];
  return (
    <>
      <section>
        <h2>Headline numbers</h2>
        <ul className={styles.list}>
          <li>Pattern rules on vs off (E3, 12 runs each): mean file F1 <b>0.79</b> vs <b>0.56</b>; failed plans 1 vs 3; mean time 3.4 vs 5.2 min (Mann-Whitney U = 99, p = 0.119).</li>
          <li>Hybrid retrieval on 7 cases: Recall@10 <b>0.905</b>, MAP 0.326; BM25, Semantic and Fusion stay under Recall@10 0.11.</li>
          <li>Pattern detectors (E1, 25 BPMN pairs): Skip 3/3, Redo 2/2, Switch 3/3, NFC 2/3 (NFC Level 2 drawn with call activities is missed); no detector fired on the 14 pairs without a pattern.</li>
          <li>Simple-Cuti (Indonesian labels, English code): reference files reaching the planner 5/10 in v5 → <b>9/10</b> with the v7 query bridge and paired files; Simple-ERP stays 10/10.</li>
        </ul>
        <Verdict tone="good">Retrieval and v7 are clear results. Planning with the pattern rules is better in every pattern case but not yet statistically significant (p = 0.119 &gt; 0.05).</Verdict>
      </section>
      <section>
        <h2>Lecturer requests</h2>
        <table className={styles.table}>
          <thead><tr><th>Request</th><th>Status</th><th>Note</th></tr></thead>
          <tbody>{requests.map(([r, s, n]) => <tr key={r}><td>{r}</td><td><b>{s}</b></td><td>{n}</td></tr>)}</tbody>
        </table>
      </section>
      <section>
        <h2>Work by day</h2>
        <table className={styles.table}>
          <tbody>
            {days.map(d => (
              <tr key={d.date}><td><b>{d.date}</b></td><td><ul className={styles.list}>{d.items.map(i => <li key={i}>{i}</li>)}</ul></td></tr>
            ))}
          </tbody>
        </table>
      </section>
    </>
  );
}

export function RetrievalPanel() {
  const methods: [string, string, string, string, string, string][] = [
    ["BM25", "0.048", "0.071", "0.014", "0.036", "0.071"],
    ["Semantic", "0.011", "0.022", "0.014", "0.036", "0.071"],
    ["Fusion (BM25 + Semantic, RRF)", "0.031", "0.048", "0.021", "0.071", "0.107"],
    ["Hybrid (with BPMN context)", "0.326", "0.310", "0.148", "0.833", "0.905"],
  ];
  const ks: [string, string, string, string][] = [
    ["20", "0.329", "0.321", "0.833"],
    ["60 (used)", "0.326", "0.310", "0.833"],
    ["80", "0.326", "0.310", "0.833"],
  ];
  const contribution: [string, string, string][] = [
    ["BM25 alone, no BPMN context", "0.071", "0.048"],
    ["Semantic alone, no BPMN context", "0.071", "0.011"],
    ["BM25 + Semantic (Fusion), no BPMN context", "0.107", "0.031"],
    ["Hybrid without change context", "0.107", "0.050"],
    ["Hybrid (BM25 + Semantic + BPMN context)", "0.905", "0.326"],
  ];
  const ablation: [string, string, string, string][] = [
    ["Hybrid (production)", "0.326", "0.833", "0.905"],
    ["Without change context", "0.050", "0.071", "0.107"],
    ["BM25 without branch context", "0.232", "0.357", "0.571"],
    ["Semantic without process context", "0.217", "0.440", "0.726"],
    ["RRF per artifact instead of per file", "0.317", "0.726", "0.905"],
  ];
  return (
    <>
      <section>
        <h2>Four retrieval methods (7 cases, RRF k = 60)</h2>
        <table className={styles.table}>
          <Head cols={["Method", "MAP", "MRR", "P@10", "R@5", "R@10"]} />
          <tbody>{methods.map(m => <tr key={m[0]}>{m.map((v, i) => <td key={i}>{i === 0 ? v : <b>{v}</b>}</td>)}</tr>)}</tbody>
        </table>
        <p className={styles.note}>Simple-ERP c934497, Top 10, two deterministic repetitions with identical ranks. P@10 is at most 0.1–0.2 because each case has one or two reference files.</p>
        <Verdict tone="good">Hybrid finds 9 of 10 reference files in the Top 10 the planner reads; the other three methods find about 1 in 10. MAP and MRR are lower because the files sit around rank 2 to 5 instead of rank 1; the planner still sees them, so ranking inside the Top 10 is the remaining improvement.</Verdict>
      </section>
      <section>
        <h2>RRF k sensitivity (Hybrid, 7 cases)</h2>
        <table className={styles.table}>
          <Head cols={["k", "MAP", "MRR", "R@5"]} />
          <tbody>{ks.map(k => <tr key={k[0]}>{k.map((v, i) => <td key={i}>{v}</td>)}</tr>)}</tbody>
        </table>
        <p className={styles.note}>BM25 and Semantic do not use RRF; Fusion is the same at every k. Only NFC (0.500 → 0.458) and supplier payment (0.393 → 0.417) move, in opposite directions, so k = 60 from the original RRF paper is kept.</p>
        <Verdict tone="good">The result does not depend on k, so the choice of k is not a weak point.</Verdict>
      </section>
      <section>
        <h2>Contribution of BM25, Semantic and BPMN context</h2>
        <table className={styles.table}>
          <Head cols={["Configuration", "R@10", "MAP"]} />
          <tbody>{contribution.map(c => <tr key={c[0]}>{c.map((v, i) => <td key={i}>{v}</td>)}</tr>)}</tbody>
        </table>
        <p className={styles.note}>BPMN context (the activities before and after the change, branch conditions, process name) adds about +0.80 Recall@10; combining BM25 and Semantic without it adds about +0.04. Which lane matters more once context is present (Hybrid with only BM25 vs only Semantic) has not been measured.</p>
        <Verdict tone="good">BPMN context is the method&apos;s own contribution and gives almost all of the gain. Open point: the share of BM25 versus Semantic once context is added.</Verdict>
      </section>
      <section>
        <h2>Hybrid ablation (one component off at a time)</h2>
        <table className={styles.table}>
          <Head cols={["Variant", "MAP", "R@5", "R@10"]} />
          <tbody>{ablation.map(a => <tr key={a[0]}>{a.map((v, i) => <td key={i}>{v}</td>)}</tr>)}</tbody>
        </table>
        <Verdict tone="good">Every component helps: removing any of them lowers Recall@10 or MAP, and removing change context breaks retrieval. Per-file RRF (production) keeps the same Recall@10 as per-artifact RRF with a higher MAP and R@5.</Verdict>
      </section>
    </>
  );
}

export function V7Panel() {
  const rows: [string, string, string, string, string][] = [
    ["Simple-ERP, 6 cases", "10", "10", "10", "10"],
    ["Simple-Cuti skip", "2", "0", "0", "2"],
    ["Simple-Cuti redo", "3", "2", "3", "3"],
    ["Simple-Cuti switch", "2", "2", "2", "2"],
    ["Simple-Cuti add task", "3", "1", "1", "2"],
    ["Simple-Cuti total", "10", "5", "6", "9"],
  ];
  return (
    <>
      <section>
        <h2>Why Simple-Cuti scored low</h2>
        <p>Simple-Cuti labels are Indonesian only (“Setujui permintaan cuti”) while its code is English (<code>Service.Review</code>, <code>LeaveRequest</code>). BM25 finds no shared word and MiniLM stays under its threshold: in Simple-Cuti skip none of the 20 Top 10 results carries a semantic score, against 20 of 20 in Simple-ERP skip, whose labels borrow code words (“Submit adjustment”, “DRAFT”).</p>
      </section>
      <section>
        <h2>Encoder: MiniLM vs multilingual E5</h2>
        <table className={styles.table}>
          <thead><tr><th></th><th>MiniLM</th><th>E5</th></tr></thead>
          <tbody>
            <tr><td>Simple-ERP reference files in Top 10 (9 cases)</td><td>19/19</td><td>19/19</td></tr>
            <tr><td>Simple-Cuti reference files in Top 10 (4 cases)</td><td><b>5/10</b></td><td>4/10</td></tr>
          </tbody>
        </table>
        <p className={styles.note}>Decision rule written before the numbers; MiniLM kept. With the MiniLM threshold (0.25) every E5 result passed, so E5 was not tested with a calibrated threshold.</p>
        <Verdict tone="mixed">Changing the encoder did not fix Simple-Cuti, which pointed to the query wording rather than the model; that led to v7.</Verdict>
      </section>
      <section>
        <h2>v7: query bridge and paired files</h2>
        <p>The query bridge lets the local model pick, for each BPMN label, words from the repository&apos;s own identifier vocabulary (words outside it are dropped). Paired files add the test of a ranked file and the code of a ranked test.</p>
        <table className={styles.table}>
          <thead><tr><th>Case</th><th>Reference files</th><th>v6</th><th>v7 paired files only</th><th>v7 full</th></tr></thead>
          <tbody>{rows.map(r => <tr key={r[0]}>{r.map((v, i) => <td key={i}>{v}</td>)}</tr>)}</tbody>
        </table>
        <p className={styles.note}>Count of reference files among the files the planner receives (Top 10 per change plus up to three related files). Rule written before the numbers: v7 is used only if Simple-Cuti exceeds 5/10 and no Simple-ERP case loses a file. <b>v7 passed</b> and is frozen as <code>freeze-eval-v7</code>. Words the model chose for Simple-Cuti skip: approve, request, review, leave, decision. On Simple-ERP redo the reference file stays in the list but moves from rank 2 to rank 10.</p>
        <Verdict tone="good">Simple-Cuti rises from 5/10 to 9/10 and Simple-ERP loses nothing. Caveat: v7 was designed after seeing these Simple-Cuti failures, so a repository not used during design is still needed to confirm it.</Verdict>
      </section>
    </>
  );
}

export function GlossaryPanel() {
  const terms: [string, string][] = [
    ["Recall@10 (R@10)", "Share of the reference files found in the Top 10. The planner reads the whole Top 10, so this is the number that matters most here."],
    ["MRR", "How early the first reference file appears: rank 1 gives 1, rank 2 gives 0.5, rank 3 gives 0.33. Hybrid's 0.31 means the first reference file is around rank 3 on average."],
    ["MAP", "Average precision over all reference files at their ranks. Low values with a high R@10 mean the files are found but not always at the top."],
    ["P@10", "Share of the Top 10 that are reference files. With one or two reference files per case it is at most 0.1 or 0.2."],
    ["File P / R / F1", "Precision, recall and F1 of the files a plan proposes to edit against the reference files of the case."],
    ["Change context", "The BPMN around the changed element: activities directly before and after, branch conditions and the process name, added to the search query."],
    ["Branch context (BM25)", "Labels and conditions of the gateway branches, added to the BM25 query."],
    ["Process context (Semantic)", "The process name added to the semantic query."],
    ["U and p (Mann-Whitney)", "U compares the two groups of F1 values; p is the chance of a difference this large if the modes were equal. p < 0.05 is significant; the pooled E3 test gives p = 0.119, a consistent direction that is not yet significant."],
    ["Seeds 42 / 43 / 44", "Fixed random seeds of the model. All three are reported to show the spread; no seed is chosen as best."],
    ["RRF k", "Constant of reciprocal rank fusion; a larger k flattens the weight of top ranks. k = 20, 60 and 80 give almost the same result, so the standard k = 60 is used."],
  ];
  return (
    <section>
      <h2>How to read the numbers</h2>
      <table className={styles.table}>
        <tbody>{terms.map(([t, d]) => <tr key={t}><td><b>{t}</b></td><td>{d}</td></tr>)}</tbody>
      </table>
    </section>
  );
}
