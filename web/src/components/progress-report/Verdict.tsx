import styles from "./ProgressReport.module.css";

// Short "is this good?" reading under each table, with the reason in words.
export function Verdict({ tone, children }: { tone: "good" | "mixed" | "weak"; children: React.ReactNode }) {
  const label = { good: "Good:", mixed: "Mixed:", weak: "Weak:" }[tone];
  return <p className={`${styles.verdict} ${styles[tone]}`}><b>{label}</b>{children}</p>;
}

// Hover text for column headers.
export const TIP: Record<string, string> = {
  MAP: "Mean average precision: rewards reference files near rank 1. 1.0 = every reference file at the top; 0.3 ≈ files around rank 3. Lower than R@10 by design.",
  MRR: "Mean reciprocal rank: 1 / rank of the first reference file (rank 1 = 1, rank 2 = 0.5, rank 3 = 0.33). 0.31 ≈ first correct file around rank 3.",
  "P@10": "Share of the Top 10 that are reference files. Max 0.1–0.2 here because cases have one or two reference files.",
  "R@5": "Share of reference files found in the Top 5. Above 0.8 is good.",
  "R@10": "Share of reference files found in the Top 10, which the planner reads in full. Main number; above 0.9 is good.",
  U: "Mann-Whitney U statistic comparing rules on vs off.",
  p: "Chance of a difference this large if both modes were equal. Below 0.05 = significant. Lower is better.",
  F1: "Balance of precision and recall of the files the plan edits. 1.0 = exactly the reference files; above 0.8 is good.",
  P: "Precision: share of the plan's edited files that are reference files.",
  R: "Recall: share of the reference files the plan edits.",
};
