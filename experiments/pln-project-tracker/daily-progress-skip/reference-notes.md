# Ground truth PLN Project Tracker L3 — simpan perubahan progres harian

Scope uji ini adalah pembaruan satu catatan progres harian yang sudah ada. Baseline diambil dari `C:\plnprojecttracker`. SHA-256 file handler saat diperiksa adalah `8379e302cf1fc3fb808500d95196967c3a2b02b1279804d480af5f0d0559a5c5`.

## Satu file yang wajib berubah

| File | Fungsi | Bukti baseline |
| --- | --- | --- |
| `app/api/daily-progress/route.ts` | `PUT` | Baris 76–105 memeriksa sesi dan ID serta, bila `lastSeenUpdatedAt` dikirim, menolak versi kedaluwarsa dengan HTTP 409. Baris 107–124 langsung meng-update catatan dan mengembalikannya beserta relasi `page`. |

`prisma/schema.prisma` sudah mendefinisikan `updatedAt` dan `lastEditedBy` pada `DailyProgress`. Frontend sudah menerima bentuk respons pembaruan yang dapat dipakai kembali untuk hasil skip. Model database, frontend, serta operasi GET, POST, dan DELETE tidak memerlukan perubahan untuk skenario ini.

## Kriteria penerimaan

- Setelah pengecekan yang sudah ada, bandingkan nilai efektif `date`, `activityType`, `description`, `targetIfPlan`, `pic`, `category`, dan `sortOrder` dengan catatan tersimpan. Perlakukan tanggal sebagai nilai waktu dan pertahankan semantik pembaruan sekarang untuk nilai kosong serta field yang tidak dikirim. `lastEditedBy` dan `updatedAt` adalah metadata, sehingga keduanya tidak menjadi pemicu pembaruan.
- Bila isi sama, jangan panggil operasi update. Kembalikan catatan tersimpan beserta `page` dengan bentuk respons sukses yang sama. `updatedAt` dan `lastEditedBy` tetap, termasuk jika penyunting pada request berbeda.
- Bila isi berbeda, simpan perubahan dan kembalikan bentuk respons lama. Contoh uji adalah perubahan deskripsi, pengosongan tanggal target, atau perubahan urutan.
- Request dengan versi lama tetap mendapat HTTP 409 walaupun isinya sama. Sesi yang tidak sah dan ID yang tidak valid tetap mengikuti respons saat ini. Catatan yang tidak ditemukan dan kegagalan database tidak boleh diklasifikasikan sebagai hasil skip sukses.
- Hindari keputusan berdasarkan catatan yang sudah berubah di antara pembacaan dan penulisan. Pertahankan pengecekan versi pada batas penulisan saat menangani perubahan bersamaan. Dua request identik yang sama-sama boleh diproses tidak perlu memicu dua pembaruan.

Untuk evaluasi agent, deduplikasi seluruh path `MODIFY` dan cocokkan dengan satu file wajib. Anotasi di `reference.json` mengaitkan perubahan bisnis utama dengan pemilik operasi tulis. XOR join dan panah penghubung tidak memperkenalkan file wajib tambahan. Simpan referensi ini di luar repo source yang dianalisis.
