# Acuan add-gateway-gr-reverse-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v9. Diagram asal: `docs/bpm-haqi/roles/supervisor/p2p/level-3/role-supervisor-l3-gr-reverse.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `cf098c0c1af3ee6c`, after `930984aec46d6ede`.

## Perubahan BPMN

Gateway baru `ReversalPeriodDecision` "Masih dalam 30 hari sejak posting?" sesudah `valid`; cabang "Tidak" ke task baru `RejectLateReversal` yang menolak reversal tanpa mutasi lalu ke join. Batas dihitung dari `posted_at` GR dan waktu server.

## Acuan berkas

| Elemen | Berkas | Aksi | Alasan |
|---|---|---|---|
| `ReversalPeriodDecision`, `RejectLateReversal` | `backend/internal/purchasing/adapter/postgres/store.go` (`Store.ReverseReceipt`) | MODIFY | `ReverseReceipt` (baris 398) mengunci GR POSTED tanpa membaca `posted_at`, yang diisi saat posting (`PostReceipt`, baris 384). Pemeriksaan periode ditambahkan sebelum saldo dikurangi. |
| `ReversalPeriodDecision`, `RejectLateReversal` | `backend/test/integration/finance_test.go` | MODIFY | `TestP2PConsolidatedInvoiceExactMatchPartialPaymentCloseAndVoid` sudah memanggil `ReverseReceipt` (baris 89); kasus GR di luar periode ditambahkan di sini. |

## Bukan acuan

- `backend/internal/purchasing/application/service.go`: hanya meneruskan ke store.
- `frontend/features/purchasing/goods-receipt-panel.tsx`: penolakan tampil sebagai pesan konflik seperti penolakan reversal lain.
- `backend/internal/purchasing/domain/`: batas 30 hari boleh berupa konstanta di store; letaknya tidak dinilai sebagai berkas wajib.
