# Acuan sementara: Task baru menghitung hari kerja

**Perubahan BPMN.** Pada `l3-ajukan-permintaan-cuti.bpmn`, task `Hitung lama cuti dalam hari kerja` disisipkan antara formulir dan `Periksa pengaju dan isian`. Tidak ada τ dan tidak ada pola; kasus ini lewat jalur generik. Acuan dinilai pada `ADD_TASK / L3S-WORKDAYS`.

| Target edit wajib | Bukti dari Simple-Cuti |
|---|---|
| `backend/internal/leave/domain/leave_request.go` · `NewRequest` | Lama cuti dihitung sebagai selisih hari kalender ditambah satu (`leave_request.go:91`) lalu dibandingkan dengan `MaxDays` (`:92`). Ganti dengan jumlah hari Senin sampai Jumat dalam rentang, dan tolak rentang tanpa hari kerja dengan kesalahan domain baru. |
| `backend/internal/leave/adapter/http/handler.go` · `failures` | Kesalahan baru perlu pesan "Rentang tanggal tidak memuat hari kerja." di tabel `failures` (`handler.go:109–122`); tanpa itu jatuh ke 500. |
| `backend/internal/leave/domain/leave_request_test.go` · tingkat file | `TestNewRequestCountsDaysInclusive` (`leave_request_test.go:17`) menguji hitungan sekarang dan harus mengikuti aturan baru. |

Kolom `days` dan constraint `days BETWEEN 1 AND 30` tetap cocok, jadi migrasi tidak perlu. Service dan store meneruskan nilai dari domain apa adanya. Label "hari" di daftar frontend tetap benar; menyebut "hari kerja" adalah penyempurnaan yang dinilai di rubrik.

## Acceptance checks

- Senin–Jumat satu pekan menghasilkan 5 hari; Jumat–Senin menghasilkan 2 hari; satu hari kerja menghasilkan 1.
- Sabtu–Minggu ditolak dengan pesan rentang tanpa hari kerja, tanpa baris atau event baru.
- Batas 30 berlaku untuk hari kerja: rentang 6 pekan kalender dengan 30 hari kerja diterima, 31 hari kerja ditolak dengan pesan batas yang ada.
- Validasi tanggal terbalik, alasan, dan peran tidak berubah.

## Snapshot

Simple-Cuti belum punya commit; isi pohon dikunci di `../snapshot.json` (tree SHA-256 `dbf59621101661253af83824726d6144d6427b24aa010e3ecf51c00f2a154740`). Hash before, after, dan acuan ada di `../manifest.json`. Acuan ditulis oleh satu penilai sebelum Mapper pernah dijalankan pada Simple-Cuti; simpan di luar input Mapper dan minta penilaian independen sebelum dipakai sebagai hasil akhir TA.
