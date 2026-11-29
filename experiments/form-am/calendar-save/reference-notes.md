# Ground truth Form AM L3 — simpan penanda kalender

Pasangan diagram menggunakan `before.bpmn` dan `after.bpmn` di direktori ini. Sumber yang diperiksa berada di `C:\xampp\htdocs\form-am`. SHA-256 controller saat diperiksa adalah `341b62f1250691b056873cad17f84d6cdd34c332e9bcf67a4c4f2441e3600921`.

## File yang wajib berubah

| File | Fungsi | Bukti dari baseline |
| --- | --- | --- |
| `app/controllers/Operational_calendarController.php` | `Operational_calendarController::index` | Baris 14–24 memeriksa POST dan CSRF, menormalisasi input, dan memvalidasi tanggal. Baris 26–34 selalu menjalankan upsert untuk tanggal valid, memperbarui `updated_at` bila baris sudah ada, lalu mencatat audit simpan dan menampilkan hasil. |

Form sudah mengirim tanggal, jenis hari, keterangan, dan catatan. Controller sudah punya jalur pesan dan redirect. Helper `OperationalCalendar` menghitung tampilan hari default dan uji `tests/verify_operational_calendar.php` memeriksa aturan kalender tersebut. Perubahan pada form, helper, skema, ekspor, dan file tes lama bersifat opsional di luar target perubahan wajib pada skenario ini. Tes regresi untuk penyimpanan dapat ditulis terpisah.

## Kriteria penerimaan

- Bandingkan penanda **manual** untuk tanggal yang sama memakai nilai efektif setelah normalisasi: `is_working_day`, `label`, dan `notes`. Catatan kosong tersimpan sebagai `NULL`, label kosong menjadi `Holiday/Off`, dan hari kerja memakai label `Hari Operasional`.
- Jika semua nilai efektif sama, lewati penulisan data dan audit `save_operational_calendar`. Pertahankan `updated_at` dan beri pesan bahwa penanda tidak berubah. Perlakukan catatan `NULL` secara konsisten dalam pembandingan.
- Jika salah satu nilai berubah atau baris manual belum ada, jalankan penyimpanan dan catat audit setelah berhasil. Akhir pekan otomatis yang tampil di daftar tetap dihitung sebagai belum ada penanda manual bila tidak memiliki baris di database.
- Tangani kiriman bersamaan agar dua permintaan yang identik tidak menyebabkan pembaruan dan audit ganda. Pembandingan dapat dilakukan lewat kondisi upsert atomik di PostgreSQL. Bedakan hasil tanpa perubahan dari kegagalan database.
- Pertahankan pemeriksaan POST, CSRF, dan validasi tanggal. Tanggal tidak valid tetap menghasilkan pesan penolakan tanpa penyimpanan. Tanggal lampau yang valid tetap boleh disimpan.

## Evaluasi

Untuk output akhir agent, hitung precision, recall, dan F1 dari gabungan path unik berlabel `MODIFY`. Ground truth bernilai satu file. Untuk retrieval, `reference.json` menyediakan anotasi per perubahan bisnis utama. Sequence flow penghubung dan XOR join membantu menjelaskan alur, tanpa menambahkan file wajib. Nilai ketepatan isi plan secara terpisah dari ketepatan seleksi file.
