# Acuan redo-gr-cancel-reason-length-holdout

Ditulis 10 Desember 2026, sebelum ada perubahan kode v11. Diagram asal: `docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-gr-cancel.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `abfa8f2ac6df2eb4`, after `fa434760de3bb1e5`.

## Perubahan BPMN

Flow baru `RetryShortCancelReason` dari gateway `valid` kembali ke task `input` (redo τ, aturan R2). Bila alasan terisi tetapi kurang dari 10 karakter setelah spasi di awal dan akhir dibuang, validasi ditolak tanpa mengubah GR atau audit. Staff lalu memperjelas alasan dan mengirim cancel lagi.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/purchasing/adapter/postgres/store.go` (`Store.CancelReceipt`) | MODIFY | `CancelReceipt` (baris 545) hanya menolak alasan kosong (baris 546), lalu mengubah GR DRAFT menjadi CANCELLED (baris 555) dan menulis audit CANCEL_GR (baris 559). Panjang alasan setelah spasi dibuang diperiksa di sini sebelum transaksi. |
| `backend/test/integration/operations_test.go` | MODIFY | Belum ada tes yang memanggil `CancelReceipt`. Tes GR ada di berkas ini, misalnya `TestP2PPartialReceiptPostsImmutableSourceLinkedLedger` membuat GR DRAFT (baris 121). Kasus alasan pendek yang ditolak dan alasan cukup yang diterima ditambahkan di sini. |

## Bukan acuan

- `backend/internal/purchasing/adapter/http/handler.go`: `cancelReceipt` meneruskan alasan apa adanya (baris 158) dan error store menjadi 409 dengan pesannya (baris 169).
- `backend/internal/purchasing/application/service.go`: `CancelReceipt` hanya meneruskan ke store (baris 91).
- `Store.ReverseReceipt` di berkas yang sama: reversal GR tidak berubah.
- `frontend/features/purchasing/goods-receipt-panel.tsx`: input alasan dipakai bersama untuk reverse dan cancel (baris 21). Bila request gagal, alasan tetap di input dan pesan ditampilkan, jadi loop sudah didukung UI.
