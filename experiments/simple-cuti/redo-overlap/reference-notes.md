# Acuan sementara: Redo saat tanggal cuti bertumpuk

**Perubahan BPMN.** Pada `l3-ajukan-permintaan-cuti.bpmn`, cabang `Ya` dari `Pengajuan boleh disimpan?` kini melewati task `Periksa cuti lain pada tanggal yang sama` dan gateway `Tanggal bertumpuk?`. Cabang `Ya, pilih tanggal lain` kembali langsung ke `Isi tanggal dan alasan`, jadi formulir, pemeriksaan isian, dan pemeriksaan tumpang tindih diulang. Reduksi graf aktivitas menyisipkan redo τ di flow itu (R2). Acuan dinilai pada `ADD_GATEWAY / GW-CUTI-L3-AJUKAN-OVERLAP`.

| Target edit wajib | Bukti dari Simple-Cuti |
|---|---|
| `backend/internal/leave/application/service.go` · `Service.Submit` | `Submit` membuat permintaan lewat `domain.NewRequest` lalu langsung `Store.Create` (`service.go:56–71`). Sebelum `Create`, baca permintaan karyawan itu dengan `Store.Requests(ctx, actor.ID)` yang sudah ada (`service.go:52`) dan tolak bila rentangnya beririsan dengan permintaan `SUBMITTED` atau `APPROVED`. Kesalahan baru diletakkan di application seperti `ErrBadDate` (`service.go:12`) atau di domain. |
| `backend/internal/leave/adapter/http/handler.go` · `failures` | Kesalahan yang tidak ada di tabel `failures` jatuh ke 500 `INTERNAL` (`handler.go:109–135`). Tambahkan pemetaan dengan pesan bisnis, misalnya 409 "Tanggal cuti bertumpuk dengan pengajuan lain." |
| `backend/internal/leave/application/service_test.go` · tingkat file | Store memori `leavetest` sudah menyaring `Requests` per karyawan (`leavetest/store.go:51–58`). Tambahkan regresi di sini. Nama tes baru bebas. |

Store PostgreSQL tidak perlu berubah karena `Store.Requests` sudah ada. Frontend juga tidak: formulir mengosongkan isian hanya setelah berhasil dan menampilkan pesan `APIError` dari server (`leave-request-form.tsx:19–35`), jadi karyawan kembali ke formulir dengan isian yang sama seperti yang digambar. Constraint basis data untuk pengajuan bersamaan (exclusion constraint) adalah penguatan di luar acuan dan dinilai di rubrik.

## Acceptance checks

- Rina mengajukan 17–19 Nov lalu 19–21 Nov: pengajuan kedua ditolak dengan pesan tumpang tindih, tidak ada baris atau event baru.
- 20–21 Nov setelah 17–19 Nov diterima (tidak beririsan). Hari pertama atau terakhir yang sama dihitung bertumpuk.
- Permintaan Rina yang `REJECTED` tidak menghalangi tanggal yang sama. Permintaan karyawan lain tidak dihitung.
- Validasi yang sudah ada (tanggal, 30 hari, alasan, peran) tetap berjalan dan pesannya tidak berubah.

## Snapshot

Simple-Cuti belum punya commit; isi pohon dikunci di `../snapshot.json` (tree SHA-256 `dbf59621101661253af83824726d6144d6427b24aa010e3ecf51c00f2a154740`). Hash before, after, dan acuan ada di `../manifest.json`. Acuan ditulis oleh satu penilai sebelum Mapper pernah dijalankan pada Simple-Cuti; simpan di luar input Mapper dan minta penilaian independen sebelum dipakai sebagai hasil akhir TA.
