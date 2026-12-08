import styles from "./ProgressReport.module.css";
import { E3Panel } from "./E3Panel";
import { ResultTabs } from "./ResultTabs";
import { GlossaryPanel, ProgressPanel, RetrievalPanel, V7Panel } from "./panels";

// Temporary progress report for supervision meetings; remove after the thesis results are final.
export function ProgressReport() {
  return (
    <div className={styles.page}>
      <ResultTabs panels={[
        { id: "progress", label: "Progres minggu ini", content: <ProgressPanel /> },
        { id: "e3", label: "Planning E3 (30 run)", content: <E3Panel /> },
        { id: "retrieval", label: "Metode retrieval & RRF k", content: <RetrievalPanel /> },
        { id: "v7", label: "v7 retrieval lintas bahasa", content: <V7Panel /> },
        { id: "glossary", label: "Cara membaca angka", content: <GlossaryPanel /> },
      ]} />
    </div>
  );
}
