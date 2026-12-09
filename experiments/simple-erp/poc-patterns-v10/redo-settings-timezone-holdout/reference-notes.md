# Acuan redo-settings-timezone-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v10. Diagram asal: `docs/bpm-haqi/roles/super-admin/master-data-konfigurasi/level-3/role-super-admin-l3-settings-update.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `d386889ae435d682`, after `a39c9cf557b7aff8`.

## Perubahan BPMN

Flow baru `RetryUnknownTimezone` dari gateway `valid` kembali ke task `input` (redo τ, aturan R2): timezone yang terisi tetapi bukan nama zona IANA ditolak sebagai validasi tanpa perubahan pengaturan atau audit, lalu Super Admin memperbaiki dan menyimpan lagi.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/masterdata/domain/settings.go` (`OrganizationSettings.Validate`) | MODIFY | `Validate` (baris 15) hanya memeriksa timezone tidak kosong (baris 16), sehingga nama yang salah ketik tersimpan. Pemeriksaan nama zona IANA ditambahkan di sini. |
| `backend/internal/masterdata/domain/settings_test.go` | MODIFY | `TestOrganizationSettingsDefaultsAndValidation` (baris 5) menguji `Validate`; kasus timezone tidak dikenal ditambahkan di sini. |

## Bukan acuan

- `backend/internal/masterdata/application/settings.go`: sudah memanggil `Validate` sebelum update (baris 19).
- `backend/internal/masterdata/adapter/postgres/settings.go`: update tidak berubah.
- `frontend/features/settings/settings-form.tsx`: bila gagal, nilai form tetap dan pesan ditampilkan, jadi loop sudah didukung UI.
