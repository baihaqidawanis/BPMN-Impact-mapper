# Acuan nfc-gr-post-reverse-route-holdout

Ditulis 10 Desember 2026, sebelum ada perubahan kode v11. Diagram asal: `docs/bpm-haqi/roles/supervisor/p2p/level-3/role-supervisor-l3-gr-post.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `a4450f4d648240c8`, after `cc9d1172854a1352`.

## Perubahan BPMN

Sesudah `effect1`, task `LockReverseRoute` menetapkan jalur reversal dari nilai GR (STANDARD atau SENIOR) dan menyimpannya untuk GR yang sama. Lalu menyusul `ReturnReceiptPosted` (sendTask), request reversal berikutnya `RequestReceiptReversal` di lane peminta, `LoadReverseRoute`, dan gateway `ReverseRouteDecision` (NFC jalur tersimpan). Jalur STANDARD boleh di-reverse Supervisor atau Super Admin, SENIOR hanya oleh Super Admin. Selain itu `RejectReversalRequest` menolak tanpa mutasi.

## Acuan berkas

| Elemen | Berkas | Aksi | Alasan |
|---|---|---|---|
| `LockReverseRoute` | `backend/internal/purchasing/adapter/postgres/store.go` (`Store.PostReceipt`) | MODIFY | `PostReceipt` (baris 307) membaca line GR beserta sisa quantity line PO (query baris 328), belum harga satuannya. Nilai GR dihitung dari quantity line GR dikali `unit_price` line PO dalam transaksi posting, lalu jalurnya disimpan bersama update GR POSTED (baris 384). |
| `LockReverseRoute` | `backend/test/integration/finance_test.go` | MODIFY | Hanya berkas ini yang memanggil posting GR (baris 59) sekaligus `ReverseReceipt` (baris 89). Kasus GR bernilai besar yang diposting lalu direverse ditambahkan di sini. |
| `ReverseRouteDecision` | `backend/internal/purchasing/adapter/postgres/store.go` (`Store.ReverseReceipt`) | MODIFY | `ReverseReceipt` (baris 398) memeriksa alasan (baris 399), status POSTED (baris 410), dan invoice supplier aktif (baris 414) tanpa memeriksa role. Jalur tersimpan dan role peminta dari tabel `users` dibaca di sini sebelum mutasi, seperti `authorization.CanSelfReview` yang sudah dipakai `PostReceipt` (baris 320). |
| `ReverseRouteDecision` | `backend/test/integration/finance_test.go` | MODIFY | Tes yang sama. Supervisor ditolak pada jalur SENIOR tanpa perubahan saldo, movement, status, atau audit, dan Super Admin diterima. |

Kolom jalur baru memerlukan migrasi baru (berkas baru, tidak dihitung sebagai edit berkas yang ada). Letak nilai ambang dinilai lewat rubrik.

## Bukan acuan

- `backend/test/integration/operations_test.go`: memposting GR (baris 128, 153, 229, dan 401) tanpa reversal; nilainya paling besar 600, di bawah ambang, jadi hasil tes tidak berubah.
- `backend/internal/purchasing/adapter/http/handler.go`: posting dan reversal sudah dibatasi `CanApprove` (baris 211 dan 229), sama dengan jalur STANDARD; pembatasan SENIOR ada di store.
- `backend/internal/purchasing/application/service.go`: `PostReceipt` dan `ReverseReceipt` hanya meneruskan ke store (baris 79 dan 82).
- `frontend/features/purchasing/goods-receipt-panel.tsx`: tidak ada input baru; penolakan tampil sebagai pesan konflik.
