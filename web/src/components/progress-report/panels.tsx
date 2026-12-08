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
    { date: "2 Des", items: ["Perbaikan mutu dan kecepatan planner di data pengembangan", "Upload repo lewat ZIP dan paket deploy untuk server lab"] },
    { date: "4 Des", items: ["Planning per file (Ultra Light v10), checklist, fakta penulisan SQL, anotasi BPMN"] },
    { date: "5 Des", items: ["Tiga mode review: Detailed, Standard, Fast", "Mulai permintaan dosen: retrieval per metode, uji RRF k, BPMN multi-level (fiturnya sudah jadi)"] },
    { date: "6 Des", items: ["Aturan task tak terlihat (τ): skip, redo, switch yang digambar sebagai panah langsung", "RRF k = 60 dipertahankan setelah diuji"] },
    { date: "7 Des", items: ["Validator kolom SQL dan field struct Go", "Ablasi komponen Hybrid dan benchmark retrieval τ", "Desain evaluasi E1 sampai E3 dan build beku pertama"] },
    { date: "8 Des", items: ["Build beku freeze-eval-v5: E3 30 run di Simple-ERP, 8 run di Simple-Cuti", "Perbaikan aturan pola v6 dan dua kasus held-out baru (dibekukan, belum dijalankan)", "Bandingkan encoder MiniLM dan E5 multibahasa: MiniLM tetap dipakai", "v7 jembatan istilah dan pasangan file: file jawaban Simple-Cuti di laporan naik dari 5/10 ke 9/10, tapi yang sampai ke planner hanya 4/10 ke 5/10 (koreksi setelah ditelusuri)"] },
  ];
  const requests: [string, string, string][] = [
    ["Retrieval per metode (BM25, Semantic, Fusion, Hybrid)", "Selesai", "7 kasus, lihat tab Retrieval"],
    ["Uji sensitivitas RRF k", "Selesai untuk k = 20, 60, 80", "MAP Hybrid 0,329 / 0,326 / 0,326; k = 60 dipakai"],
    ["BPMN multi-level", "Fitur selesai", "Uji nyala/mati menyusul setelah tes v7"],
    ["Evaluasi planning di build beku", "Selesai (F1)", "Penilaian rubrik buta masih berjalan"],
    ["Cek di repo lain", "Selesai (deskriptif)", "Simple-Cuti; recall rendah karena beda bahasa label dan kode"],
  ];
  return (
    <>
      <section>
        <h2>Angka utama</h2>
        <ul className={styles.list}>
          <li>Aturan pola nyala vs mati (E3, 12 run per mode): rata-rata F1 file <b>0,79</b> vs <b>0,56</b>; plan gagal 1 vs 3; waktu rata-rata 3,4 vs 5,2 menit (Mann-Whitney U = 99, p = 0,119).</li>
          <li>Retrieval Hybrid di 7 kasus: Recall@10 <b>0,905</b>, artinya 9 dari 10 file jawaban masuk 10 teratas. BM25, Semantic dan Fusion masing-masing di bawah 0,11.</li>
          <li>Detektor pola (E1, 25 pasang BPMN): Skip 3/3, Redo 2/2, Switch 3/3, NFC 2/3 (NFC Level 2 yang digambar dengan call activity terlewat). Di 14 pasang tanpa pola, tidak ada detektor yang salah menyala.</li>
          <li>Simple-Cuti (label BPMN bahasa Indonesia, kode bahasa Inggris): dengan v7, file jawaban di 10 teratas laporan naik dari 5/10 ke <b>9/10</b>, tapi yang sampai ke planner hanya dari 4/10 ke 5/10 karena hilang saat penggabungan flow. Simple-ERP tetap 10/10 di kedua tahap.</li>
        </ul>
        <Verdict tone="mixed">Retrieval Simple-ERP hasilnya jelas. Di Simple-Cuti, v7 bekerja di pencarian tapi filenya hilang sebelum sampai ke planner; perbaikannya masuk v8. Planning dengan aturan pola lebih baik di semua kasus pola, tapi secara statistik belum signifikan (p = 0,119, batasnya 0,05).</Verdict>
      </section>
      <section>
        <h2>Permintaan dosen</h2>
        <table className={styles.table}>
          <thead><tr><th>Permintaan</th><th>Status</th><th>Catatan</th></tr></thead>
          <tbody>{requests.map(([r, s, n]) => <tr key={r}><td>{r}</td><td><b>{s}</b></td><td>{n}</td></tr>)}</tbody>
        </table>
      </section>
      <section>
        <h2>Pekerjaan per hari</h2>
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
    ["Hybrid (dengan konteks BPMN)", "0.326", "0.310", "0.148", "0.833", "0.905"],
  ];
  const ks: [string, string, string, string][] = [
    ["20", "0.329", "0.321", "0.833"],
    ["60 (dipakai)", "0.326", "0.310", "0.833"],
    ["80", "0.326", "0.310", "0.833"],
  ];
  const contribution: [string, string, string][] = [
    ["BM25 saja, tanpa konteks BPMN", "0.071", "0.048"],
    ["Semantic saja, tanpa konteks BPMN", "0.071", "0.011"],
    ["BM25 + Semantic (Fusion), tanpa konteks BPMN", "0.107", "0.031"],
    ["Hybrid tanpa konteks perubahan", "0.107", "0.050"],
    ["Hybrid (BM25 + Semantic + konteks BPMN)", "0.905", "0.326"],
  ];
  const ablation: [string, string, string, string][] = [
    ["Hybrid (yang dipakai)", "0.326", "0.833", "0.905"],
    ["Tanpa konteks perubahan", "0.050", "0.071", "0.107"],
    ["BM25 tanpa konteks cabang", "0.232", "0.357", "0.571"],
    ["Semantic tanpa konteks proses", "0.217", "0.440", "0.726"],
    ["RRF per artefak, bukan per file", "0.317", "0.726", "0.905"],
  ];
  return (
    <>
      <section>
        <h2>Empat metode retrieval (7 kasus, RRF k = 60)</h2>
        <table className={styles.table}>
          <Head cols={["Metode", "MAP", "MRR", "P@10", "R@5", "R@10"]} />
          <tbody>{methods.map(m => <tr key={m[0]}>{m.map((v, i) => <td key={i}>{i === 0 ? v : <b>{v}</b>}</td>)}</tr>)}</tbody>
        </table>
        <p className={styles.note}>Simple-ERP c934497, 10 teratas, dua kali diulang dengan peringkat yang sama persis. P@10 paling tinggi 0,1 sampai 0,2 karena tiap kasus cuma punya 1 atau 2 file jawaban.</p>
        <Verdict tone="good">Hybrid menemukan 9 dari 10 file jawaban di 10 teratas yang dibaca planner; tiga metode lain cuma sekitar 1 dari 10. MAP dan MRR lebih kecil karena filenya ada di peringkat 2 sampai 5, bukan peringkat 1. Planner tetap membacanya, jadi yang masih bisa diperbaiki tinggal urutan di dalam 10 teratas.</Verdict>
      </section>
      <section>
        <h2>Sensitivitas RRF k (Hybrid, 7 kasus)</h2>
        <table className={styles.table}>
          <Head cols={["k", "MAP", "MRR", "R@5"]} />
          <tbody>{ks.map(k => <tr key={k[0]}>{k.map((v, i) => <td key={i}>{v}</td>)}</tr>)}</tbody>
        </table>
        <p className={styles.note}>BM25 dan Semantic tidak memakai RRF, dan Fusion sama di semua k. Yang bergeser cuma NFC (0,500 ke 0,458) dan pembayaran supplier (0,393 ke 0,417), arahnya berlawanan. Jadi k = 60 dari paper RRF asli tetap dipakai.</p>
        <Verdict tone="good">Hasil hampir tidak bergantung pada k, jadi pilihan k bukan titik lemah.</Verdict>
      </section>
      <section>
        <h2>Kontribusi BM25, Semantic dan konteks BPMN</h2>
        <table className={styles.table}>
          <Head cols={["Konfigurasi", "R@10", "MAP"]} />
          <tbody>{contribution.map(c => <tr key={c[0]}>{c.map((v, i) => <td key={i}>{v}</td>)}</tr>)}</tbody>
        </table>
        <p className={styles.note}>Konteks BPMN (aktivitas sebelum dan sesudah perubahan, kondisi cabang, nama proses) menambah sekitar +0,80 Recall@10. Menggabungkan BM25 dan Semantic tanpa konteks cuma menambah sekitar +0,04. Mana yang lebih berperan setelah konteks ditambahkan (Hybrid hanya BM25 vs hanya Semantic) belum diukur.</p>
        <Verdict tone="good">Konteks BPMN adalah kontribusi utama metode ini dan menyumbang hampir semua kenaikan. Yang belum terjawab: porsi BM25 dibanding Semantic setelah konteks ditambahkan.</Verdict>
      </section>
      <section>
        <h2>Ablasi Hybrid (satu komponen dimatikan bergantian)</h2>
        <table className={styles.table}>
          <Head cols={["Varian", "MAP", "R@5", "R@10"]} />
          <tbody>{ablation.map(a => <tr key={a[0]}>{a.map((v, i) => <td key={i}>{v}</td>)}</tr>)}</tbody>
        </table>
        <Verdict tone="good">Semua komponen berguna: mematikan salah satunya menurunkan Recall@10 atau MAP, dan tanpa konteks perubahan retrieval praktis gagal. RRF per file (yang dipakai) punya Recall@10 sama dengan RRF per artefak, tapi MAP dan R@5 lebih tinggi.</Verdict>
      </section>
    </>
  );
}

