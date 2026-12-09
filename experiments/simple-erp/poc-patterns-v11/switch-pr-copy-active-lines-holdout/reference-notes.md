# Acuan switch-pr-copy-active-lines-holdout

Ditulis 10 Desember 2026, sebelum ada perubahan kode v11. Diagram asal: `docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-pr-copy.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `c5208f79726e90a8`, after `e031b061c5a69660`.

## Perubahan BPMN

Task `CheckActiveCopyLines` dan gateway `ActiveLinesDecision` ditambahkan pada cabang penolakan. Cabang "Ya" (`SwitchToPartialCopy`) pindah ke cabang salin yang sudah ada, `effect0` (switch τ, aturan R3). PR sumber REJECTED yang masih punya sedikitnya satu line dengan produk aktif disalin menjadi PR DRAFT dengan line aktif saja. Bila semua line memakai produk nonaktif, atau PR sumber bukan REJECTED, salinan tetap ditolak.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/purchasing/adapter/postgres/store.go` (`Store.CopyRequest`) | MODIFY | Query `CopyRequest` (baris 484) membaca status PR sumber dan apakah ada line dengan produk nonaktif. Penyalinan ditolak bila PR bukan REJECTED atau ada satu saja produk nonaktif (baris 488). Sesudah itu semua line disalin (baris 500). Syarat diubah menjadi sedikitnya satu line aktif, dan salinan line dibatasi pada produk aktif. Insert `copied_from_id` (baris 496) dan audit COPY_REJECTED_PR (baris 504) tetap. |
| `backend/test/integration/operations_test.go` | MODIFY | `TestCopyRejectedDocumentsRequiresActiveMasters` (baris 326) menyalin PR yang satu-satunya line-nya memakai produk nonaktif dan menuntut penolakan (baris 359). Pernyataan itu tetap berlaku; kasus PR dengan line aktif dan nonaktif, yang tersalin hanya dengan line aktif, ditambahkan di sini. |

## Bukan acuan

- `backend/internal/purchasing/adapter/http/handler.go`: aksi `copy` dijaga `CanCreate` (baris 124), diteruskan ke service (baris 128), dan error store menjadi 409 (baris 137).
- `backend/internal/purchasing/application/service.go`: `CopyRequest` hanya meneruskan ke store (baris 85).
- Penyalinan sales order (`CopyOrder`) di tes yang sama: tidak berubah.
- `frontend/features/purchasing/purchase-request-panel.tsx`: tombol Copy to Draft untuk PR REJECTED sudah ada (baris 57); tidak ada input baru.
