# Ground truth sementara untuk Switch saat review PR

Acuan ini mengukur `ADD_GATEWAY / ApprovalProductDecision`. Gateway, pemeriksaan produk, dan pengalihan ke penolakan bersama merupakan satu perubahan perilaku. Label file ditempatkan pada gateway agar perubahan BPMN pendukung tidak menghitung dampak yang sama berulang kali. Perubahan BPMN lain tidak mendapat label negatif.

| Target wajib dalam evaluasi ini | Bukti dan alasan |
|---|---|
| `backend/internal/purchasing/adapter/postgres/store.go` · `Store.TransitionRequest` | Fungsi ini mengunci PR, memeriksa versi, status `SUBMITTED`, dan maker-checker, lalu langsung menetapkan `APPROVED` pada aksi approve (`store.go:130–164`). Tambahkan keputusan berdasarkan status produk dari seluruh baris PR dalam transaksi yang sama, sebelum update. Gunakan status, alasan, dan aksi audit yang sesuai dengan hasil akhir (`store.go:187–199`). `Store.CopyRequest` menunjukkan bahwa relasi `purchase_request_lines.product_id` ke `products.active` sudah tersedia (`store.go:477–490`). |
| `backend/test/integration/operations_test.go` · tingkat file | Gunakan fixture `operationsPool` dan pola tes review PR yang sudah memanggil store PostgreSQL melalui service, termasuk guard maker-checker (`operations_test.go:84–106`) dan pengecualian Super Admin (`operations_test.go:195–216`). Tambahkan regresi di file ini. Nama fungsi tes baru bebas, sehingga label tidak mengunci kandidat pada fungsi tes yang belum ada di snapshot. |

`Handler.prAction` meneruskan aksi, alasan, dan versi ke service, lalu mengembalikan dokumen hasil atau `409` saat transaksi gagal (`handler.go:103–140`). `Service.TransitionRequest` meneruskan ke port penyimpanan (`service.go:67`). Gunakan keduanya sebagai bukti kontrak. `REJECTED` dan kolom alasan sudah tersedia dalam skema PR (`000005_operations.up.sql:1–12`). Tidak diperlukan endpoint, migrasi, atau perubahan signature. Panel PR sudah memuat ulang daftar dan menampilkan status dokumen (`purchase-request-panel.tsx:36–58`). Perbaikan toast agar menyebut hasil aktual merupakan penyempurnaan UI di luar cakupan perubahan bisnis yang diukur.

## Acceptance checks

- Buat dan submit PR dengan dua produk aktif. Approve oleh reviewer yang berwenang menghasilkan `APPROVED`, menyimpan reviewer, menaikkan versi sekali, dan mencatat satu audit `PUR-PR-003` untuk hasil approve.
- Setelah PR dibuat atau disubmit, nonaktifkan satu produk dan biarkan produk lain aktif. Approve menghasilkan `REJECTED` dengan alasan otomatis, menyimpan reviewer, menaikkan versi sekali, serta mencatat satu audit penolakan dengan hasil dan alasan yang sama. PR tidak sempat menjadi `APPROVED`.
- Reject manual mempertahankan alasan reviewer, termasuk jika ada produk yang nonaktif. Cabang ini tetap memakai aturan reject yang sudah ada.
- Versi usang, status selain `SUBMITTED`, atau self-review tanpa pengecualian yang sah gagal tanpa update atau audit keputusan. Kegagalan membaca produk juga gagal tanpa commit dan memakai kontrak error yang ada. Self-review Super Admin yang sah tetap berlaku.

## Snapshot dan batas evaluasi

- Referensi cabang `main` Simple-ERP saat audit `c9344971a573d5c44d9d4e58f23657eda4d18a86`. Bukti diambil dari working tree lokal.
- Before SHA-256 `71b08bef11d424f5a78204111035d1054343899de6aa7ec09606d64764984a22` dan After SHA-256 `5d08aabc3b11b79c3c76577d67499c954ac4cd5f90e7f40c5fbe9741fa8549a2`.
- SHA-256 `store.go` `bc806637c6b847d3aabcf1c80c6d2352c89545ebf2f6b27e33f4bb9331b47688` dan `operations_test.go` `7df3d774cfaab238a369a332245d60dfcbbbb8f1ae12a4b26708575cfe825101`.
- Acuan hasil audit source oleh satu penilai. Bekukan revisi dan minta penilaian independen sebelum memakai hasilnya sebagai benchmark final TA. Simpan referensi di luar input mapping dan agent. Status invisible dari perpindahan cabang perlu dinilai terpisah melalui proyeksi event log.
