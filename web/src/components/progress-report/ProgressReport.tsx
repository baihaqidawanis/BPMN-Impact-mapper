import styles from "./ProgressReport.module.css";
import { E3Panel } from "./E3Panel";
import { ResultTabs } from "./ResultTabs";
import { GlossaryPanel, ProgressPanel, RetrievalPanel, V7Panel } from "./panels";

// Temporary progress report for supervision meetings; remove after the thesis results are final.
export function ProgressReport() {
  return (
    <div className={styles.page}>
      <ResultTabs panels={[
        { id: "progress", label: "Progress since last week", content: <ProgressPanel /> },
        { id: "e3", label: "E3 planning (30 runs)", content: <E3Panel /> },
        { id: "retrieval", label: "Retrieval methods & RRF k", content: <RetrievalPanel /> },
        { id: "v7", label: "v7 cross-language retrieval", content: <V7Panel /> },
        { id: "glossary", label: "How to read the numbers", content: <GlossaryPanel /> },
      ]} />
    </div>
  );
}
