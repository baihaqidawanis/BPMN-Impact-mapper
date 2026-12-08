# Uji tertahan v6 — Redo issue Purchase Order

Before adalah salinan byte BPMN Supervisor P2P Level 3 `role-supervisor-l3-po-issue.bpmn` dari Simple-ERP. After menambah sequence flow `RetryStalePO` dari gateway `Syarat terpenuhi?` kembali ke task `Review dan issue PO draft`. Flow ini aktif ketika issue gagal karena versi usang dan PO masih DRAFT. Tidak ada task bernama pada jalur itu, jadi reduksi graf aktivitas menyisipkan task tak terlihat redo (aturan R2). Flow `Ya` dan `Tidak` diberi kondisi yang membedakan versi usang dari konflik lain.

Kasus ini dibuat pada 2026-12-08 sebelum kode v6 diubah. Proses PO issue tidak pernah dipakai sebagai kasus pengembangan atau uji.

## File wajib

| File | Bukti baseline |
| --- | --- |
| `frontend/features/purchasing/purchase-order-panel.tsx` | Form Review Purchase Order mengirim `POST /purchase-orders/{id}/issue` dengan ID dan versi dari input melalui `run`. Saat gagal, `run` hanya menampilkan pesan. Panel sudah memuat daftar PO yang berisi ID, status, creator, dan versi. Panel ini perlu memuat ulang PO yang sama setelah konflik issue dan menawarkan Issue dengan versi terbaru hanya jika PO masih DRAFT dengan versi yang berubah. |

Bukti API yang dipakai ulang: `frontend/lib/api.ts:1–2` menyediakan `APIError.status`. Handler `issue` mengembalikan HTTP 409 untuk semua kegagalan service (`backend/internal/purchasing/adapter/http/handler.go:174–190`). `GET /purchase-orders/{id}` tersedia (`handler.go:25`) dan `Store.GetOrder` mengembalikan status, creator, dan versi (`backend/internal/purchasing/adapter/postgres/store.go:89–92`). `Store.IssueOrder` memeriksa DRAFT, versi, dan maker-checker dalam satu UPDATE (`store.go:242–258`).

Satu UPDATE itu tidak membedakan penyebab konflik, tetapi pembedaan tidak perlu dipindah ke backend. Setelah memuat ulang, versi yang berubah pada PO yang masih DRAFT menandakan versi usang. Versi yang sama berarti konflik datang dari syarat lain, misalnya Supervisor adalah creator. Perubahan backend, skema, dan kontrak API tidak diperlukan. Tes frontend baru dinilai pada rubrik plan, bukan pada skor file.

## Kriteria penerimaan

- Issue normal tetap mengubah PO DRAFT menjadi ISSUED dengan audit PUR-PO-002 dan memakai respons sukses yang ada.
- Setelah HTTP 409 dari aksi issue, muat ulang PO yang sama. Jika PO masih DRAFT dan versinya lebih baru daripada versi yang dikirim, tampilkan data terbaru dan versi baru. Supervisor menekan Issue lagi secara manual. Satu konflik tidak memicu POST kedua secara otomatis.
- Jika PO sudah bukan DRAFT, versinya tidak berubah, PO tidak ditemukan, atau pembacaan ulang gagal, hentikan pemulihan dan laporkan konflik. Respons 403 dan kegagalan jaringan tidak menawarkan retry. Hasil baca untuk PO lain tidak diterapkan jika Supervisor sudah berganti pilihan saat permintaan berjalan.
- Issue kedua kembali melewati semua pemeriksaan backend. Aksi Cancel PO dan konversi PR menjadi PO mempertahankan perilakunya.

## Ikatan acuan

- Before SHA-256 `cf03b60f23fc5be109109befcfd0675768b8cfe6d88c6799b04cba5143749046`, identik dengan file Simple-ERP.
- After SHA-256 `03649b100484346417c7f885593235b374e27feafb77ac1ef84778eb1e8df5eb`.
- Simple-ERP `c9344971a573d5c44d9d4e58f23657eda4d18a86`. SHA-256 panel `c34482b062d81ff06690183b42f54c29bacfe29991f40a1b56fa241cfd8c97dc`.
- Acuan ditulis oleh satu penilai dari audit source. Simpan di luar input mapper dan agent.
