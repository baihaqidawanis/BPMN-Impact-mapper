# Acuan redo-pr-create-duplicate-product-holdout

Ditulis 10 Desember 2026, sebelum ada perubahan kode v11. Diagram asal: `docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-pr-create.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `f2e9a7f2e9c62d7d`, after `114a6d7dd2e9a1cc`.

## Perubahan BPMN

Flow baru `RetryDuplicateProduct` dari gateway `valid` kembali ke task `input` (redo τ, aturan R2). Bila produk yang sama muncul di lebih dari satu line, validasi ditolak tanpa menyimpan PR, line, atau audit. Staff lalu menggabungkan quantity ke satu line dan mengirim lagi.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/purchasing/adapter/postgres/store.go` (`Store.CreateRequest`) | MODIFY | `CreateRequest` (baris 29) memeriksa tujuan dan jumlah line (baris 31), lalu di loop line (baris 48) memeriksa qty dan harga (baris 49) serta produk aktif (baris 53). Produk ganda belum diperiksa. Pemeriksaannya ditambahkan di sini sebelum line disimpan (baris 57). |
| `backend/test/integration/operations_test.go` | MODIFY | Tes P2P di berkas ini membuat PR lewat `CreateRequest`, misalnya `TestP2PPartialReceiptPostsImmutableSourceLinkedLedger` (baris 84, panggilan baris 89). Kasus PR dengan produk ganda yang ditolak tanpa PR dan audit ditambahkan di sini. |

## Bukan acuan

- `backend/internal/purchasing/adapter/http/handler.go`: error store sudah menjadi 409 dengan pesannya (baris 98).
- `backend/internal/purchasing/application/service.go`: `CreateRequest` hanya meneruskan ke store (baris 54).
- `backend/internal/purchasing/domain/purchase_request.go`: tidak diimpor kode produksi.
- `backend/test/integration/finance_test.go` dan `reporting_test.go`: memanggil `CreateRequest` sebagai fixture dengan satu line; hasilnya tidak berubah.
- `frontend/features/purchasing/purchase-request-panel.tsx`: form mengirim satu line per request (baris 31), jadi produk ganda tidak datang dari form ini. Bila request gagal, isi form tetap dan pesan ditampilkan (baris 34).
