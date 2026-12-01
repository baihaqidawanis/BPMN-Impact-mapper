# Uji tertahan Switch — pencatatan draft pembayaran pemasok

Baseline adalah BPMN Staff P2P Level 3 dari Simple-ERP, `docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-ap-payment.bpmn`. After menambah kebijakan pada pencatatan draft: referensi yang diisi paling banyak 35 karakter Unicode setelah spasi tepi diabaikan untuk pengukuran. Jika pemeriksaan ini gagal, alur yang sudah masuk jalur pencatatan berpindah ke jalur penolakan yang juga digunakan untuk kegagalan lain. Tidak ada percobaan ulang atau transaksi pembayaran bank.

## File acuan

- `backend/internal/finance/adapter/http/handler.go` — route `POST /supplier-payments` memakai `Handler.createSupplierPayment`. Setelah pemeriksaan akses dan decoding, handler langsung memanggil service. Tambahkan validasi panjang pada batas API pemasok sebelum service dipanggil. Gunakan format pesan JSON yang sudah tersedia dengan HTTP 400. Ini adalah kebijakan input endpoint pencatatan draft. Field `reference` sudah tersedia dan skema menyimpannya sebagai teks.
- `backend/internal/finance/adapter/http/handler_test.go` — file ini sudah menguji pembatasan peran untuk endpoint yang sama. Tambahkan regresi dengan tes HTTP yang dapat memeriksa apakah jalur pembuatan dipanggil. Nama tes bebas.

Label hanya diletakkan pada gateway panjang referensi. Hasil utama rencana dinilai dari gabungan path unik yang diusulkan untuk diubah. BPMN menggambarkan perpindahan dari jalur pencatatan ke jalur gagal pada level bisnis. Pemeriksaan panjang di API dapat dilakukan sebelum validasi data di transaksi. Untuk payload yang melanggar lebih dari satu aturan sekaligus, prioritas pesan antarvalidasi bisnis berada di luar lingkup skenario.

## Kriteria penerimaan

- Dengan field lain valid, referensi kosong, referensi 35 karakter, dan referensi 35 karakter dengan spasi di tepi tetap mengikuti jalur pembuatan draft dan mengembalikan HTTP 201. Pengukuran tidak mengubah nilai yang diteruskan ke jalur penulisan.
- Dengan field lain valid, referensi 36 karakter mengembalikan HTTP 400 dengan pesan yang menjelaskan batas panjang. Pemeriksaan memakai jumlah karakter Unicode sehingga referensi multibyte diperlakukan dengan batas yang sama.
- Pada penolakan panjang, service pembuatan tidak dipanggil, sehingga draft, alokasi, dan audit pencatatan tidak terbentuk.
- Role yang tidak berhak tetap mendapat HTTP 403. JSON tidak valid tetap ditolak. Untuk referensi yang memenuhi batas, kegagalan dari service tetap memakai penanganan konflik yang tersedia. Alur pembayaran pelanggan dan aksi post atau void berada di luar perubahan.

## Snapshot

- Before SHA-256 `b58f3c618506f192a88d3146bff61d1478bab2e706a61dae3e1995a627c27984`
- After SHA-256 `5a11f908e0ba110a4159404290de0811829a37202669a8a44781e33ed3b3354c`
- Acuan diturunkan dari kode lokal sebelum inferensi. Gunakan satu versi snapshot Simple-ERP dan catat versinya saat Run 1.
