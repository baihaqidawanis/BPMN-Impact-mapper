# Ground truth sementara NFC Level 2

Level 2 memberi label pada perubahan nama tahap Submit (`role_staff_l2_pr_stage1`) dan Review (`role_staff_l2_pr_stage2`). Tahap Submit menyimpan jalur. Tahap Review membaca jalur yang sama untuk menentukan siapa yang berwenang. Perubahan tipe aktivitas dan lane menjelaskan representasi tahap Review di diagram. Label tersebut tidak menambah target edit terpisah.

Kedua tahap memakai dua file yang sama dengan Level 3. `Store.TransitionRequest` memiliki cabang submit dan review, sedangkan `operations_test.go` menjadi lokasi tes lintas dua request. Gunakan [bukti source dan acceptance checks NFC](../non-free-choice/reference-notes.md) yang sama. Hitung hasil per tahap dan gunakan path unik ketika menghitung metrik gabungan.

- Before SHA-256 `0cf9a5ab6fc2872d7b7bc27c4dc7ed767f15e63783c2c1819cb6869825987cb6`.
- After SHA-256 `0cdbec5c5a3479fdcbc7f32bb9a832954e26ab2cf37ac3baeca1d9608e12a3f0`.
- Uji dengan satu pasangan BPMN Level 2 dan snapshot Simple-ERP yang sama seperti Level 3. Evaluasi ini menguji pemetaan dari diagram induk. Analyzer tidak otomatis memuat diagram anak.
