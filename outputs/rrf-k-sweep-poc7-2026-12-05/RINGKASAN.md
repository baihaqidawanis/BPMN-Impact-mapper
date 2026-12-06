# Sensitivitas konstanta RRF k (7 kasus pola proses)

Benchmark retrieval pada 7 kasus beku (4 pengembangan, 3 tertahan) di Simple-ERP `c934497`, Top 10, 2 repetisi deterministik. Metrik adalah peringkat positif per perubahan berlabel. BM25 dan Semantic tidak memakai RRF, jadi nilainya sama di semua k; kolomnya disertakan sebagai pembanding. Fusion (BM25+Semantic) dan Hybrid (BM25 berkonteks+Semantic+konteks proses) memakai RRF.

Run k = 10, 40, dan 100 dihentikan: dua kali gagal karena memori laptop habis (worker embedding), dan k = 20, 60, 80 sudah menunjukkan pola yang stabil. Folder `k10`, `k40`, `k100` berisi hasil parsial yang tidak dipakai.


## MAP

| Set | k | BM25 | Semantic | Fusion | Hybrid |
|---|---:|---:|---:|---:|---:|
| Pengembangan (4) | 20 | 0,083 | 0,019 | 0,054 | 0,373 |
| Pengembangan (4) | 60 | 0,083 | 0,019 | 0,054 | 0,363 |
| Pengembangan (4) | 80 | 0,083 | 0,019 | 0,054 | 0,363 |
| Tertahan (3) | 20 | 0,000 | 0,000 | 0,000 | 0,270 |
| Tertahan (3) | 60 | 0,000 | 0,000 | 0,000 | 0,278 |
| Tertahan (3) | 80 | 0,000 | 0,000 | 0,000 | 0,278 |
| Semua (7) | 20 | 0,048 | 0,011 | 0,031 | 0,329 |
| Semua (7) | 60 | 0,048 | 0,011 | 0,031 | 0,326 |
| Semua (7) | 80 | 0,048 | 0,011 | 0,031 | 0,326 |

## MRR

| Set | k | BM25 | Semantic | Fusion | Hybrid |
|---|---:|---:|---:|---:|---:|
| Pengembangan (4) | 20 | 0,125 | 0,039 | 0,083 | 0,333 |
| Pengembangan (4) | 60 | 0,125 | 0,039 | 0,083 | 0,312 |
| Pengembangan (4) | 80 | 0,125 | 0,039 | 0,083 | 0,312 |
| Tertahan (3) | 20 | 0,000 | 0,000 | 0,000 | 0,306 |
| Tertahan (3) | 60 | 0,000 | 0,000 | 0,000 | 0,306 |
| Tertahan (3) | 80 | 0,000 | 0,000 | 0,000 | 0,306 |
| Semua (7) | 20 | 0,071 | 0,022 | 0,048 | 0,321 |
| Semua (7) | 60 | 0,071 | 0,022 | 0,048 | 0,310 |
| Semua (7) | 80 | 0,071 | 0,022 | 0,048 | 0,310 |

## Recall@5

| Set | k | BM25 | Semantic | Fusion | Hybrid |
|---|---:|---:|---:|---:|---:|
| Pengembangan (4) | 20 | 0,062 | 0,062 | 0,125 | 1,000 |
| Pengembangan (4) | 60 | 0,062 | 0,062 | 0,125 | 1,000 |
| Pengembangan (4) | 80 | 0,062 | 0,062 | 0,125 | 1,000 |
| Tertahan (3) | 20 | 0,000 | 0,000 | 0,000 | 0,611 |
| Tertahan (3) | 60 | 0,000 | 0,000 | 0,000 | 0,611 |
| Tertahan (3) | 80 | 0,000 | 0,000 | 0,000 | 0,611 |
| Semua (7) | 20 | 0,036 | 0,036 | 0,071 | 0,833 |
| Semua (7) | 60 | 0,036 | 0,036 | 0,071 | 0,833 |
| Semua (7) | 80 | 0,036 | 0,036 | 0,071 | 0,833 |

## Hybrid per kasus (MAP)

| Kasus | Set | k=20 | k=60 | k=80 |
|---|---|---:|---:|---:|
| skip | pengembangan | 0,325 | 0,325 | 0,325 |
| redo-pr-submit | pengembangan | 0,250 | 0,250 | 0,250 |
| switch | pengembangan | 0,417 | 0,417 | 0,417 |
| non-free-choice | pengembangan | 0,500 | 0,458 | 0,458 |
| redo-gr-create-holdout | tertahan | 0,083 | 0,083 | 0,083 |
| redo-adjustment-submit | tertahan | 0,333 | 0,333 | 0,333 |
| switch-ap-payment-holdout | tertahan | 0,393 | 0,417 | 0,417 |

## Mengapa k = 60

1. **Nilai bawaan RRF.** k = 60 adalah konstanta yang diusulkan pada makalah asli Reciprocal Rank Fusion dan menjadi nilai bawaan umum [RUJUKAN DIPERLUKAN: Cormack, Clarke, Büttcher 2009, cek ke paper asli]. Memakai nilai bawaan menghindari penyetelan parameter pada data uji.
2. **Tidak sensitif secara empiris.** Pada rentang k = 20–80, BM25, Semantic, dan Fusion identik. Hybrid hanya bergeser paling banyak 0,01 MAP rata-rata (pengembangan 0,373 → 0,363; tertahan 0,270 → 0,278), dan Recall@5 tidak berubah (1,00 pengembangan; 0,61 tertahan). Perbedaan muncul hanya pada dua kasus (NFC dan Switch pembayaran) dengan arah berlawanan.
3. **Tidak ada k yang lebih baik di kedua set.** k = 20 sedikit lebih baik di pengembangan, k = 60/80 sedikit lebih baik di tertahan. Memilih k dari data tertahan akan membocorkan data uji, jadi nilai bawaan dipertahankan.

Kesimpulan: hasil Hybrid tidak bergantung pada pemilihan k dalam rentang yang diuji, sehingga k = 60 dipakai di seluruh eksperimen.
