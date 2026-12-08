# Uji tertahan v8: Skip status master data

Before adalah salinan byte BPMN Supervisor master data Level 3 `role-supervisor-l3-master-status.bpmn` dari Simple-ERP. After menambah flow `SkipSameStatus` dari gateway `Syarat terpenuhi?` langsung ke gateway gabungan hasil. Flow itu berlaku bila kind valid, versi cocok, dan status aktif yang diminta sama dengan status tersimpan. Kondisi flow `Ya` dipersempit menjadi status yang berbeda. Flow baru tanpa task bernama melompati `Update active dan version` dan `Audit SET_MASTER_DATA_STATUS; commit`, sehingga reduksi graf aktivitas menyisipkan task tak terlihat skip (aturan R1).

Kasus ini dibuat pada 2026-12-08, setelah perubahan metode v8 selesai dan sebelum freeze v8. Mapper belum pernah dijalankan pada kasus ini, dan tidak ada perubahan metode yang disetel padanya. Diagram status master data tidak pernah dipakai sebagai kasus pengembangan atau uji. Anotasi pola skip ditetapkan dari rancangan gambar. Detektor dijalankan sesudahnya hanya untuk memeriksa bentuk gambar, dan detektor tidak diubah.

## File wajib

| File | Bukti baseline |
| --- | --- |
| `backend/internal/masterdata/adapter/postgres/store.go` · `Store.SetActive` | Fungsi membuka transaksi, langsung menjalankan `UPDATE … SET active=$1,version=version+1,updated_at=now() WHERE id=$2 AND version=$3`, menolak bila tidak tepat satu baris berubah, lalu mencatat audit `SET_MASTER_DATA_STATUS` dan commit (`store.go:81–103`). Status tersimpan belum dibaca, sehingga request dengan status yang sama tetap menaikkan versi dan menulis audit. Perubahan membaca `active` dan `version` record dalam transaksi yang sama sebelum update. Versi yang tidak cocok tetap konflik, sedangkan status yang sama selesai tanpa update dan audit. |
| `backend/test/integration/readiness_regression_test.go` | Di antara file tes integrasi, hanya file ini yang mengimpor store master data (`masterpg.Store`); paket `masterdata` sendiri hanya punya tes unit domain. `TestCreateProductRequiresActivePCS` (`readiness_regression_test.go:46–71`) memakai pool integrasi dan menghitung baris serta audit setelah request gagal. Skenario ini membutuhkan pemeriksaan yang sama. Tambahkan skenario status sama di file ini. Nama tes bebas. |

Handler `PATCH /{kind}/{id}/status` (`handler.go:21`, `handler.go:69–93`) membaca `Active` dan `Version`, memeriksa role `CanApprove`, lalu mengubah error service menjadi HTTP 409 dan sukses menjadi 204 tanpa body. Service meneruskan request ke store (`service.go:31–33`). Respons sukses tidak membawa versi, jadi handler, service, dan frontend tidak perlu diubah. Frontend selalu mengirim kebalikan status yang tampil dan memuat ulang daftar setelah sukses (`frontend/features/master-data/master-data-panel.tsx:17`). Request dengan status sama karena itu datang dari klien API atau tampilan yang usang. Kolom `active` dan `version` sudah ada di keempat tabel master (`000002_masterdata.up.sql`), sehingga skema tidak berubah.

Aturan file tes sama dengan acuan sebelumnya: file tes yang sudah ada dan sudah menjalankan kode yang berubah. Tes integrasi di file baru pada paket yang sama dinilai pada rubrik. Pada metrik file, file baru tidak dihitung sebagai FP, tetapi `readiness_regression_test.go` yang tidak diedit tetap dihitung sebagai FN.

## Kriteria penerimaan

- Request dengan status berbeda dan versi cocok tetap berjalan seperti sekarang: `active` berubah, versi naik satu, audit `SET_MASTER_DATA_STATUS` dengan state baru tercatat, dan respons 204.
- Request dengan status sama dan versi cocok mendapat respons sukses yang sama (204). `active`, `version`, `updated_at`, dan jumlah audit record tidak berubah.
- Versi usang ditolak sebagai konflik (409), baik statusnya sama maupun berbeda, tanpa perubahan dan tanpa audit.
- Kind yang tidak valid dan ID yang tidak ada tetap ditolak seperti sekarang. Status tersimpan dibaca dalam transaksi yang sama dengan update.

## Ikatan acuan

- Before SHA-256 `40d75181b0d6296d1d2874f303dcbcb6aba93ead578a3e7432634bdd3e650392`, identik dengan file Simple-ERP.
- After SHA-256 `d6a25e8688235a34f62965493095db208449268ac71e72a570cdf3bd6bc70ce6`.
- Simple-ERP `c9344971a573d5c44d9d4e58f23657eda4d18a86`. Diagram peran berada di working tree lokal sebagai file untracked (`docs/bpm-haqi/roles/`). File kode sama dengan blob HEAD. SHA-256 `store.go` `d838d63024920cd1801df70d90fbeedb7cc6c81f8a2fcb84fac183fe2e616fc9`, `readiness_regression_test.go` `1ec91429e9ec2c5f58fcb9f04cd0f9dd4fc8778df8f2fd6575017442f0f2dc68`.
- Acuan ditulis oleh satu penilai dari audit source. Simpan di luar input mapper dan agent. Haqi memeriksa acuan ini sebelum hasil kasus ini dibaca.
