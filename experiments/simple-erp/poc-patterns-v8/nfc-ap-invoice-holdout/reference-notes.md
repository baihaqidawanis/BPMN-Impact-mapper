# Uji tertahan v8: NFC jalur match invoice supplier

Before adalah salinan byte BPMN Staff P2P Level 3 `role-staff-l3-ap-invoice.bpmn` dari Simple-ERP. After menambah service task `Tetapkan jalur match invoice` sebelum invoice disimpan dan send task `Konfirmasi registrasi invoice` setelah commit. Lane baru `Pemeriksa invoice` memuat user task `Kirim request match invoice`. Request itu berlanjut ke `Cek hak dari jalur invoice`, gateway `Match diizinkan?`, lalu `Proses match invoice` atau `Tolak request match`. Registrasi dan match adalah dua request HTTP terpisah. Pilihan di gateway kedua bergantung pada jalur yang disimpan saat registrasi, bukan pada ambang ketika match, sehingga gateway itu non-free choice. Detektor `nfc_stored_route` mengenali rantai langkah sistem tambahan, send task, user task, dan gateway tambahan.

Level 3 menilai dua perubahan bisnis, seperti kasus NFC E3. `ADD_TASK / LockMatchRoute` adalah penetapan dan penyimpanan jalur saat registrasi. `ADD_GATEWAY / MatchRouteDecision` adalah pemeriksaan hak match berdasarkan jalur tersimpan. Kedua perubahan memakai file yang sama, dan metrik gabungan mendeduplikasi path. Perubahan BPMN lain belum dilabeli; file yang diusulkan untuknya tetap masuk metrik whole-plan.

Kasus ini dibuat pada 2026-12-08, setelah perubahan metode v8 selesai dan sebelum freeze v8. Mapper belum pernah dijalankan pada kasus ini, dan tidak ada perubahan metode yang disetel padanya. Diagram registrasi invoice supplier tidak pernah dipakai sebagai kasus pengembangan atau uji. Anotasi pola NFC ditetapkan dari rancangan gambar. Detektor dijalankan sesudahnya hanya untuk memeriksa bentuk gambar, dan detektor tidak diubah.

## File wajib

| File | Bukti baseline |
| --- | --- |
| `backend/internal/finance/adapter/postgres/store.go` · `Store.CreateSupplierInvoice` dan `Store.MatchSupplierInvoice` | `CreateSupplierInvoice` mengunci PO (`FOR UPDATE`), memeriksa status RECEIVED dan aturan invoice pengganti, menghitung total invoice, lalu menyimpan invoice MATCH_PENDING, baris invoice, dan audit PUR-INV-001 dalam satu transaksi (`store.go:86–136`). Nilai PO dan jalur belum dihitung. `MatchSupplierInvoice` mengunci invoice MATCH_PENDING, menerapkan self-review lewat `authorization.CanSelfReview`, membandingkan baris PO dan invoice dengan `domain.ExactMatch`, lalu menyimpan POSTED atau MATCH_EXCEPTION dengan audit PUR-INV-002 (`store.go:138–211`). Store hanya menerima ID actor, jadi role pemeriksa dibaca dari tabel users dalam transaksi, seperti `CanSelfReview` membaca role tersimpan (`super_admin.go:9–14`). |
| `backend/test/integration/finance_test.go` | `TestP2PConsolidatedInvoiceExactMatchPartialPaymentCloseAndVoid` (`finance_test.go:20–139`) sudah melintasi registrasi invoice oleh Staff, match oleh Supervisor, MATCH_EXCEPTION, resolve-match, dan match ulang. Tambahkan skenario NFC di file ini. Nama fungsi tes bebas. |

Handler registrasi memeriksa `CanCreate`, sedangkan handler match memeriksa `CanApprove` (Supervisor atau Super Admin) sebelum memanggil service (`handler.go:115–132`, `role.go:13–19`). Service meneruskan keduanya ke store (`service.go:80–85`). Keduanya menjadi bukti kontrak dan tidak perlu diubah, karena error konflik dari store sudah menjadi HTTP 409.

`ResolveSupplierInvoice` menghapus dan menulis ulang baris invoice serta total (`store.go:213–252`). Jalur dihitung dari nilai PO, jadi resolve tidak perlu mengubah jalur. Plan yang secara eksplisit menjaga jalur saat resolve dinilai benar pada rubrik.

`000006_finance.up.sql:10–19` memperlihatkan tabel `supplier_invoices` tanpa kolom jalur, dan `000003_settings.up.sql:1–12` memperlihatkan `organization_settings` tanpa ambang otorisasi. Plan harus mencakup migrasi maju untuk menyimpan jalur. Sumber ambang harus dapat dikonfigurasi dan dibaca saat registrasi. Migrasi yang sudah diterapkan cukup dibaca sebagai bukti skema. Lokasi konfigurasi dan nama file baru dinilai pada rubrik plan, sama dengan kasus NFC E3. Perubahan UI dan kontrak API bukan syarat skenario ini.

## Kriteria penerimaan

- Nilai PO dihitung dari jumlah `quantity × unit_price` seluruh baris PO. Nilai di bawah ambang menyimpan `STANDARD`; nilai tepat pada ambang dan di atasnya menyimpan `HIGH_VALUE`. Status MATCH_PENDING, baris invoice, audit PUR-INV-001, dan jalur tersimpan bersama dalam satu transaksi.
- Pada request match berikutnya, invoice `STANDARD` dapat di-match Supervisor atau Super Admin, sedangkan `HIGH_VALUE` hanya oleh Super Admin. Hasil POSTED dan MATCH_EXCEPTION tetap mengikuti `ExactMatch`. Ganti ambang setelah registrasi dan buktikan jalur invoice lama tetap dipakai. Invoice baru memakai ambang baru.
- Supervisor yang me-match invoice `HIGH_VALUE`, jalur kosong atau tidak valid, dan status selain MATCH_PENDING ditolak tanpa perubahan status, versi, atau audit match. Self-review mengikuti aturan yang ada: pembuat invoice hanya boleh me-match bila ia Super Admin aktif.
- Resolve-match tidak mengubah jalur, dan match ulang setelah resolve memakai jalur yang sama.
- Jika pembacaan data atau penyimpanan gagal, transaksi terkait belum menghasilkan state baru. Transaksi registrasi sudah selesai ketika match dimulai.

## Ikatan acuan

- Before SHA-256 `aad634abac3f572cc3ca17b2220214bd05f0338990aa96573e8444c181832f9d`, identik dengan file Simple-ERP.
- After SHA-256 `74f66801e0ea6e3f8442d463bc99be7cbd9f97a154296ad0f7a133c1a5b8816f`.
- Simple-ERP `c9344971a573d5c44d9d4e58f23657eda4d18a86`. Diagram peran berada di working tree lokal sebagai file untracked (`docs/bpm-haqi/roles/`). File kode sama dengan blob HEAD. SHA-256 `store.go` `b23d1c4093f0b52336e0b370677b1668463f211d7b1bbd337107ad408d1d955c`, `finance_test.go` `4b5691329c854a12c3b9fc81ea55dd67084f2f33319d69d0b131805dd5d0ab98`.
- Acuan ditulis oleh satu penilai dari audit source. Simpan di luar input mapper dan agent. Haqi memeriksa acuan ini sebelum hasil kasus ini dibaca.
