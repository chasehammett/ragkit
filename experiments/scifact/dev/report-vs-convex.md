# Retrieval evaluation: scifact-dev

188 judged queries, 5183 documents, 7709 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `convex-a0.6` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | evrecall@5 | evrecall@10 | evrecall@20 | judged@10 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| dense | 0.8712 | 0.8491 | 0.9035 | 0.9527 | 0.9750 | 0.8673 | 0.9331 | 0.9668 | 0.1117 | [0.8352, 0.9090] | -0.0138 | 0.187 | 0.375 | 15/18/155 | 53ms | 69ms |
| convex-a0.6 | 0.8849 | 0.8671 | 0.9210 | 0.9580 | 0.9750 | 0.8931 | 0.9437 | 0.9645 | 0.1122 | [0.8483, 0.9202] | baseline | | | | 3ms | 4ms |
| convex-a0.6+bge@10 | 0.8751 | 0.8532 | 0.9272 | 0.9580 | 0.9750 | 0.9028 | 0.9437 | 0.9645 | 0.1122 | [0.8381, 0.9119] | -0.0098 | 0.384 | 0.384 | 16/21/151 | 3ms | 4ms |

Configs:

- `dense`: dense cand=50
- `convex-a0.6`: hybrid cand=50 convex(alpha=0.60)
- `convex-a0.6+bge@10`: hybrid cand=50 convex(alpha=0.60) + bge@10

## ndcg@10 by slice

| config | CONTRADICT (n=64) | SUPPORT (n=124) |
|---|---:|---:|
| dense | 0.8386 | 0.8880 |
| convex-a0.6 | 0.8450 | 0.9055 |
| convex-a0.6+bge@10 | 0.8191 | 0.9041 |
