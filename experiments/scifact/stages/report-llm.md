# Retrieval evaluation: scifact-train

100 judged queries, 5183 documents, 7709 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `dense` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | evrecall@5 | evrecall@10 | evrecall@20 | judged@10 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| dense | 0.9029 | 0.8877 | 0.9475 | 0.9650 | 0.9950 | 0.9122 | 0.9543 | 0.9750 | 0.1100 | [0.8506, 0.9450] | baseline | | | | 43ms | 61ms |
| dense+rewrite | 0.8900 | 0.8604 | 0.9450 | 0.9800 | 0.9850 | 0.9093 | 0.9579 | 0.9736 | 0.1110 | [0.8385, 0.9330] | -0.0129 | 0.319 | 1.000 | 5/8/87 | 3288ms | 5202ms |
| dense+multi-query3 | 0.8914 | 0.8683 | 0.9325 | 0.9700 | 0.9950 | 0.9122 | 0.9507 | 0.9900 | 0.1120 | [0.8365, 0.9342] | -0.0115 | 0.332 | 1.000 | 7/10/83 | 10537ms | 15701ms |
| dense+hyde | 0.8138 | 0.7823 | 0.8817 | 0.9167 | 0.9467 | 0.8480 | 0.8705 | 0.9213 | 0.1040 | [0.7490, 0.8721] | -0.0891 | <0.001 | 0.001 | 7/26/67 | 10616ms | 18400ms |
| convex | 0.9221 | 0.8999 | 0.9625 | 0.9900 | 0.9950 | 0.9308 | 0.9657 | 0.9900 | 0.1130 | [0.8817, 0.9561] | +0.0193 | 0.193 | 0.966 | 13/7/80 | 2ms | 3ms |
| convex+multi-query3 | 0.9047 | 0.8806 | 0.9425 | 0.9800 | 1.0000 | 0.9222 | 0.9621 | 0.9850 | 0.1130 | [0.8598, 0.9428] | +0.0019 | 0.922 | 1.000 | 9/12/79 | 9ms | 18ms |
| convex+hyde | 0.8868 | 0.8645 | 0.9242 | 0.9567 | 0.9867 | 0.8816 | 0.9384 | 0.9663 | 0.1080 | [0.8336, 0.9325] | -0.0161 | 0.400 | 1.000 | 10/14/76 | 63ms | 95ms |

Configs:

- `dense`: dense cand=50
- `dense+rewrite`: llm-rewrite -> dense cand=50
- `dense+multi-query3`: multi-query(n=3) -> dense cand=50
- `dense+hyde`: hyde -> dense cand=50
- `convex`: hybrid cand=50 convex(alpha=0.60)
- `convex+multi-query3`: multi-query(n=3) -> hybrid cand=50 convex(alpha=0.60)
- `convex+hyde`: hyde -> hybrid cand=50 convex(alpha=0.60)

## ndcg@10 by slice

| config | CONTRADICT (n=31) | SUPPORT (n=69) |
|---|---:|---:|
| dense | 0.9731 | 0.8713 |
| dense+rewrite | 0.9618 | 0.8577 |
| dense+multi-query3 | 0.9334 | 0.8725 |
| dense+hyde | 0.8760 | 0.7858 |
| convex | 0.9448 | 0.9119 |
| convex+multi-query3 | 0.9436 | 0.8873 |
| convex+hyde | 0.9317 | 0.8666 |
