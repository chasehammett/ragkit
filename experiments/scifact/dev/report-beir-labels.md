# Retrieval evaluation: scifact

300 judged queries, 5183 documents, 7709 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `dense` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | judged@10 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| dense | 0.7176 | 0.6883 | 0.7638 | 0.8336 | 0.8737 | 0.0943 | [0.6726, 0.7584] | baseline | | | | 49ms | 69ms |
| convex-a0.6 | 0.7316 | 0.7031 | 0.7742 | 0.8419 | 0.9042 | 0.0950 | [0.6898, 0.7703] | +0.0140 | 0.114 | 0.227 | 38/34/228 | 3ms | 4ms |
| convex-a0.6+bge@10 | 0.7330 | 0.7037 | 0.7924 | 0.8419 | 0.9042 | 0.0950 | [0.6908, 0.7733] | +0.0154 | 0.220 | 0.227 | 50/45/205 | 5ms | 6918ms |

Configs:

- `dense`: dense cand=50
- `convex-a0.6`: hybrid cand=50 convex(alpha=0.60)
- `convex-a0.6+bge@10`: hybrid cand=50 convex(alpha=0.60) + bge@10
