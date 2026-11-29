# Ground truth uji tertahan — Redo pembuatan Goods Receipt

Before adalah salinan BPMN Staff P2P Level 3 `role-staff-l3-gr-create.bpmn` dari Simple-ERP. After mengusulkan jalur baru setelah percobaan pembuatan ditolak. Staff mengulangi task **Pilih PO line dan jumlah diterima** setelah pilihan terkini menunjukkan koreksi yang bisa dilakukan. Ini pengulangan input pada pembuatan dokumen baru. Retry terjadi sebelum ada Goods Receipt yang berhasil dibuat.

## File wajib

| File | Lokasi | Bukti baseline |
| --- | --- | --- |
| `frontend/features/purchasing/goods-receipt-panel.tsx` | `create`, dengan logika pemilihan PO/baris yang dapat digunakan kembali | `create` mengirim POST pembuatan melalui `run`. Pada gagal, `run` hanya melaporkan pesan. `selectOrder` sudah membaca detail PO dan menyiapkan baris yang masih punya sisa. Jalur pemulihan harus khusus untuk aksi pembuatan. |

`frontend/lib/api.ts` sudah menyediakan `APIError.status`. Backend sudah menyediakan pembacaan detail PO, membuat draft dalam transaksi, dan mengembalikan HTTP 409 ketika pembuatan gagal. HTTP 409 dari endpoint ini mencakup lebih dari satu penyebab. Status itu hanya memulai pemeriksaan ulang, sementara keputusan menawarkan koreksi bergantung pada kondisi PO dan pilihan yang benar-benar dapat dikoreksi. Perubahan backend, skema, dan file tes lama tidak diperlukan. Baseline panel diperiksa dengan SHA-256 `74db5c6e72f8453f59f80298b336fcc56e424d0e678f90c6d1914c9b48b5a240`.

## Kriteria penerimaan

- Pembuatan normal tetap membuat satu Goods Receipt DRAFT dan memakai respons sukses yang ada.
- Setelah HTTP 409 dari aksi buat, muat ulang **PO yang sama**. Jika PO masih `ISSUED` atau `PARTIALLY_RECEIVED` dan detail terbaru menunjukkan bahwa baris atau jumlah yang diajukan bisa dikoreksi, tampilkan pilihan terbaru. Contoh uji: baris yang ditolak tidak terhubung ke PO tersebut dan pembacaan ulang menemukan baris yang valid dengan sisa positif.
- Staff meninjau dan mengisi ulang baris atau jumlah, lalu menekan Buat Receipt sendiri. Aksi baru memakai data yang dikoreksi dan kembali melewati validasi backend. Satu konflik tidak langsung memicu POST kedua.
- Respons 403, kegagalan jaringan, kegagalan membaca ulang detail, PO yang sudah tidak memenuhi syarat, dan pilihan yang tidak dapat dikoreksi berakhir sebagai kegagalan percobaan. Jangan menawarkan retry berdasarkan data lama atau menerapkan hasil baca untuk PO lain jika pengguna sudah berganti pilihan saat permintaan berjalan.
- Pembuatan yang ditolak tidak menghasilkan draft yang berhasil dibuat. Jalur Redo tidak menjalankan posting stok, dan operasi post, cancel, serta reverse mempertahankan perilakunya.

## Protokol uji

Gunakan pasangan BPMN ini dan source `C:\Simple-ERP`. Samakan konfigurasi dengan run Redo pengembangan yang dijadikan pembanding. Simpan hasil run agent pertama sebelum mengubah model, instruksi, atau retrieval. File referensi ini hanya dipakai setelah run untuk penilaian. Ukur file `MODIFY` unik untuk seluruh plan, serta nilai kualitas Markdown terpisah.
