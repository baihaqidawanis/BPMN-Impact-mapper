# Acuan add-gateway-ap-payment-void-period-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v10. Diagram asal: `docs/bpm-haqi/roles/supervisor/p2p/level-3/role-supervisor-l3-ap-payment-void.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `e615595203d068eb`, after `def885b1ba567caa`.

## Perubahan BPMN

Gateway baru `VoidPeriodDecision` "Tanggal payment di bulan berjalan?" sesudah `valid`; cabang "Tidak" ke task baru `RejectClosedPeriodVoid` yang menolak void tanpa mutasi lalu ke join. Bulan dan tahun `payment_date` dibandingkan dengan tanggal server.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/finance/adapter/postgres/store.go` (`Store.VoidSupplierPayment`) | MODIFY | `VoidSupplierPayment` (baris 451) mengunci payment POSTED tanpa membaca `payment_date` (query baris 461). Pemeriksaan periode ditambahkan sebelum outstanding dikembalikan. |
| `backend/test/integration/finance_test.go` | MODIFY | `TestP2PConsolidatedInvoiceExactMatchPartialPaymentCloseAndVoid` memanggil `VoidSupplierPayment` (baris 110 dan 119); kasus payment periode lalu ditambahkan di sini. |

## Bukan acuan

- `backend/internal/finance/application/service.go`: hanya meneruskan ke store.
- `backend/internal/finance/adapter/http/handler.go`: penolakan tampil sebagai konflik seperti penolakan void lain.
- `frontend/features/finance/finance-workspace.tsx`: pesan konflik sudah ditampilkan.
- `backend/internal/finance/domain/finance.go`: aturan periode boleh di store; letaknya tidak dinilai sebagai berkas wajib.