export function V7Panel() {
  const rows: [string, string, string, string, string][] = [
    ["Simple-ERP, 6 kasus", "10", "10 / 10", "10 / 10", "10 / 10"],
    ["Simple-Cuti skip", "2", "0 / 0", "0 / 0", "2 / 2"],
    ["Simple-Cuti redo", "3", "2 / 2", "3 / 2", "3 / 1"],
    ["Simple-Cuti switch", "2", "2 / 1", "2 / 1", "2 / 0"],
    ["Simple-Cuti tambah task", "3", "1 / 1", "1 / 1", "2 / 2"],
    ["Total Simple-Cuti", "10", "5 / 4", "6 / 4", "9 / 5"],
  ];
  const planning: [string, string, string, string, string, string][] = [
    ["Skip", "2 / 1", "0", "0.50", "1 benar, 1 terlewat, 1 salah", "3.3"],
    ["Redo", "3 / 2", "0.33", "0.57", "2 benar, 1 terlewat, 2 salah", "5.7"],
    ["Switch", "2 / 0", "0.50", "0", "0 benar, 2 terlewat, 1 salah", "6.4"],
    ["Tambah task", "2 / 2", "0.40", "0.40", "1 benar, 2 terlewat, 1 salah", "2.0"],
    ["Total", "9 / 5", "0.31", "0.37", "4 benar dari 10, 5 salah", "4.4"],
  ];
  return (
    <>
      <section>
        <h2>Kenapa Simple-Cuti nilainya rendah</h2>
        <p>Label BPMN Simple-Cuti full bahasa Indonesia (“Setujui permintaan cuti”), sedangkan kodenya bahasa Inggris (<code>Service.Review</code>, <code>LeaveRequest</code>). BM25 tidak menemukan kata yang sama, dan skor MiniLM di bawah ambang. Di kasus skip Simple-Cuti, tidak satu pun dari 20 hasil teratas punya skor semantik; di skip Simple-ERP, 20 dari 20 punya, karena labelnya memakai kata dari kode (“Submit adjustment”, “DRAFT”).</p>
      </section>
      <section>
        <h2>Encoder: MiniLM vs E5 multibahasa</h2>
        <table className={styles.table}>
          <thead><tr><th></th><th>MiniLM</th><th>E5</th></tr></thead>
          <tbody>
            <tr><td>File jawaban Simple-ERP di 10 teratas (9 kasus)</td><td>19/19</td><td>19/19</td></tr>
            <tr><td>File jawaban Simple-Cuti di 10 teratas (4 kasus)</td><td><b>5/10</b></td><td>4/10</td></tr>
          </tbody>
        </table>
        <p className={styles.note}>Aturan keputusan ditulis sebelum angkanya keluar; MiniLM tetap dipakai. Dengan ambang MiniLM (0,25) semua hasil E5 lolos, jadi E5 belum diuji dengan ambang yang dikalibrasi.</p>
        <Verdict tone="mixed">Ganti encoder tidak menyelesaikan Simple-Cuti. Masalahnya ada di kata-kata query, bukan di model, dan itu yang mendorong v7.</Verdict>
      </section>
      <section>
        <h2>v7: jembatan istilah dan pasangan file</h2>
        <p>Jembatan istilah: model lokal memilihkan, untuk tiap label BPMN, kata-kata dari kosakata kode repo itu sendiri (kata di luar kosakata dibuang). Contoh: “Setujui permintaan cuti” jadi approve, leave, request. Pasangan file: kalau file kode masuk daftar, file test-nya ikut dibawa, dan sebaliknya.</p>
        <table className={styles.table}>
          <thead><tr><th>Kasus</th><th>Jumlah file jawaban</th><th>v6 (laporan / planner)</th><th>v7 pasangan file saja (laporan / planner)</th><th>v7 lengkap (laporan / planner)</th></tr></thead>
          <tbody>{rows.map(r => <tr key={r[0]}>{r.map((v, i) => <td key={i}>{v}</td>)}</tr>)}</tbody>
        </table>
        <p className={styles.note}><b>Laporan</b> = file jawaban di 10 teratas perubahan mana pun (ukuran yang awalnya dipakai). <b>Planner</b> = file jawaban di bundle yang benar-benar diterima planner, dibuat ulang persis seperti server (sama dengan bundle tersimpan di 40 dari 40 sesi). Di mode yang dievaluasi, flow yang digabung ke gateway atau task hanya membawa file yang sudah ada di pemiliknya, dan file pasangan atau pemanggil tidak ikut sama sekali. Aturan v7: Simple-Cuti harus di atas 5/10 file yang diterima planner. Dengan ukuran yang benar hasilnya 5/10, jadi <b>v7 tidak lolos</b> aturannya sendiri.</p>
        <Verdict tone="mixed">Jembatan istilah bekerja di tahap pencarian: file jawaban Simple-Cuti di laporan naik dari 5/10 ke 9/10. Tapi hanya 5/10 yang sampai ke planner karena hilang saat penggabungan. Perbaikan penyerahan ini masuk v8. Kata pilihan Qwen juga bisa berbeda untuk input yang sama, jadi v8 menyimpan jawaban jembatan istilah di cache.</Verdict>
      </section>
      <section>
        <h2>Uji kilat planning v7 (Simple-Cuti, aturan nyala, seed 42)</h2>
        <table className={styles.table}>
          <thead><tr><th>Kasus</th><th>File jawaban di laporan / di planner</th><th title={TIP.F1}>F1 v5</th><th title={TIP.F1}>F1 v7</th><th>Detail v7</th><th>Menit v7</th></tr></thead>
          <tbody>
            {planning.map(r => <tr key={r[0]}>{r.map((v, i) => <td key={i}>{i === 3 ? <b>{v}</b> : v}</td>)}</tr>)}
          </tbody>
        </table>
        <p className={styles.note}>Satu run per kasus, dibandingkan dengan run v5 pada kasus dan seed yang sama. Aturan planning v6 sudah termasuk di v7, jadi selisihnya gabungan perubahan v6 dan v7.</p>
        <Verdict tone="mixed">Dari 9 file jawaban di laporan, hanya 5 yang sampai ke planner, dan 4 di antaranya diedit (v5: 3 dari 10). File salah turun dari 7 ke 5. Switch turun ke 0 karena kedua file jawabannya hanya ada di flow yang digabung, jadi tidak pernah sampai ke planner. Jadi kebocoran terbesar di Simple-Cuti ada di penyerahan file ke planner, bukan di pencarian.</Verdict>
      </section>
    </>
  );
}

