# Acuan skip-delivery-reverse-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v10. Diagram asal: `docs/bpm-haqi/roles/supervisor/inventory/level-3/role-supervisor-l3-delivery-reverse.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `583df81820376111`, after `1e165a9eea8d00a3`.

## Perubahan BPMN

Flow baru `SkipReversedDelivery` dari gateway `valid` langsung ke `result_merge` (skip τ, aturan R1): reversal untuk delivery yang sudah REVERSED selesai sebagai sukses dengan data delivery saat ini, tanpa perubahan stok, movement, delivered quantity, status, versi, atau audit.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/sales/adapter/postgres/store.go` (`Store.ReverseDelivery`) | MODIFY | `ReverseDelivery` (baris 439) menolak semua status selain POSTED (baris 451); status REVERSED dikembalikan sebagai sukses tanpa mutasi. |
| `backend/test/integration/finance_test.go` | MODIFY | `TestO2CConsolidatedInvoicePartialPaymentCompletionAndVoid` memanggil `ReverseDelivery` (baris 197); kasus reversal ulang ditambahkan di sini. |

## Bukan acuan

- `backend/internal/sales/application/service.go`: hanya meneruskan ke store.
- `backend/internal/sales/adapter/http/handler.go`: respons sukses sudah memakai dokumen dari store.
- `frontend/features/sales/delivery-panel.tsx`: tidak ada input baru.
