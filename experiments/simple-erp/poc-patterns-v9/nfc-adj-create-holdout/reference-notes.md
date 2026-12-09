# Acuan nfc-adj-create-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v9. Diagram asal: `docs/bpm-haqi/roles/staff/inventory/level-3/role-staff-l3-adj-create.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `e6275983db2f0bff`, after `4320dd9822dd06e5`.

## Perubahan BPMN

Sesudah snapshot saldo (`effect0`), task `LockReviewRoute` menetapkan jalur review dari total selisih absolut counted dan snapshot: STANDARD atau SENIOR, disimpan untuk adjustment yang sama. Lalu `ReturnAdjustmentReceipt` (sendTask), request review berikutnya `RequestAdjustmentReview` di lane peninjau, `LoadReviewRoute`, dan gateway `ReviewRouteDecision` (NFC jalur tersimpan): STANDARD boleh Supervisor atau Super Admin, SENIOR hanya Super Admin; selain itu `RejectReviewRequest` tanpa mutasi.

## Acuan berkas

| Elemen | Berkas | Aksi | Alasan |
|---|---|---|---|
| `LockReviewRoute` | `backend/internal/inventory/adapter/postgres/store.go` (`Store.CreateAdjustment`) | MODIFY | `CreateAdjustment` (baris 76) menyimpan snapshot per baris (baris 107); jalur dihitung dari snapshot dan counted lalu disimpan dalam transaksi yang sama. |
| `LockReviewRoute` | `backend/test/integration/operations_test.go` | MODIFY | `TestInventoryApprovalRejectsChangedSnapshot` (baris 253) dan `TestApprovedInventoryAdjustmentCanRecoverFromStaleSnapshot` (baris 274) membuat, submit, dan approve adjustment. |
| `ReviewRouteDecision` | `backend/internal/inventory/adapter/postgres/store.go` (`Store.TransitionAdjustment`) | MODIFY | Cabang `approve` (baris 139) dan `reject` (baris 160) membaca jalur tersimpan dan role aktor dari tabel `users`, cara yang sama dengan `authorization.CanSelfReview`. |
| `ReviewRouteDecision` | `backend/test/integration/operations_test.go` | MODIFY | Tes yang sama. |

Kolom jalur baru memerlukan migrasi baru (berkas baru, tidak dihitung sebagai edit berkas yang ada). Letak nilai ambang dinilai lewat rubrik.

## Bukan acuan

- `backend/internal/inventory/adapter/http/handler.go`: approve dan reject sudah dibatasi `CanApprove` (baris 83), yang sama dengan jalur STANDARD; pembatasan SENIOR ada di store.
- `backend/internal/inventory/application/service.go`: hanya meneruskan ke store.
- `frontend/features/inventory/inventory-adjustment-panel.tsx`: tidak ada input baru; penolakan tampil sebagai pesan konflik.
