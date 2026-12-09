# Acuan add-task-ap-invoice-void-confirm-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v10. Diagram asal: `docs/bpm-haqi/roles/supervisor/p2p/level-3/role-supervisor-l3-ap-invoice-void.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `4fe9b21cc267d6af`, after `e219b562032c704d`.

## Perubahan BPMN

User task baru `ConfirmInvoiceVoid` "Ketik ulang nomor invoice yang di-void" di lane Supervisor sebelum `input`. Tombol Void invoice supplier hanya aktif pada baris yang nomor dokumennya sama dengan nomor yang diketik dan bila alasan terisi. Request void dan guard backend tidak berubah.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `frontend/features/finance/finance-workspace.tsx` | MODIFY | Alasan void bersama ada di baris 105 dan 208; tombol Void invoice POSTED (baris 219) hanya memeriksa alasan. Input konfirmasi dan syarat nomor dokumen ditambahkan untuk invoice supplier. |
| `frontend/tests/finance-workspace.test.tsx` | MODIFY | Tes ini merender `FinanceWorkspace` sebagai Supervisor (baris 52); mock `/supplier-invoices` (baris 14) belum memuat invoice POSTED, jadi kasus konfirmasi void ditambahkan di sini. |

## Bukan acuan

- `backend/internal/finance/adapter/postgres/store.go` (`Store.VoidSupplierInvoice`): guard void tidak berubah.
- `backend/internal/finance/adapter/http/handler.go`: isi request void tidak berubah.
- `backend/test/integration/finance_test.go`: tidak ada perilaku backend baru.

Kasus frontend saja, seperti add-task v9, pada modul finance.
