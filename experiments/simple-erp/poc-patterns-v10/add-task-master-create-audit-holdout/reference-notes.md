# Acuan add-task-master-create-audit-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v10. Diagram asal: `docs/bpm-haqi/roles/super-admin/master-data-konfigurasi/level-3/role-super-admin-l3-master-create.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `7aab67cdc46f9e1d`, after `6662dee48242c188`.

## Perubahan BPMN

Service task baru `RecordMasterSnapshot` "Siapkan metadata audit data master" di antara `effect0` (insert) dan `effect1` (audit, commit). Audit CREATE_MASTER_DATA membawa jenis, kode, dan nama data master dalam transaksi yang sama.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/masterdata/adapter/postgres/store.go` (`Store.Create`) | MODIFY | `Store.Create` (baris 51) menulis audit CREATE_MASTER_DATA tanpa metadata (baris 75); kolom `metadata jsonb` sudah ada di `audit_entries`, jadi tidak perlu migrasi. |
| `backend/test/integration/readiness_regression_test.go` | MODIFY | `TestCreateProductRequiresActivePCS` (baris 46) satu-satunya tes integrasi yang memanggil `Store.Create` (baris 58) dan sudah membaca `audit_entries` (baris 65); kasus metadata audit pembuatan yang berhasil ditambahkan di sini. |

## Bukan acuan

- `backend/internal/masterdata/application/service.go`: hanya membuat record lalu meneruskan ke store.
- `backend/internal/masterdata/domain/entity.go`: normalisasi kode sudah ada di `NewRecord`.
- `frontend/features/master-data/master-data-panel.tsx`: tidak ada tampilan baru.

Tes yang menjalankan kode ini bernama menurut readiness, bukan menurut modul master data.
