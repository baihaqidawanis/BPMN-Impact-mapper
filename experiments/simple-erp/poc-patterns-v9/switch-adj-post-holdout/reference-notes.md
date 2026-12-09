# Acuan switch-adj-post-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v9. Diagram asal: `docs/bpm-haqi/roles/staff/inventory/level-3/role-staff-l3-adj-post.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `c56c780a22348f8a`, after `66b749b3802c5e12`.

## Perubahan BPMN

Task `CheckWarehouseAtPost` dan gateway `PostWarehouseDecision` sesudah `valid`; cabang "gudang nonaktif" (`SwitchToFailedPost`) pindah ke jalur gagal yang sudah ada `Flow_7_prepare_result` (switch τ, aturan R3). Posting ditolak tanpa perubahan saldo, movement, status, versi, atau audit; adjustment tetap APPROVED.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/inventory/adapter/postgres/store.go` (`Store.PostAdjustment`) | MODIFY | `PostAdjustment` (baris 196) mengunci adjustment dan saldo tetapi tidak membaca status gudang; pemeriksaan aktif gudang hanya ada saat pembuatan (`CreateAdjustment`, baris 86). Pembacaan gudang ditambahkan dalam transaksi posting sebelum saldo berubah. |
| `backend/test/integration/operations_test.go` | MODIFY | `TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot` (baris 274) sudah memosting adjustment lewat `Service.Post` (baris 294 dan 317); kasus gudang nonaktif ditambahkan di sini. |

## Bukan acuan

- `backend/internal/inventory/application/service.go`: `Service.Post` hanya meneruskan ke store.
- `backend/internal/inventory/adapter/http/handler.go`: konflik sudah dipetakan seperti penolakan posting lain.
- `frontend/features/inventory/inventory-adjustment-panel.tsx`: pesan konflik sudah ditampilkan; tombol cancel untuk APPROVED sudah ada.
