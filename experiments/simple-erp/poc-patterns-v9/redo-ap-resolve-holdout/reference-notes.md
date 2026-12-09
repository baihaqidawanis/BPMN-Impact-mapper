# Acuan redo-ap-resolve-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v9. Diagram asal: `docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-ap-resolve.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `153198fa5d279641`, after `6a8154f8d98c0708`.

## Perubahan BPMN

Flow baru `RetryResolveLines` dari gateway `valid` kembali ke task `input` (redo τ, aturan R2): baris revisi yang valid tetapi belum sama persis dengan baris PO ditolak sebagai konflik tanpa perubahan apa pun, invoice tetap MATCH_EXCEPTION, dan Staff memperbaiki lalu mengirim lagi.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/finance/adapter/postgres/store.go` (`Store.ResolveSupplierInvoice`) | MODIFY | `ResolveSupplierInvoice` (baris 213) saat ini langsung menghapus dan mengganti baris (baris 227) tanpa membandingkan dengan PO. Pembandingan memakai baris PO (seperti query di `MatchSupplierInvoice`, baris 156) dan `domain.ExactMatch` (dipakai di baris 194) sebelum penghapusan. |
| `backend/test/integration/finance_test.go` | MODIFY | `TestP2PConsolidatedInvoiceExactMatchPartialPaymentCloseAndVoid` memanggil `ResolveSupplierInvoice` (baris 77); kasus baris yang masih beda ditambahkan di sini. |

## Bukan acuan

- `backend/internal/finance/domain/finance.go`: `ExactMatch` (baris 52) dipakai ulang tanpa perubahan.
- `backend/internal/finance/application/service.go`: hanya meneruskan ke store.
- `frontend/features/finance/finance-workspace.tsx`: bila resolve gagal, form tetap terbuka dengan baris yang sama (`resolvingInvoice` hanya dikosongkan saat sukses, baris 141 sampai 146), jadi loop sudah didukung UI.
