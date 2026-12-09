# Acuan skip-po-cancel-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v9. Diagram asal: `docs/bpm-haqi/roles/supervisor/p2p/level-3/role-supervisor-l3-po-cancel.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `188ed5d968af4179`, after `382f649736397c2d`.

## Perubahan BPMN

Flow baru `SkipCancelledPO` dari gateway `valid` langsung ke join `result_merge` (skip τ, aturan R1): PO yang sudah CANCELLED selesai sebagai sukses dengan data PO saat ini tanpa perubahan status, alasan, versi, pembukaan ulang PR, atau audit. Flow `Flow_3` diberi nama "Ya, PO masih aktif".

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/purchasing/adapter/postgres/store.go` (`Store.CancelOrder`) | MODIFY | `CancelOrder` (baris 512) menolak setiap status selain DRAFT/ISSUED dengan `ErrConflict` (baris 525), lalu mengubah status, membuka ulang PR, dan menulis dua audit (baris 528 sampai 541). Cabang CANCELLED harus membaca PO dan mengembalikannya sebelum update. |
| `backend/test/integration/operations_test.go` | MODIFY | `TestPostingDraftReceiptCannotReviveCancelledOrder` (baris 367) sudah memanggil `CancelOrder` (baris 398); kasus "cancel ulang PO yang sudah CANCELLED" ditambahkan di sini. |

## Bukan acuan

- `backend/internal/purchasing/application/service.go`: `Service.CancelOrder` hanya meneruskan ke store.
- `backend/internal/purchasing/adapter/http/handler.go`: kode respons sukses tidak berubah.
- `frontend/features/purchasing/purchase-order-panel.tsx`: tombol Cancel hanya tampil untuk DRAFT/ISSUED, jadi panel tidak mengirim cancel ulang; skip melayani request ulang di API.
