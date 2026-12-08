# Held-out lintas repository: Simple-Cuti

Simple-Cuti (`C:\simple-cuti\Simple-Cuti`) adalah aplikasi cuti Go + Next.js dengan BPMN L0 sampai L3 di `docs/bpmn`. Repository ini tidak pernah dipakai saat sistem dikembangkan. Satu-satunya yang pernah dibaca sebelum freeze adalah README dan daftar file. Kasus dan acuannya ditulis setelah `freeze-eval-v5` dan sebelum Mapper pernah dijalankan di sini. Kode Mapper tidak diubah karena kasus ini.

| Folder | File Simple-Cuti | Perubahan | Pola (anotasi teori) |
|---|---|---|---|
| skip-approve-repeat | `level-3/l3-setujui-permintaan-cuti.bpmn` | Atasan yang sama menyetujui ulang: langsung ke join tanpa menyimpan | Skip (R1) |
| redo-overlap | `level-3/l3-ajukan-permintaan-cuti.bpmn` | Tanggal bertumpuk dengan cuti lain: kembali ke formulir | Redo (R2) |
| switch-late-start | `level-2/l2-permintaan-cuti.bpmn` | Tanggal mulai sudah lewat saat disetujui: masuk cabang penolakan | Switch (R3) |
| add-task-workdays | `level-3/l3-ajukan-permintaan-cuti.bpmn` | Lama cuti dihitung dalam hari kerja | Tidak ada (generik) |
| unchanged-control | `level-3/l3-ajukan-permintaan-cuti.bpmn` | Tidak ada | Tidak ada |

Setiap `before.bpmn` adalah salinan byte-identik file Simple-Cuti. `after.bpmn` dibuat oleh [build_simple_cuti_cases.py](../tools/build_simple_cuti_cases.py) dengan suntingan yang tercatat di sana, mengikuti gaya repository itu: bahasa bisnis, aturan di note atau dokumentasi flow, tanpa kode status atau ID jejak. Pembangun memeriksa setiap node punya shape, setiap flow punya edge ortogonal yang tidak menembus node lain, daftar incoming/outgoing cocok dengan flow, dan setiap node ada di tepat satu lane. `bpmn-check --research-convention` tidak menambah temuan (hanya info call activity L2 yang juga ada di file asli); audit konvensi hanya menandai flow τ gateway-ke-gateway, sama seperti fixture τ Simple-ERP.

NFC tidak dibuat. Simple-Cuti tidak punya pilihan yang ditetapkan sistem saat pengajuan lalu dibaca kembali saat peninjauan, sehingga kasus NFC harus mengarang skema dan aturan baru.

Simple-Cuti belum punya commit. `snapshot.json` mencatat SHA-256 setiap file yang dibaca Mapper beserta hash pohonnya, dan alat evaluasi menolak jalan bila pohonnya berubah.

## Deteksi (setara E1/E2)

`TestDetectionHeldOutSimpleCuti` ([detection_scores_test.go](../../internal/planning/detection_scores_test.go)) memakai anotasi di atas, yang ditetapkan sebelum detektor dijalankan. Hasil: skip, redo, dan switch masing-masing 1 TP, 0 FP, 0 FN; tidak ada detektor yang menyala pada add-task dan kontrol; diff melaporkan 4 dari 4 kasus acuan. Pasangan ini tidak masuk E1, jadi angka E1 tetap 25 pasangan.

## Run Mapper (setara E3)

```powershell
python -B experiments/tools/eval_v5_cuti.py check
python -B -u experiments/tools/eval_v5_cuti.py campaign >> .data/eval-v5-cuti-logs-campaign.txt 2>&1
python -B experiments/tools/eval_v5_cuti.py score
```

Build yang dipakai sama dengan E3 (`freeze-eval-v5`). Daftar run: tiga kasus τ dengan aturan pola on dan off untuk seed 42 (6 run), lalu add-task dan kontrol dengan aturan on untuk seed 42 (2 run). Semula 24 run; dipangkas Haqi pada 8 Desember 2026 sebelum run pertama karena blok ini hanya uji lintas repo yang dilaporkan deskriptif. Jalankan setelah kampanye E3 selesai, bukan bersamaan.

Acuan bersifat **sementara**, ditulis oleh satu penilai dari source. Simpan di luar input Mapper dan minta penilaian independen sebelum dipakai sebagai hasil akhir TA.
