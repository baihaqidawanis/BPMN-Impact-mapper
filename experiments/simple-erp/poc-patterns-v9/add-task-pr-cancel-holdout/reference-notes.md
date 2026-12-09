# Acuan add-task-pr-cancel-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v9. Diagram asal: `docs/bpm-haqi/roles/staff/p2p/level-3/role-staff-l3-pr-cancel.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `3bb1715fa2c2682d`, after `93de0659d6816014`.

## Perubahan BPMN

User task baru `WriteCancelReason` "Isi alasan pembatalan PR" di lane Staff sebelum task cancel; label dan dokumentasi task cancel diperbarui karena UI tidak lagi mengirim alasan demo. Alasan wajib terisi setelah trim; tanpa alasan, request tidak dikirim.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `frontend/features/purchasing/purchase-request-panel.tsx` | MODIFY | `action` mengirim teks tetap "Diproses dari demo Mini ERP" untuk reject dan cancel (baris 38); tombol Cancel ada di baris 55. Panel perlu input alasan untuk cancel dan pemeriksaan alasan kosong. |
| `frontend/tests/operations-workspaces.test.tsx` | MODIFY | Tes "shows purchase workflow state" (baris 8) sudah me-render panel PR lewat `PurchasingWorkspace`; tes cancel dengan alasan ditambahkan di sini. |

## Bukan acuan

- `backend/internal/purchasing/adapter/postgres/store.go`: `TransitionRequest` cabang `cancel` sudah menolak alasan kosong; backend tidak berubah.
- `backend/internal/purchasing/adapter/http/handler.go`: sudah menerima `reason`.
- Aksi reject di panel yang sama tidak termasuk perubahan ini.
