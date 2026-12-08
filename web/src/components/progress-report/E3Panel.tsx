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
  "redo-holdout": "Redo Goods Receipt (held-out)", "switch-holdout": "Switch pembayaran supplier (held-out)",
  "add-task": "Tambah task", "add-xor": "Tambah XOR", combined: "Gabungan", unchanged: "Kontrol (tanpa perubahan)",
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
        <h2>Hasil E3 · Simple-ERP</h2>
        <p>
          {runs.length} run di build <code>freeze-eval-v5</code>, model <code>qwen3.5:35b-a3b-q4_K_M</code>, 8 Desember 2026.
          F1 file menghitung perubahan pada file yang sudah ada. Nilai rubrik menunggu penilaian buta.
        </p>
      </header>

      <section>
        <h2>Aturan pola nyala vs mati</h2>
        <table className={styles.table}>
          <thead>
            <tr><th>Kasus</th><th title={TIP.F1}>F1 nyala (seed 42/43/44)</th><th>Rata-rata nyala</th><th title={TIP.F1}>F1 mati (seed 42/43/44)</th><th>Rata-rata mati</th><th title={TIP.U}>U</th><th title={TIP.p}>p</th></tr>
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
                  <td>Keempat pola (12 run per mode)</td><td /><td><b>{fmt(mean(t.on))}</b></td><td /><td>{fmt(mean(t.off))}</td>
                  <td>{t.u.toFixed(1)}</td><td>{t.p.toFixed(3)}</td>
                </tr>
              );
            })()}
          </tbody>
        </table>
        <p className={styles.note}>Uji Mann-Whitney U eksak dua sisi. Dengan tiga run per mode, p terkecil yang mungkin untuk satu kasus adalah 0,10.</p>
        <Verdict tone="mixed">Menjanjikan, tapi belum terbukti. Aturan nyala lebih baik di keempat pola (rata-rata F1 0,79 vs 0,56, plan gagal lebih sedikit, run lebih cepat), tapi p = 0,119 masih di atas 0,05, jadi 12 run per mode belum cukup untuk disebut signifikan. Redo kasus terlemah (0,44 walau aturan nyala).</Verdict>
      </section>

      <section>
        <h2>Kasus held-out dan umum (aturan nyala, seed 42)</h2>
        <RunTable rows={other} />
        <Verdict tone="mixed">Kasus yang tidak dipakai saat membuat aturan: tambah task dan gabungan mencapai F1 1,0, tambah XOR 0,8. Dua kasus pola held-out cuma 0,5 (redo menemukan file jawabannya tapi juga mengubah dua file lain; switch menemukan satu dari dua). Kasus kontrol dengan benar melaporkan tidak ada perubahan.</Verdict>
      </section>

      <section>
        <h2>Semua run pola</h2>
        <RunTable rows={pattern} />
      </section>
    </>
  );
}


function RunTable({ rows }: { rows: Run[] }) {
  return (
    <table className={styles.table}>
      <thead>
        <tr><th>Run</th><th>Kasus</th><th>Aturan</th><th>Seed</th><th>Status</th><th title={TIP.P}>P</th><th title={TIP.R}>R</th><th title={TIP.F1}>F1</th><th>Menit</th><th>Analisis</th></tr>
      </thead>
      <tbody>
        {rows.map(r => (
          <tr key={r.run}>
            <td>{r.run}</td><td>{LABEL[r.case] ?? r.case}</td><td>{r.mode}</td><td>{r.seed}</td><td>{r.status}</td>
            <td>{fmt(r.files?.precision)}</td><td>{fmt(r.files?.recall)}</td><td><b>{fmt(r.files?.f1)}</b></td>
            <td>{minutes(r.active_ms)}</td>
            <td>{r.analysis_id ? <a href={`/?analysis=${r.analysis_id}`}>buka</a> : "–"}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
