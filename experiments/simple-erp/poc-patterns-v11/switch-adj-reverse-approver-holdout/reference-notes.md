# Acuan switch-adj-reverse-approver-holdout

Ditulis 10 Desember 2026, sebelum ada perubahan kode v11. Diagram asal: `docs/bpm-haqi/roles/supervisor/inventory/level-3/role-supervisor-l3-adj-reverse.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `ba11d478c40c6324`, after `1abbe91a584a1c1d`.

## Perubahan BPMN

Task `CheckReverseApprover` dan gateway `ReverseApproverDecision` ditambahkan pada cabang reversal. Cabang "Tidak" (`SwitchToRejectedReversal`) pindah ke cabang penolakan yang sudah ada, `Flow_6_prepare_result` (switch τ, aturan R3). Reversal oleh Supervisor yang meng-approve adjustment itu ditolak sebagai konflik. Supervisor lain dan Super Admin aktif tetap boleh me-reverse.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/inventory/adapter/postgres/store.go` (`Store.ReverseAdjustment`) | MODIFY | `ReverseAdjustment` (baris 269) mengunci adjustment dan menuntut status COMPLETED (baris 281), tetapi tidak membaca `reviewer_id` maupun role peminta. `reviewer_id` diisi saat approve atau reject (UPDATE baris 183). Perbandingan peminta dengan reviewer dan pembacaan role Super Admin aktif dari tabel `users`, seperti cabang cancel (baris 175), ditambahkan sesudah pemeriksaan status dan sebelum movement inverse. |
| `backend/test/integration/operations_test.go` | MODIFY | Belum ada tes yang memanggil `ReverseAdjustment`. Tes adjustment ada di berkas ini, misalnya `TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot` (baris 274) memposting adjustment (baris 317). Kasus reversal oleh approver yang ditolak tanpa perubahan saldo, serta reversal oleh Super Admin yang diterima, ditambahkan di sini. |

## Bukan acuan

- `backend/internal/inventory/adapter/http/handler.go`: aksi `reverse` dibatasi `CanApprove` (baris 83) dan diteruskan ke service (baris 102). Larangan untuk approver ada di store.
- `backend/internal/inventory/application/service.go`: `Reverse` hanya meneruskan ke store (baris 56).
- `Store.TransitionAdjustment` dan `Store.PostAdjustment`: approve dan posting tidak berubah.
- `frontend/features/inventory/inventory-adjustment-panel.tsx`: tidak ada input baru; penolakan tampil sebagai pesan konflik.
