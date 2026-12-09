# Acuan nfc-po-convert-issue-route-holdout

Ditulis 10 Desember 2026, sebelum ada perubahan kode v11. Diagram asal: `docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-po-convert.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `1a4d4c548d9a4b14`, after `1c090a030ef79988`.

## Perubahan BPMN

Sesudah line PR disalin ke PO (`effect0`), task `LockIssueRoute` menetapkan jalur issue dari total PO (STANDARD atau SENIOR) dan menyimpannya untuk PO yang sama. Lalu menyusul `ReturnOrderDraft` (sendTask), request issue berikutnya `RequestOrderIssue` di lane penerbit, `LoadIssueRoute`, dan gateway `IssueRouteDecision` (NFC jalur tersimpan). Jalur STANDARD boleh di-issue Supervisor atau Super Admin, SENIOR hanya oleh Super Admin. Selain itu `RejectIssueRequest` menolak tanpa mutasi.

## Acuan berkas

| Elemen | Berkas | Aksi | Alasan |
|---|---|---|---|
| `LockIssueRoute` | `backend/internal/purchasing/adapter/postgres/store.go` (`Store.ConvertToOrder`) | MODIFY | `ConvertToOrder` (baris 200) menyalin line PR ke PO (baris 226), lalu mengubah PR menjadi CONVERTED_TO_PO (baris 230) dan menulis audit PUR-PO-001 (baris 234). Total PO dihitung sesudah salinan line, lalu jalurnya disimpan dalam transaksi yang sama. |
| `LockIssueRoute` | `backend/test/integration/operations_test.go` | MODIFY | `TestP2PPartialReceiptPostsImmutableSourceLinkedLedger` (baris 84) mengonversi PR (baris 102), menguji larangan pembuat PO meng-issue (baris 106), lalu meng-issue sebagai Supervisor (baris 109). Kasus PO bertotal besar ditambahkan di berkas ini. |
| `IssueRouteDecision` | `backend/internal/purchasing/adapter/postgres/store.go` (`Store.IssueOrder`) | MODIFY | `IssueOrder` (baris 242) meng-issue lewat satu UPDATE yang dijaga status DRAFT, versi, dan pembuat PO kecuali Super Admin aktif (baris 249). Jalur tersimpan dan role peminta dari tabel `users` dibaca di sini, seperti subquery Super Admin pada UPDATE itu. |
| `IssueRouteDecision` | `backend/test/integration/operations_test.go` | MODIFY | Tes yang sama. Supervisor ditolak pada jalur SENIOR tanpa perubahan status, versi, atau audit, dan Super Admin diterima. |

Kolom jalur baru memerlukan migrasi baru (berkas baru, tidak dihitung sebagai edit berkas yang ada). Letak nilai ambang dinilai lewat rubrik.

## Bukan acuan

- `backend/test/integration/finance_test.go`: mengonversi dan meng-issue PO bertotal 1.000 (baris 40 dan 44). Total ini di bawah ambang, jadi jalurnya STANDARD dan hasil tes tidak berubah.
- `backend/internal/purchasing/adapter/http/handler.go`: issue sudah dibatasi `CanApprove` (baris 175), sama dengan jalur STANDARD; pembatasan SENIOR ada di store.
- `backend/internal/purchasing/application/service.go`: `ConvertToOrder` dan `IssueOrder` hanya meneruskan ke store (baris 70 dan 73).
- `frontend/features/purchasing/purchase-order-panel.tsx`: form issue (baris 22) tidak mendapat input baru; penolakan tampil sebagai pesan konflik (baris 17).
