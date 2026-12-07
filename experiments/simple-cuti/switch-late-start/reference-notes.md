# Acuan sementara: Switch ke penolakan bila tanggal mulai sudah lewat

**Perubahan BPMN.** Pada `l2-permintaan-cuti.bpmn`, cabang `Disetujui` dari `Cuti disetujui?` kini melewati `Periksa tanggal mulai cuti` dan gateway `Tanggal mulai sudah lewat?`. Cabang `Sudah lewat` masuk langsung ke join sebelum `Catat penolakan cuti`, yaitu cabang `Ditolak` dari keputusan atasan (yang kini melewati `Pakai catatan penolakan dari atasan`). Reduksi graf aktivitas menyisipkan switch τ di flow itu (R3). Acuan dinilai pada `ADD_GATEWAY / GW-LV-LATE`; perubahan BPMN pendukung tidak mendapat label sendiri.

| Target edit wajib | Bukti dari Simple-Cuti |
|---|---|
| `backend/internal/leave/application/service.go` · `Service.Review` | `Review` memanggil `domain.Decide` dengan keputusan dari route lalu menyimpan dengan `decision.Trace()` (`service.go:75–92`; `Trace` di `leave_request.go:147`). Pada keputusan setuju, bila tanggal mulai lebih awal dari tanggal keputusan (`s.Now()`), simpan sebagai `REJECTED` dengan catatan otomatis "Tanggal mulai cuti sudah lewat saat diputuskan." dan trace penolakan. Trace harus mengikuti hasil akhir, jadi file ini berubah walaupun pemeriksaan tanggal ditaruh di domain. |
| `backend/internal/leave/application/service_test.go` · tingkat file | Jam tes tetap 10 Nov 2026 dan input mulai 17 Nov (`service_test.go:13–19`), jadi tes approve yang ada tetap disetujui. Tambahkan regresi dengan tanggal mulai sebelum jam tes. Nama tes baru bebas. |

Constraint `status <> 'REJECTED' OR review_note <> ''` sudah dipenuhi catatan otomatis (`000001_leave_requests.up.sql:22`), jadi migrasi tidak perlu. Handler sudah mengembalikan permintaan hasil `Review` (`handler.go:73–84`), dan panel review memanggil `onDecided` dengan hasil itu (`leave-review-panel.tsx:52–58`). Pesan khusus di UI bahwa persetujuan berubah menjadi penolakan adalah penyempurnaan yang dinilai di rubrik.

## Acceptance checks

- Approve atas cuti yang mulai setelah tanggal keputusan atau tepat pada hari itu tetap `APPROVED` dengan trace setuju.
- Approve atas cuti yang mulai sebelum tanggal keputusan menghasilkan `REJECTED`, `review_note` berisi catatan otomatis, reviewer dan `decided_at` terisi, serta satu event dengan trace penolakan. Tidak ada event setuju.
- Reject manual tetap memakai catatan atasan dan tetap wajib catatan, termasuk untuk cuti yang tanggal mulainya sudah lewat.
- Guard peran, meninjau sendiri, dan status `SUBMITTED` tetap diperiksa lebih dulu. Konflik penyimpanan tetap diteruskan sebagai `ErrConflict`.

## Snapshot

Simple-Cuti belum punya commit; isi pohon dikunci di `../snapshot.json` (tree SHA-256 `dbf59621101661253af83824726d6144d6427b24aa010e3ecf51c00f2a154740`). Hash before, after, dan acuan ada di `../manifest.json`. Acuan ditulis oleh satu penilai sebelum Mapper pernah dijalankan pada Simple-Cuti; simpan di luar input Mapper dan minta penilaian independen sebelum dipakai sebagai hasil akhir TA.
