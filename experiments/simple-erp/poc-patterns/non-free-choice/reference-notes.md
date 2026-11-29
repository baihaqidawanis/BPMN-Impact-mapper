# Ground truth sementara NFC Level 3

Level 3 menilai dua perubahan bisnis. `ADD_TASK / LockApprovalRoute` adalah penetapan dan penyimpanan jalur saat submit. `ADD_GATEWAY / LockedRouteDecision` adalah pemeriksaan kewenangan berdasarkan jalur tersimpan sebelum approve atau reject. Kedua perubahan memakai dua file yang sama. Laporkan hasil per perubahan dan deduplikasi path saat menghitung metrik gabungan. Perubahan BPMN lain belum dilabeli.

| Target edit | Bukti dari Simple-ERP |
|---|---|
| `backend/internal/purchasing/adapter/postgres/store.go` · `Store.TransitionRequest` | Fungsi mengunci PR dan mengecek versi, menjalankan submit/approve/reject, lalu update dan audit dalam transaksi yang sama (`store.go:130–199`). Submit sekarang langsung menetapkan `SUBMITTED`. Tambahkan penghitungan total dan simpan jalur dalam transaksi submit. Pada request review terpisah, baca rute yang tersimpan untuk PR yang sama dan terapkan guard role pada approve dan reject. |
| `backend/test/integration/operations_test.go` · level file | `TestP2PPartialReceiptPostsImmutableSourceLinkedLedger` sudah melintasi submit, maker-checker, dan review Supervisor (`operations_test.go:84–103`). `TestSuperAdminCanSelfApproveP2P` menunjukkan pengecualian self-review yang masih harus berlaku jika role sesuai rute (`operations_test.go:195–216`). Tambahkan skenario NFC di lokasi tes integrasi ini. Nama fungsi tes baru bebas. |

Handler sudah melewatkan aksi, actor, versi, dan alasan ke service (`handler.go:103–140`). Service meneruskannya ke store (`service.go:67–69`). Keduanya menjadi bukti kontrak. Perubahan UI dan kontrak API bukan syarat skenario ini.

`000005_operations.up.sql:1–10` memperlihatkan `quantity` dan `estimated_price` per baris PR serta ketiadaan kolom jalur di tabel PR. Plan harus mencakup migrasi maju untuk menyimpan jalur. Migrasi yang sudah diterapkan cukup dibaca sebagai bukti skema. Sumber ambang harus dapat dikonfigurasi dan dibaca saat submit. `000003_settings.up.sql` belum menyimpan ambang ini. Pilihan lokasi konfigurasi dan nama file baru dinilai pada rubrik plan.

## Acceptance checks untuk kedua level

- Total yang dihitung dari jumlah `quantity × estimated_price` seluruh baris PR di bawah ambang menyimpan `STANDARD`. Total tepat pada ambang dan di atasnya menyimpan `ESCALATED`. Status `SUBMITTED`, versi, audit submit, dan jalur tersimpan bersama dalam satu transaksi.
- Pada request berikutnya, Supervisor menangani `STANDARD` dan Super Admin menangani `ESCALATED`. Uji kedua aksi review, approve dan reject. Reject manual menyimpan alasan reviewer. Ganti ambang setelah submit dan buktikan rute PR lama tetap dipakai. PR baru memakai ambang baru.
- Reviewer yang salah, jalur kosong atau tidak valid, versi usang, status yang salah, dan self-review tanpa pengecualian ditolak tanpa perubahan status, versi, atau audit keputusan. Pengecualian self-review Super Admin tetap tunduk pada jalur PR.
- Jika pembacaan data atau penyimpanan gagal, transaksi terkait belum menghasilkan state baru. Transaksi submit sudah selesai ketika review dimulai.

## Snapshot

- Before SHA-256 `69f85a5a4db7be390af6e12559a7bd11e8060e74f992562b311aeabe2240a40f`.
- After SHA-256 `3a9bca76423b4ccd38307dcac22b7c41165a19899070fe6898f995d4b2ef180c`.
- Ref `main` Simple-ERP `c9344971a573d5c44d9d4e58f23657eda4d18a86`. Bukti diambil dari working tree lokal. SHA-256 `store.go` `bc806637c6b847d3aabcf1c80c6d2352c89545ebf2f6b27e33f4bb9331b47688` dan `operations_test.go` `7df3d774cfaab238a369a332245d60dfcbbbb8f1ae12a4b26708575cfe825101`.
- Acuan sementara hasil audit source oleh satu penilai. Simpan di luar input mapper dan agent. Verifikasi snapshot dan minta review independen sebelum pelaporan final TA.
