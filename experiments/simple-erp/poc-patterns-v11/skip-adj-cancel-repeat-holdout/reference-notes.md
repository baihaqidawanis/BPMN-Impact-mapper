# Acuan skip-adj-cancel-repeat-holdout

Ditulis 10 Desember 2026, sebelum ada perubahan kode v11. Diagram asal: `docs/bpm-haqi/roles/staff/inventory/level-3/role-staff-l3-adj-cancel.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `d195bdf251f2b058`, after `92d95510700382c1`.

## Perubahan BPMN

Flow baru `SkipCancelledAdjustment` dari gateway `valid` langsung ke `result_merge` (skip τ, aturan R1). Cancel untuk adjustment yang sudah CANCELLED selesai sebagai sukses dengan data saat ini, tanpa perubahan status, versi, alasan, atau audit.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/inventory/adapter/postgres/store.go` (`Store.TransitionAdjustment`) | MODIFY | `TransitionAdjustment` (baris 120) membandingkan versi lebih dulu (baris 128), dan cabang `cancel` (baris 172) hanya menerima DRAFT atau APPROVED (baris 176). Pemeriksaan status CANCELLED ditaruh sebelum perbandingan versi, lalu data saat ini dikembalikan tanpa UPDATE (baris 183) dan tanpa audit (baris 187). |
| `backend/test/integration/operations_test.go` | MODIFY | `TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot` (baris 274) membatalkan adjustment APPROVED (baris 300); cancel ulang dengan versi lama dan pemeriksaan versi serta audit yang tidak berubah ditambahkan di sini. |

## Bukan acuan

- `backend/internal/inventory/adapter/http/handler.go`: aksi `cancel` sudah diteruskan ke `Transition` (baris 104) dengan guard `CanCreate` (baris 83).
- `backend/internal/inventory/application/service.go`: `Transition` hanya meneruskan ke store (baris 50).
- `backend/internal/inventory/domain/adjustment.go`: tidak dipanggil store maupun handler.
- `frontend/features/inventory/inventory-adjustment-panel.tsx`: request ulang datang setelah respons pertama hilang, bukan dari tombol baru; panel tidak berubah.
