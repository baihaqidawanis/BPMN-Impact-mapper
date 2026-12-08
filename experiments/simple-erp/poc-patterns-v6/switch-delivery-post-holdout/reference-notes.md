# Uji tertahan v6 — Switch posting Delivery

Before adalah salinan byte BPMN Staff inventory Level 3 `role-staff-l3-delivery-post.bpmn` dari Simple-ERP. After menambah service task `Periksa status pelanggan SO` dan gateway `Pelanggan SO masih aktif?` pada cabang posting, sebelum stok dikurangi. Jika pelanggan SO sudah nonaktif, flow `SwitchToFailedPost` memindahkan posting langsung ke jalur gagal yang sudah ada (`Siapkan hasil cabang`). Flow itu tanpa task bernama dan menghubungkan dua cabang gateway `Syarat terpenuhi?`, jadi reduksi graf aktivitas menyisipkan task tak terlihat switch (aturan R3).

Kasus ini dibuat pada 2026-12-08 sebelum kode v6 diubah. Proses posting delivery tidak pernah dipakai sebagai kasus pengembangan atau uji.

## File wajib

| File | Bukti baseline |
| --- | --- |
| `backend/internal/sales/adapter/postgres/store.go` · `Store.PostDelivery` | Fungsi mengunci delivery dan SO induk (`FOR UPDATE OF d,s`), memeriksa DRAFT, versi, dan status SO, lalu memeriksa sisa dan stok per baris sebelum mengurangi stok, menulis stock movement, mengubah status, dan mencatat audit SAL-DLV-002 dalam satu transaksi (`store.go:349–437`). Status pelanggan belum dibaca. Pemeriksaan pelanggan harus berada dalam transaksi ini sebelum stok berubah, sehingga kegagalan mengembalikan `ErrConflict` tanpa commit. |
| `backend/test/integration/operations_test.go` | `TestPostingDraftDeliveryCannotReviveCancelledOrder` (`operations_test.go:586`) sudah menguji posting delivery DRAFT setelah keadaan SO induk berubah. Tambahkan skenario pelanggan dinonaktifkan setelah delivery dibuat. Nama tes bebas. |

Pola yang sama sudah ada di `Store.CreateOrder`, yang menolak pelanggan nonaktif (`store.go:37–40`). Handler posting mengubah error service menjadi HTTP 409 yang sudah dipakai frontend. Penonaktifan pelanggan sudah tersedia melalui `masterdata` `Store.SetActive`. Perubahan handler, service, frontend, dan skema tidak diperlukan.

## Kriteria penerimaan

- Delivery dengan pelanggan aktif tetap diposting seperti sekarang: stok berkurang, stock movement keluar tercatat, delivery POSTED, SO PARTIALLY_DELIVERED atau DELIVERED, dan audit SAL-DLV-002.
- Jika pelanggan SO nonaktif saat posting, request gagal dengan konflik. Stok, stock movement, `delivered_quantity`, status dan versi delivery, status dan versi SO, serta audit posting tidak berubah. Delivery tetap DRAFT.
- Pemeriksaan dibaca dalam transaksi posting, sebelum stok berubah. Kegagalan membaca status pelanggan juga menolak request tanpa commit.
- Aksi cancel, reverse, dan pembuatan delivery mempertahankan perilakunya. Delivery DRAFT yang gagal diposting tetap dapat dibatalkan.

## Ikatan acuan

- Before SHA-256 `8b1e17d71302519fbd0104cac4e30262f1e0a981d941b76680f8a3ffa9bef941`, identik dengan file Simple-ERP.
- After SHA-256 `69348d8e00f473481accfef5696ee8a2b1f2a88ba9248fb43eed74a1c8174d14`.
- Simple-ERP `c9344971a573d5c44d9d4e58f23657eda4d18a86`. SHA-256 `store.go` `cd2625b386f9f315baa854878832f2b731a2122d84e35d533d5bcc34d90bda67`, `operations_test.go` `7df3d774cfaab238a369a332245d60dfcbbbb8f1ae12a4b26708575cfe825101`.
- Acuan ditulis oleh satu penilai dari audit source. Simpan di luar input mapper dan agent.
