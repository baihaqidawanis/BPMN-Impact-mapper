# Acuan add-gateway-master-code-format-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v10. Diagram asal: `docs/bpm-haqi/roles/supervisor/master-data-konfigurasi/level-3/role-supervisor-l3-master-create.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `131f6e26311c9f0a`, after `37633f9ea07d05f4`.

## Perubahan BPMN

Gateway baru `CodeFormatDecision` "Format kode valid?" sesudah `valid`; cabang "Tidak" ke task baru `RejectInvalidCode` yang menolak tanpa menyimpan data atau audit. Kode yang sudah dinormalisasi hanya boleh 1 sampai 20 karakter A-Z, 0-9, dan tanda hubung, tidak diawali atau diakhiri tanda hubung.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/masterdata/domain/entity.go` (`NewRecord`) | MODIFY | `NewRecord` (baris 27) menormalisasi kode (baris 31) dan hanya menolak kode kosong (baris 33); validasi format ditambahkan di sini, setelah normalisasi. |
| `backend/internal/masterdata/domain/entity_test.go` | MODIFY | `TestCAPMDM001MasterRecordValidation` (baris 5) menguji validasi `NewRecord`; kasus kode berformat salah ditambahkan di sini. |

## Bukan acuan

- `backend/internal/masterdata/application/service.go`: memanggil `NewRecord` (baris 23) dan meneruskan galatnya.
- `backend/internal/masterdata/adapter/postgres/store.go`: insert tidak berubah.
- `backend/internal/masterdata/adapter/http/handler.go`: galat validasi sudah dikirim sebagai pesan (baris 63 sampai 65).
- `backend/test/integration/readiness_regression_test.go`: memanggil `NewRecord` dengan kode `SKU-NO-UNIT`, yang tetap valid.
- `frontend/features/master-data/master-data-panel.tsx`: pesan galat server sudah ditampilkan.

Kasus aturan domain dengan tes unit, bentuk yang belum ada pada held-out sebelumnya.
