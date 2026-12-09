# Acuan nfc-ap-payment-post-void-route-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v10. Diagram asal: `docs/bpm-haqi/roles/supervisor/p2p/level-3/role-supervisor-l3-ap-payment-post.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `2fbf1481e75b1c39`, after `801034acf36c8dd0`.

## Perubahan BPMN

Sesudah `effect1`, task `LockVoidRoute` menetapkan jalur void dari jumlah payment (STANDARD atau SENIOR) dan menyimpannya untuk payment yang sama. Lalu `ReturnPaymentReceipt` (sendTask), request void berikutnya `RequestPaymentVoid` di lane peminta, `LoadVoidRoute`, dan gateway `VoidRouteDecision` (NFC jalur tersimpan): STANDARD boleh Supervisor atau Super Admin, SENIOR hanya Super Admin; selain itu `RejectVoidRequest` tanpa mutasi.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/finance/adapter/postgres/store.go` (`Store.PostSupplierPayment`) | MODIFY | `PostSupplierPayment` (baris 346) mengubah payment menjadi POSTED (baris 437); jalur dihitung dari `amount` lalu disimpan dalam transaksi yang sama. |
| `backend/internal/finance/adapter/postgres/store.go` (`Store.VoidSupplierPayment`) | MODIFY | `VoidSupplierPayment` (baris 451) membaca jalur tersimpan (query baris 461) dan role aktor dari tabel `users`, cara yang sama dengan `authorization.CanSelfReview`. |
| `backend/test/integration/finance_test.go` | MODIFY | Tes P2P memosting payment (baris 97 dan 105) lalu void sebagai Super Admin (baris 110 dan 119); kasus Supervisor yang ditolak pada jalur SENIOR ditambahkan di sini. |

## Bukan acuan

- `backend/test/integration/operations_test.go`: memosting payment (baris 183 dan 245) tanpa void; jalur yang tersimpan tidak mengubah hasilnya.
- `backend/internal/finance/adapter/http/handler.go`: void sudah dibatasi untuk Supervisor dan Super Admin; pembatasan SENIOR ada di store.
- `backend/internal/finance/application/service.go`: hanya meneruskan ke store.
- `frontend/features/finance/finance-workspace.tsx`: tidak ada input baru; penolakan tampil sebagai pesan konflik.

Kolom jalur baru memerlukan migrasi baru (berkas baru, tidak dihitung sebagai edit berkas yang ada). Letak nilai ambang dinilai lewat rubrik.
