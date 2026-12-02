# Retrieval evaluation: scifact-train

300 judged queries, 5183 documents, 7709 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `dense` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | evrecall@5 | evrecall@10 | evrecall@20 | judged@10 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| dense | 0.8933 | 0.8721 | 0.9425 | 0.9683 | 0.9883 | 0.9218 | 0.9613 | 0.9817 | 0.1100 | [0.8671, 0.9191] | baseline | | | | 58ms | 79ms |
| convex-a0.6 | 0.9159 | 0.8920 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8923, 0.9375] | +0.0226 | 0.007 | 0.076 | 39/24/237 | 2ms | 4ms |
| dense+minilm@10 | 0.9022 | 0.8812 | 0.9489 | 0.9683 | 0.9883 | 0.9397 | 0.9613 | 0.9817 | 0.1100 | [0.8768, 0.9273] | +0.0089 | 0.339 | 1.000 | 34/28/238 | 988ms | 1566ms |
| dense+minilm@20 | 0.9001 | 0.8778 | 0.9350 | 0.9683 | 0.9883 | 0.9249 | 0.9640 | 0.9817 | 0.1110 | [0.8732, 0.9257] | +0.0068 | 0.500 | 1.000 | 38/28/234 | 896ms | 1149ms |
| dense+minilm@30 | 0.9010 | 0.8781 | 0.9361 | 0.9739 | 0.9850 | 0.9235 | 0.9702 | 0.9850 | 0.1113 | [0.8745, 0.9261] | +0.0077 | 0.464 | 1.000 | 37/30/233 | 883ms | 1154ms |
| convex-a0.6+minilm@10 | 0.9063 | 0.8805 | 0.9469 | 0.9867 | 0.9917 | 0.9357 | 0.9723 | 0.9878 | 0.1123 | [0.8817, 0.9295] | +0.0130 | 0.194 | 1.000 | 38/28/234 | 4ms | 215ms |
| convex-a0.6+minilm@20 | 0.8989 | 0.8756 | 0.9367 | 0.9728 | 0.9917 | 0.9240 | 0.9668 | 0.9878 | 0.1110 | [0.8723, 0.9232] | +0.0056 | 0.603 | 1.000 | 36/29/235 | 147ms | 464ms |
| convex-a0.6+minilm@30 | 0.8949 | 0.8724 | 0.9367 | 0.9661 | 0.9933 | 0.9240 | 0.9602 | 0.9894 | 0.1103 | [0.8681, 0.9207] | +0.0016 | 0.884 | 1.000 | 34/32/234 | 315ms | 648ms |
| dense+bge@10 | 0.9124 | 0.8948 | 0.9542 | 0.9683 | 0.9883 | 0.9403 | 0.9613 | 0.9817 | 0.1100 | [0.8881, 0.9377] | +0.0192 | 0.046 | 0.411 | 36/26/238 | 6316ms | 7508ms |
| dense+bge@20 | 0.9063 | 0.8863 | 0.9408 | 0.9700 | 0.9883 | 0.9296 | 0.9634 | 0.9817 | 0.1110 | [0.8812, 0.9326] | +0.0130 | 0.211 | 1.000 | 38/30/232 | 6099ms | 7135ms |
| convex-a0.6+bge@10 | 0.9182 | 0.8953 | 0.9514 | 0.9867 | 0.9917 | 0.9358 | 0.9723 | 0.9878 | 0.1123 | [0.8951, 0.9415] | +0.0249 | 0.034 | 0.339 | 42/30/228 | 6ms | 1654ms |
| convex-a0.6+bge@20 | 0.9067 | 0.8861 | 0.9431 | 0.9706 | 0.9917 | 0.9263 | 0.9582 | 0.9878 | 0.1103 | [0.8809, 0.9318] | +0.0134 | 0.278 | 1.000 | 38/34/228 | 1547ms | 3783ms |

Configs:

- `dense`: dense cand=50
- `convex-a0.6`: hybrid cand=50 convex(alpha=0.60)
- `dense+minilm@10`: dense cand=50 + minilm@10
- `dense+minilm@20`: dense cand=50 + minilm@20
- `dense+minilm@30`: dense cand=50 + minilm@30
- `convex-a0.6+minilm@10`: hybrid cand=50 convex(alpha=0.60) + minilm@10
- `convex-a0.6+minilm@20`: hybrid cand=50 convex(alpha=0.60) + minilm@20
- `convex-a0.6+minilm@30`: hybrid cand=50 convex(alpha=0.60) + minilm@30
- `dense+bge@10`: dense cand=50 + bge@10
- `dense+bge@20`: dense cand=50 + bge@20
- `convex-a0.6+bge@10`: hybrid cand=50 convex(alpha=0.60) + bge@10
- `convex-a0.6+bge@20`: hybrid cand=50 convex(alpha=0.60) + bge@20

## ndcg@10 by slice

| config | CONTRADICT (n=103) | SUPPORT (n=197) |
|---|---:|---:|
| dense | 0.9228 | 0.8778 |
| convex-a0.6 | 0.9235 | 0.9119 |
| dense+minilm@10 | 0.9205 | 0.8926 |
| dense+minilm@20 | 0.9165 | 0.8915 |
| dense+minilm@30 | 0.9155 | 0.8934 |
| convex-a0.6+minilm@10 | 0.9255 | 0.8962 |
| convex-a0.6+minilm@20 | 0.9147 | 0.8906 |
| convex-a0.6+minilm@30 | 0.9111 | 0.8864 |
| dense+bge@10 | 0.9194 | 0.9088 |
| dense+bge@20 | 0.9051 | 0.9069 |
| convex-a0.6+bge@10 | 0.9157 | 0.9194 |
| convex-a0.6+bge@20 | 0.9039 | 0.9082 |
