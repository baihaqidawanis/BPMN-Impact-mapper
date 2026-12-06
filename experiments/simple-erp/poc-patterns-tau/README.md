# Varian invisible task (τ) untuk pola prime

Folder ini berisi varian dari [poc-patterns](../poc-patterns/README.md) dengan perilaku bisnis yang sama, tetapi langkah perutean yang tidak tampak digambar tanpa task bernama. Pada reduksi graf aktivitas Sungkono dkk., invisible prime task tidak digambar di BPMN. Task itu disisipkan ketika cabang XOR langsung menuju join (skip), ketika flow kembali ke pendahulu (redo), atau ketika cabang pindah ke cabang lain (switch). Fixture bertask-nama di `poc-patterns` menggambar langkah tersebut sebagai serviceTask atau userTask bernama, sehingga reduksi tidak menemukan τ. Rujukan ini diambil dari ringkasan di `C:\TA-BPMN-Planning-1\docs\design.md` §5.2 dan harus dicek ke paper aslinya sebelum dikutip di buku.

| Kasus | Yang diubah dari fixture bertask-nama | Bentuk τ | Acuan |
|---|---|---|---|
| [switch](switch/after.bpmn) | `PrepareInactiveReason` dihapus; `SwitchToRejection` langsung ke `RejectionJoin` | panah gateway → gateway lintas cabang (approve → penolakan) | sama: `ApprovalProductDecision` → `store.go`, `operations_test.go` |
| [skip-l2](skip-l2/after.bpmn) | Before = BPMN Level 2 adjustment Simple-ERP yang disederhanakan: empat tahap dan `calledElement`-nya sama; yang dipertahankan hanya keputusan yang dibutuhkan skip (`Adjustment SUBMITTED?`, `Hasil review?`). Pengecekan "tahap berhasil?" generator (`DRAFT?`, `COMPLETED?`) dan enam task identik "Siapkan hasil cabang" dilebur menjadi satu XOR join dan satu task hasil; After menambah `SkipReviewAndPost` dari gateway `Adjustment SUBMITTED?` langsung ke merge akhir | panah gateway → gateway yang melewati tahap Review dan Post | `MODIFY_SEQUENCE_FLOW / SkipReviewAndPost` → inventory `store.go`, `operations_test.go` |
| [redo-pr-submit](redo-pr-submit/after.bpmn) | `RefreshDraftPR` dihapus; `RetryStalePR` kembali langsung ke `Kirim PR untuk review` | panah balik dari gateway ke pendahulu | `MODIFY_SEQUENCE_FLOW / RetryStalePR` → `purchase-request-panel.tsx` |

Perilaku yang sebelumnya tertulis di dokumentasi task yang dihapus dipindah ke dokumentasi sequence flow. Before tidak berubah. Skip dibuat di Level 2, bukan Level 3. Pada fixture Level 3, `CloseWithoutAdjustment` menyimpan `NO_ADJUSTMENT` sehingga merupakan aktivitas nyata. Pada Level 2, yang dilewati adalah tahap Review dan Post, dan perubahan status menjadi bagian dari tahap Submit yang sudah ada. Di level inilah pengguna bisnis menggambar "lewati approval".

Bangun ulang dan validasi dari root repository:

```powershell
python -B experiments/tools/build_tau_variants.py
go run ./cmd/bpmn-check --path experiments/simple-erp/poc-patterns-tau --research-convention
```

Analisis BM25 awal: pada Redo τ, `purchase-request-panel.tsx` tidak masuk lima kandidat teratas untuk `RetryStalePR`. Pada Skip τ, kandidat teratas untuk `SkipReviewAndPost` adalah file dashboard frontend, sedangkan `Store.TransitionAdjustment` baru muncul di unit gateway `Adjustment SUBMITTED?`. Hasil Hybrid dan Fast planning belum dijalankan.

Tata letak: panah τ Switch dan Redo dirutekan lewat jalur kosong agar tidak menembus task. Skip L2 digambar ulang oleh generator dengan tata letak bersih; join hasil menerima empat panah (Post selesai, submit gagal, review ditolak atau gagal, dan τ). Cek visual memakai render bpmn-js headless.
