# Acuan sementara: Skip saat atasan menyetujui ulang

**Perubahan BPMN.** Pada `l3-setujui-permintaan-cuti.bpmn`, gateway `Boleh disetujui?` mendapat flow baru `FLOW-CUTI-L3-SETUJUI-13` ("Sudah disetujui atasan ini") langsung ke join. Simpan status dan catat riwayat dilewati, jadi reduksi graf aktivitas menyisipkan skip τ di flow itu (R1). Acuan dinilai pada `MODIFY_SEQUENCE_FLOW / FLOW-CUTI-L3-SETUJUI-13`.

| Target edit wajib | Bukti dari Simple-Cuti |
|---|---|
| `backend/internal/leave/application/service.go` · `Service.Review` | `Review` membaca permintaan, memanggil `domain.Decide`, lalu `Store.SaveDecision` dengan trace cabang (`service.go:75–92`). Persetujuan ulang oleh atasan yang sama harus mengembalikan permintaan yang tersimpan tanpa memanggil `SaveDecision`, jadi tidak ada update dan tidak ada event baru. Saat ini `Decide` menolak semua status selain `SUBMITTED` dengan `ErrNotPending` (`leave_request.go:123–124`), yang dipetakan ke 409 `NOT_PENDING` (`handler.go:120`). |
| `backend/internal/leave/application/service_test.go` · tingkat file | Tes service memakai store memori `leavetest` dan jam tetap (`service_test.go:13–17`, `49–82`). Tambahkan regresi di sini: approve dua kali oleh atasan yang sama menghasilkan status `APPROVED` dan tepat satu event keputusan. Nama tes baru bebas. |

Domain boleh mendapat helper, tetapi itu tidak wajib; keputusan untuk tidak menyimpan hanya bisa diambil di `Service.Review`, tempat `SaveDecision` dipanggil. Handler, store PostgreSQL, migrasi, dan frontend tidak perlu berubah: handler sudah membalas 200 dengan permintaan yang dikembalikan service, dan panel review hanya menampilkan permintaan `SUBMITTED`.

## Acceptance checks

- Approve pertama oleh Budi atas permintaan `SUBMITTED` tetap seperti sekarang: status `APPROVED`, satu event trace setuju.
- Approve kedua oleh Budi atas permintaan yang sama mengembalikan permintaan `APPROVED` apa adanya. Tidak ada update, `decided_at` tidak berubah, dan event tidak bertambah.
- Reject oleh Budi setelah ia menyetujui, approve oleh atasan lain, atau approve atas permintaan `REJECTED` tetap gagal dengan `NOT_PENDING` (`handler_test.go:98–108` tetap lolos).
- Pemeriksaan peran dan larangan meninjau permintaan sendiri tetap berlaku sebelum cabang ini.

## Snapshot

Simple-Cuti belum punya commit; isi pohon dikunci di `../snapshot.json` (tree SHA-256 `dbf59621101661253af83824726d6144d6427b24aa010e3ecf51c00f2a154740`). Hash before, after, dan acuan ada di `../manifest.json`. Acuan ini ditulis oleh satu penilai dari source sebelum Mapper pernah dijalankan pada Simple-Cuti; simpan di luar input Mapper dan minta penilaian independen sebelum dipakai sebagai hasil akhir TA.