export function GlossaryPanel() {
  const terms: [string, string][] = [
    ["Recall@10 (R@10)", "Berapa bagian file jawaban yang masuk 10 teratas. Planner membaca semua 10 teratas, jadi ini angka paling penting di sini."],
    ["MRR", "Seberapa cepat file jawaban pertama muncul: peringkat 1 dapat 1, peringkat 2 dapat 0,5, peringkat 3 dapat 0,33. MRR Hybrid 0,31 berarti file benar pertama rata-rata ada di sekitar peringkat 3."],
    ["MAP", "Rata-rata presisi di posisi semua file jawaban. Kalau MAP kecil tapi R@10 tinggi, artinya filenya ketemu, cuma tidak selalu paling atas."],
    ["P@10", "Berapa bagian dari 10 teratas yang merupakan file jawaban. Dengan 1 atau 2 file jawaban per kasus, maksimalnya 0,1 atau 0,2."],
    ["P / R / F1 file", "Presisi, recall dan F1 file yang diusulkan plan untuk diubah, dibandingkan dengan file jawaban kasus itu."],
    ["Konteks perubahan", "BPMN di sekitar elemen yang berubah: aktivitas tepat sebelum dan sesudahnya, kondisi cabang dan nama proses, yang ditambahkan ke query pencarian."],
    ["Konteks cabang (BM25)", "Label dan kondisi cabang gateway, ditambahkan ke query BM25."],
    ["Konteks proses (Semantic)", "Nama proses, ditambahkan ke query semantik."],
    ["U dan p (Mann-Whitney)", "U membandingkan dua kelompok nilai F1; p adalah peluang selisih sebesar itu muncul kebetulan kalau dua mode sebenarnya sama. Di bawah 0,05 berarti signifikan. Hasil gabungan E3 p = 0,119: arahnya konsisten lebih baik, tapi belum signifikan."],
    ["Seed 42 / 43 / 44", "Seed acak model yang dikunci. Ketiganya dilaporkan untuk melihat sebaran hasil; tidak ada seed yang dipilih sebagai yang terbaik."],
    ["RRF k", "Konstanta penggabungan peringkat; makin besar k, bobot peringkat atas makin rata. k = 20, 60 dan 80 hasilnya hampir sama, jadi dipakai k = 60 yang standar."],
  ];
  return (
    <section>
      <h2>Cara membaca angka</h2>
      <table className={styles.table}>
        <tbody>{terms.map(([t, d]) => <tr key={t}><td><b>{t}</b></td><td>{d}</td></tr>)}</tbody>
      </table>
    </section>
  );
}
