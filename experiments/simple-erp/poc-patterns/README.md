# Skenario Skip, Redo, Switch dan Non-Free Choice pada Simple-ERP

Setiap folder berisi salinan BPMN Level 3 dari Simple-ERP sebagai `before.bpmn` dan rancangan perilaku yang diusulkan sebagai `after.bpmn`. Repository untuk mapping adalah `C:\Simple-ERP`. Uji satu pasangan per analisis dengan **Hybrid**, **Top 10**, dan konfigurasi model yang sama. Untuk putaran awal di Planning, pilih **All changes** dan **Ultra Light** agar rangkaian lintas aksi ikut direview. Setelah perubahan diagram atau instruksi agent, jalankan mapping baru dan mulai sesi review baru.

Before Redo, Switch, dan NFC memakai BPMN kanonis Simple-ERP terbaru. Ketiga After memakai kembali XOR join dan jalur gagal dari baseline sebelum mengirim respons akhir. Diagram After menampilkan keputusan bisnis utama. Detail penolakan teknis dan batas transaksi tetap tertulis di dokumentasi aktivitas.

## Skip

[Before](skip/before.bpmn) · [After](skip/after.bpmn)

[Ground truth keputusan Skip](skip/reference.json) · [Bukti source dan kriteria penerimaan](skip/reference-notes.md)

Before adalah salinan evaluasi baseline Adjustment Submit dengan XOR join dan jalur konflik HTTP 409. Before dan After memakai deskripsi aturan bisnis tanpa path source atau nama fungsi ERP. Pakai kedua file di folder Skip untuk analisis baru. Perubahan Skip hanya masuk setelah validasi sukses.

Setelah validasi DRAFT dan versi, `CheckZeroDelta` memeriksa selisih setiap baris. Jika seluruh baris nol, `CloseWithoutAdjustment` menyimpan `NO_ADJUSTMENT`, versi baru, dan audit dalam transaksi submit sebelum respons sukses. Jalur ini melewati antrean approval. Posting ledger tetap aksi terpisah. Satu baris nonnol, termasuk pasangan selisih berlawanan, masuk `SUBMITTED`. Versi usang gagal tanpa mutasi. Plan perlu menjelaskan migrasi maju yang mengizinkan status baru.

## Redo

[Before](redo/before.bpmn) · [After](redo/after.bpmn)

Reviewer yang berwenang dapat memilih **Request revision** dengan catatan. Sistem menyimpan `REVISION_REQUIRED`, catatan, audit, dan versi baru sebelum menunggu Staff. Pada request berikutnya, pembuat memperbaiki serta mengirim ulang PR ber-ID sama ke `SUBMITTED`. Panah `BackToReview` kembali ke antrean review. Reject tetap terminal. Uji penolakan permintaan revisi tanpa catatan, pengiriman ulang oleh selain pembuat, dan versi usang. Operasi yang gagal tidak mengubah status atau versi.

## Redo saat submit adjustment

[Before kanonis](redo-adjustment-submit/before.bpmn) · [After](redo-adjustment-submit/after.bpmn)

[Acuan file sementara](redo-adjustment-submit/reference.json) · [Bukti source dan kriteria penerimaan](redo-adjustment-submit/reference-notes.md)

Varian ringkas ini memakai baseline Staff Inventory L3 Adjustment Submit. Jika versi usang dan adjustment masih `DRAFT`, Staff menerima konflik, memuat draft terbaru, dan memilih kirim ulang pada request terpisah. Kirim ulang masuk lagi ke pemeriksaan status dan versi. Konflik lain mengakhiri percobaan. Submit yang valid tetap menyimpan `SUBMITTED` dan audit. Varian ini memodelkan pengulangan submit setelah konflik.

## Redo saat submit Purchase Request

[Before kanonis](redo-pr-submit/before.bpmn) · [After](redo-pr-submit/after.bpmn)

[Acuan file sementara](redo-pr-submit/reference.json) · [Bukti source dan kriteria penerimaan](redo-pr-submit/reference-notes.md)

Varian Purchasing memakai baseline Staff P2P L3 Purchase Request Submit. Jika versi usang dan PR masih `DRAFT`, Staff memuat PR terbaru dan mengirim ulang secara manual. Request baru melewati pemeriksaan status dan versi lagi. Submit berhasil masuk `SUBMITTED`; konflik lain mengakhiri percobaan.

## Switch

[Before](switch/before.bpmn) · [After](switch/after.bpmn) · [Ground truth sementara](switch/reference.json) · [Bukti dan acceptance checks](switch/reference-notes.md)

