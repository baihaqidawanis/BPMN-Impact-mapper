import styles from "./ProgressReport.module.css";

// Short "is this good?" reading under each table, with the reason in words.
export function Verdict({ tone, children }: { tone: "good" | "mixed" | "weak"; children: React.ReactNode }) {
  const label = { good: "Bagus:", mixed: "Lumayan:", weak: "Kurang:" }[tone];
  return <p className={`${styles.verdict} ${styles[tone]}`}><b>{label}</b>{children}</p>;
}

// Hover text for column headers.
export const TIP: Record<string, string> = {
  MAP: "Seberapa dekat file jawaban ke peringkat 1. Nilai 1 berarti semua file jawaban ada paling atas; sekitar 0,3 berarti rata-rata di peringkat 3. Wajar lebih kecil dari R@10.",
  MRR: "1 dibagi peringkat file jawaban pertama (peringkat 1 = 1, peringkat 2 = 0,5, peringkat 3 = 0,33). Nilai 0,31 berarti file benar pertama ada di sekitar peringkat 3.",
  "P@10": "Porsi file jawaban di antara 10 teratas. Maksimal cuma 0,1 sampai 0,2 karena tiap kasus hanya punya 1 atau 2 file jawaban.",
  "R@5": "Porsi file jawaban yang masuk 5 teratas. Di atas 0,8 sudah bagus.",
  "R@10": "Porsi file jawaban yang masuk 10 teratas, yang semuanya dibaca planner. Ini angka utama; di atas 0,9 bagus.",
  U: "Statistik uji Mann-Whitney untuk membandingkan aturan pola nyala dan mati.",
  p: "Peluang selisih sebesar ini muncul kebetulan kalau dua mode sebenarnya sama. Di bawah 0,05 berarti signifikan. Makin kecil makin meyakinkan.",
  F1: "Gabungan presisi dan recall file yang diubah plan. 1 berarti tepat sama dengan file jawaban; di atas 0,8 bagus.",
  P: "Presisi: dari file yang diubah plan, berapa yang memang file jawaban.",
  R: "Recall: dari file jawaban, berapa yang ikut diubah plan.",
};
