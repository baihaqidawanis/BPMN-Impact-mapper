# Acuan add-task-adj-review-note-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v10. Diagram asal: `docs/bpm-haqi/roles/supervisor/inventory/level-3/role-supervisor-l3-adj-review.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `69b774a937dc55a1`, after `af0d14eb37f354a5`.

## Perubahan BPMN

User task baru `WriteReviewNote` "Tulis catatan review adjustment" di lane Supervisor sebelum `input`. Approve kini wajib membawa catatan yang tidak kosong setelah trim; tanpa catatan tombol Approve tidak aktif dan request approve ditolak tanpa mutasi. Catatan disimpan sebagai alasan review dan masuk audit INV-ADJ-003.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `frontend/features/inventory/inventory-adjustment-panel.tsx` | MODIFY | `action()` (baris 16) hanya mengirim `reason` untuk reject, cancel, dan reverse; approve dikirim dengan alasan kosong. Tombol Approve (baris 19) belum memeriksa catatan. |
| `backend/internal/inventory/adapter/postgres/store.go` (`Store.TransitionAdjustment`) | MODIFY | Cabang `approve` (baris 139) tidak memeriksa alasan; `reason` sudah disimpan (`NULLIF`, baris 183) dan diaudit (baris 187), jadi cukup menolak approve tanpa catatan. |
| `backend/test/integration/operations_test.go` | MODIFY | Approve lewat `Service.Transition` dengan alasan kosong di baris 268, 287, dan 313; panggilan itu harus membawa catatan, dan kasus approve tanpa catatan ditambahkan di sini. |

## Bukan acuan

- `backend/internal/inventory/adapter/http/handler.go`: `Reason` sudah dibaca dan diteruskan untuk semua aksi (baris 87 sampai 104).
- `backend/internal/inventory/application/service.go`: hanya meneruskan ke store.
- `frontend/tests/operations-workspaces.test.tsx`: hanya merender bagian stock balances, bukan panel adjustment.

Bentuk kasus ini sama dengan add-task E3 (panel, store, dan tes integrasi inventory), pada proses dan role lain.
