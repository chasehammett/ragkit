# Reranker comparison: SciFact, first 100 test queries, 20 candidates

Same queries, same index, same first stage. Only the cross-encoder differs.

## cross-encoder/ms-marco-MiniLM-L6-v2 (22M)

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | 95% CI | Δ vs base | p | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| dense | 0.7091 | 0.6791 | 0.7397 | 0.8230 | 0.8530 | [0.6281, 0.7822] | baseline | | | 52ms | 74ms |
| hybrid | 0.6903 | 0.6552 | 0.7207 | 0.8185 | 0.8730 | [0.6096, 0.7601] | -0.0188 | 0.276 | 11/16/73 | 58ms | 79ms |
| hybrid+rerank | 0.7260 | 0.6988 | 0.8018 | 0.8347 | 0.8730 | [0.6485, 0.7946] | +0.0169 | 0.531 | 18/14/68 | 2052ms | 2552ms |

## BAAI/bge-reranker-base (278M)

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | 95% CI | Δ vs base | p | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| dense | 0.7091 | 0.6791 | 0.7397 | 0.8230 | 0.8530 | [0.6281, 0.7822] | baseline | | | 52ms | 70ms |
| hybrid | 0.6903 | 0.6552 | 0.7207 | 0.8185 | 0.8730 | [0.6096, 0.7601] | -0.0188 | 0.276 | 11/16/73 | 51ms | 72ms |
| hybrid+rerank | 0.7364 | 0.7014 | 0.8078 | 0.8490 | 0.8730 | [0.6595, 0.8042] | +0.0273 | 0.267 | 17/15/68 | 14856ms | 21341ms |

bge-reranker-base vs hybrid (no rerank), paired randomization on ndcg@10: +0.0461, p=0.042, 22 wins / 9 losses.
Latency is CPU-only (2 vCPU, shared with the embedder); on a GPU expect tens of milliseconds.
