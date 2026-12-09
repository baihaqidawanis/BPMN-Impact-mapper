# Acuan switch-ap-match-rounding-holdout

Ditulis 9 Desember 2026, sebelum ada perubahan kode v10. Diagram asal: `docs/bpm-haqi/roles/supervisor/p2p/level-3/role-supervisor-l3-ap-match.bpmn` (Simple-ERP `c934497`), `before.bpmn` salinan byte; SHA-256 awal before `ee8875afe6178704`, after `725f0161eee98836`.

## Perubahan BPMN

Task `CheckRoundingDifference` dan gateway `RoundingDecision` pada cabang Mismatch; cabang "Ya" (`SwitchToMatched`) pindah ke cabang yang sudah ada `positive` (switch τ, aturan R3). Baris dengan quantity sama dan selisih harga satuan paling besar Rp1 dianggap cocok: invoice POSTED tanpa mismatch_reason.

## Acuan berkas

| Berkas | Aksi | Alasan |
|---|---|---|
| `backend/internal/finance/domain/finance.go` (`ExactMatch`) | MODIFY | `ExactMatch` (baris 52) menolak selisih harga sekecil apa pun (baris 62); toleransi Rp1 per harga satuan ditambahkan di aturan ini, quantity tetap harus sama. |
| `backend/internal/finance/domain/finance_test.go` | MODIFY | `TestPURINV002ExactMatchHasZeroTolerance` (baris 5) menuntut selisih harga 0,01 ditolak (baris 14); pernyataan itu berubah dan kasus selisih di atas Rp1 ditambahkan. |

## Bukan acuan

- `backend/internal/finance/adapter/postgres/store.go`: `MatchSupplierInvoice` memanggil `domain.ExactMatch` (baris 194); pemanggilan itu tetap berlaku bila aturannya berubah di domain.
- `backend/test/integration/finance_test.go`: kasus mismatch di sana memakai selisih quantity (9 terhadap 10), yang tetap MATCH_EXCEPTION.
- `frontend/features/finance/finance-workspace.tsx`: tidak ada tampilan baru.

Rancangan lain yang menambah fungsi domain baru lalu mengubah pemanggilan di store juga sah; edit store pada rancangan itu dihitung sebagai berkas di luar acuan.