Pada approve yang lolos validasi review, backend membaca status tiap produk sebelum menulis hasil. Jika ada produk nonaktif, sistem menyiapkan alasan otomatis. Pada reject manual, sistem mengambil alasan dari permintaan reviewer. Kedua jalur bertemu di XOR join sebelum task `Set PR REJECTED dan simpan alasan`. Audit mencerminkan hasil penolakan ketika cabang beralih. Uji approve biasa, approve yang dialihkan, reject manual, dan validasi atau pembacaan produk yang gagal tanpa commit.

## XOR–AND–Stack (fixture historis)

[Before](xor-and-stack/before.bpmn) · [After](xor-and-stack/after.bpmn)

Saat Supervisor menyetujui PR, XOR memilih jalur standar atau bernilai tinggi. Jalur tinggi membuka dua pemeriksaan independen, `CheckBudget` dan `CheckDocuments`. AND join menunggu keduanya. Jika keduanya lolos, sistem menyimpan persetujuan tingkat pertama dan membuka antrean Super Admin. PR baru menjadi `APPROVED` setelah persetujuan kedua. Jika pemeriksaan gagal, PR tetap di statusnya. Transaksi dan lock review pertama berakhir sebelum menunggu keputusan berikutnya. Uji jalur standar, kedua jenis kegagalan pemeriksaan, dan penolakan pada tahap kedua. Cek transisi purchasing, penyimpanan tahap approval, UI masing-masing peran, dan tes integrasi.

## Non-Free Choice

| Level | Pasangan BPMN | Cakupan |
|---|---|---|
| 2 | [Before](non-free-choice-l2/before.bpmn) · [After](non-free-choice-l2/after.bpmn) · [Ground truth](non-free-choice-l2/reference.json) | Alur PR kanonis dari buat sampai review. After menjelaskan penyimpanan jalur di tahap Submit dan pemakaiannya di tahap Review. |
| 3 | [Before](non-free-choice/before.bpmn) · [After](non-free-choice/after.bpmn) · [Ground truth](non-free-choice/reference.json) | Baseline submit kanonis. After memperlihatkan detail penyimpanan jalur, batas kedua request, pemeriksaan hak review, dan hasil review. |

Analisis setiap level dengan satu pasangan Before/After. Untuk Level 2, keputusan yang perlu dipetakan tertulis pada tahap Submit dan Review di diagram induk. Analyzer membaca aktivitas pemanggilan di diagram ini dan tidak memuat otomatis BPMN Level 3 yang dirujuk.

`LockApprovalRoute` menetapkan `STANDARD` untuk total PR di bawah ambang konfigurasi dan `ESCALATED` mulai dari nilai ambang itu. Simpan rute bersama status `SUBMITTED` untuk PR yang sama. Pada request approve atau reject berikutnya, `LoadLockedApprovalRoute` membaca rute itu dan mengecek kewenangan sebelum mutasi. Gateway **Review diizinkan?** mengizinkan Supervisor untuk STANDARD dan Super Admin untuk ESCALATED. Jalur tidak diizinkan mengembalikan penolakan tanpa mutasi. Status, versi, dan maker-checker tetap diperiksa. Uji total tepat pada ambang, perubahan ambang setelah submit, role yang keliru, dan PR lama tanpa rute valid. Before mencakup submit. After juga memperlihatkan titik penerapan aturan baru pada command review yang sudah ada.

## Representasi invisible task

After memakai nama dan tipe `serviceTask` agar perubahan langkah otomatis bisa ditelusuri. Dalam proyeksi event yang mencatat hasil bisnis, Skip melewati antrean approval, Redo kembali ke review setelah resubmit, dan Switch mengalihkan keputusan awal ke penolakan. NFC menguji ketergantungan pada rute yang sebelumnya disimpan. Sifat invisible pada ketiga pola prime bergantung pada event yang dipilih dalam proyeksi penelitian. Proyeksi belum diverifikasi terhadap event log aktual Simple-ERP.

Acuan file Skip dan Switch masing-masing mencakup satu gateway. Dua varian Redo Submit punya acuan sementara untuk task pemulihan konflik. Kedua varian NFC punya acuan sementara untuk keputusan saat Submit dan Review. Untuk Redo Review PR, kriteria di atas dipakai menilai isi plan. Bekukan acuan file dan fungsi secara independen sebelum melaporkan precision dan recall sebagai hasil final. Untuk alur lintas aksi, satu diagram mencakup beberapa request aplikasi.

Generator dapat dijalankan kembali dari root repository.

```powershell
python -B experiments/tools/build_poc_pattern_cases.py --repo C:/Simple-ERP --output experiments/simple-erp/poc-patterns
go run ./cmd/bpmn-check --path experiments/simple-erp/poc-patterns --research-convention
```
