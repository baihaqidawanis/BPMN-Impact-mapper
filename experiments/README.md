# Eksperimen: mulai di sini

- **Percobaan sekarang:** [Staff current v3](simple-erp/current-staff-v3/README.md). Lima pasangan before/after di atas baseline Simple-ERP terkini: tambah task, XOR, AND, gabungan, dan kontrol tanpa perubahan. Daftar run E3 ada di [EVALUATION-FREEZE.md](../docs/EVALUATION-FREEZE.md); `python -B experiments/tools/eval_v5.py check` memastikan setiap `before.bpmn` sama persis dengan file Simple-ERP.
- **Held-out lintas repository:** [Simple-Cuti](simple-cuti/README.md). Skip, redo, switch, tambah task, dan kontrol pada repository yang tidak pernah dipakai saat pengembangan; `python -B experiments/tools/eval_v5_cuti.py check` memeriksa input dan hash pohon repository.
- **Mapping before dan acuan kode:** [baseline traceability](simple-erp/baseline-traceability/README.md). Mulai dari adjustment submit untuk demo.
- **Script pendukung:** [tools](tools/README.md).
- **Eksperimen lama/regresi:** [history](history/README.md). Bukan pilihan input utama untuk percobaan baru.

Folder simple-erp hanya memuat dua paket utama. Simpan hasil run lokal di outputs dan data aplikasi di .data. Acuan evaluasi tidak diberikan ke retrieval atau AI sebagai contekan.
