# Paket aktif: Staff Inventory pada baseline Simple-ERP terkini

Paket ini menggantikan `current-staff-v2` untuk percobaan baru. Paket v2 tetap di tempatnya sebagai input run `freeze-eval-v3`; hasilnya tidak ditimpa.

Kelima `before.bpmn` adalah salinan byte-identik dari `docs/bpm-haqi/roles/staff/inventory/level-3/role-staff-l3-adj-submit.bpmn` di working tree Simple-ERP (hash di `manifest.json` dan `snapshot.json`). File itu berubah setelah v2 dibuat: setiap keluaran kini melewati XOR join eksplisit `result_merge` sebelum aktivitas respons, dan cabang gagal punya task respons sendiri (`Siapkan respons konflik (409)`). Akibatnya `before.bpmn` v2 tidak lagi sama dengan Simple-ERP.

Kebutuhan, ID node, dan acuan file sama dengan v2. Bedanya hanya pada cabang gagal yang baru: XOR baru → task respons bernama → `result_merge`, mengikuti konvensi baseline. Cabang yang langsung dari split ke join akan menjadi skip τ (aturan R1) pada kasus yang seharusnya lewat jalur generik, dan masukan kedua pada aktivitas respons melanggar konvensi join eksplisit.

| Folder | Kebutuhan baru | Perubahan utama |
|---|---|---|
| add-task | Alasan wajib sebelum submit adjustment | ADD_TASK / ReasonReview |
| add-xor | Alasan ada → lanjut; kosong → respons gagal | ADD_GATEWAY / ReasonDecision, task `MissingReasonResponse` |
| add-and | Validasi ulang warehouse dan semua produk aktif | ADD_GATEWAY / MasterChecksSplit, task `InactiveMasterResponse` |
| combined | Alasan wajib, persiapan referensi, AND pemeriksaan master dan keputusan hasil | ADD_GATEWAY / ReasonDecision |
| unchanged-control | Tidak ada perubahan | Tidak ada |

Acuan tetap **sementara, dari satu review source** (lihat `requirements.md` dan `source-review.json` tiap kasus), bukan ground truth independen. Kasus positif hanya memberi label satu anchor.

Bangun ulang ke folder baru dan verifikasi dari root repository:

```powershell
python -B experiments/tools/build_current_staff_v3.py --repo C:/Simple-ERP --output experiments/simple-erp/current-staff-v3
python -B experiments/tools/verify_current_staff_pack.py --repo C:/Simple-ERP --pack experiments/simple-erp/current-staff-v3
go run ./cmd/bpmn-check --path experiments/simple-erp/current-staff-v3 --research-convention
```

Verifier memeriksa baseline byte-identik, hash source, file acuan, kelengkapan diagram, kardinalitas split/join, garis ortogonal yang tidak menembus node lain, dan audit konvensi (0 temuan pada 10 file). Deteksi pola: tidak ada detektor yang menyala pada kelima pasangan.
