# Retrieval evaluation: scifact-train

300 judged queries, 5183 documents, 7709 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `convex` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | evrecall@5 | evrecall@10 | evrecall@20 | judged@10 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| lexical | 0.8535 | 0.8279 | 0.8881 | 0.9453 | 0.9647 | 0.8399 | 0.9218 | 0.9450 | 0.1057 | [0.8224, 0.8866] | -0.0626 | <0.001 | 0.002 | 11/53/236 | 0ms | 1ms |
| lexical+rm3 | 0.7919 | 0.7474 | 0.8667 | 0.9344 | 0.9547 | 0.8135 | 0.9013 | 0.9424 | 0.1053 | [0.7569, 0.8267] | -0.1241 | <0.001 | 0.002 | 15/92/193 | 1ms | 3ms |
| convex | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | baseline | | | | 48ms | 63ms |
| convex+rm3 | 0.9059 | 0.8787 | 0.9511 | 0.9883 | 0.9967 | 0.9416 | 0.9723 | 0.9894 | 0.1133 | [0.8829, 0.9284] | -0.0101 | 0.069 | 1.000 | 18/25/257 | 3ms | 5ms |
| convex\|per-doc1 | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.7832 | 0.8064 | 0.8097 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 3ms |
| convex\|mmr0.9 | 0.8935 | 0.8711 | 0.9425 | 0.9717 | 0.9917 | 0.9140 | 0.9535 | 0.9878 | 0.1100 | [0.8673, 0.9190] | -0.0225 | 0.006 | 0.091 | 23/41/236 | 2ms | 3ms |
| convex\|mmr0.7 | 0.8757 | 0.8579 | 0.9083 | 0.9539 | 0.9917 | 0.8047 | 0.8838 | 0.9871 | 0.1067 | [0.8457, 0.9047] | -0.0403 | <0.001 | 0.002 | 18/50/232 | 2ms | 4ms |
| convex\|mmr0.5 | 0.8243 | 0.8269 | 0.8361 | 0.8703 | 0.9917 | 0.6518 | 0.6811 | 0.9833 | 0.0930 | [0.7848, 0.8615] | -0.0917 | <0.001 | 0.002 | 12/62/226 | 2ms | 3ms |
| convex+minilm@10 | 0.9064 | 0.8806 | 0.9469 | 0.9867 | 0.9917 | 0.9357 | 0.9723 | 0.9878 | 0.1123 | [0.8818, 0.9297] | -0.0097 | 0.219 | 1.000 | 22/32/246 | 2ms | 4ms |
| convex+bge@10 | 0.9182 | 0.8953 | 0.9514 | 0.9867 | 0.9917 | 0.9358 | 0.9723 | 0.9878 | 0.1123 | [0.8951, 0.9415] | +0.0021 | 0.797 | 1.000 | 24/29/247 | 2ms | 3ms |
| ctx:full | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 4ms |
| ctx:budget300 | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 3ms |
| ctx:compress-4 | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 3ms |
| ctx:compress-2 | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 3ms |
| ctx:compress+0 | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 3ms |
| ctx:compress+2 | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 4ms |
| ctx:budget150 | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 3ms |
| ctx:budget400 | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 4ms |
| ctx:budget650 | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 4ms |
| ctx:budget1000 | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 4ms |
| ctx:compress-4+edges | 0.9160 | 0.8922 | 0.9600 | 0.9867 | 0.9917 | 0.9425 | 0.9723 | 0.9878 | 0.1123 | [0.8925, 0.9375] | +0.0000 | 1.000 | 1.000 | 0/0/300 | 2ms | 3ms |

Configs:

- `lexical`: lexical cand=50
- `lexical+rm3`: rm3(fb=10,terms=10,w=0.50) -> lexical cand=50
- `convex`: hybrid cand=50 convex(alpha=0.60)
- `convex+rm3`: rm3(fb=10,terms=10,w=0.50) -> hybrid cand=50 convex(alpha=0.60)
- `convex|per-doc1`: hybrid cand=50 convex(alpha=0.60) | per-doc(1)
- `convex|mmr0.9`: hybrid cand=50 convex(alpha=0.60) | mmr(lambda=0.90,k=10)
- `convex|mmr0.7`: hybrid cand=50 convex(alpha=0.60) | mmr(lambda=0.70,k=10)
- `convex|mmr0.5`: hybrid cand=50 convex(alpha=0.60) | mmr(lambda=0.50,k=10)
- `convex+minilm@10`: hybrid cand=50 convex(alpha=0.60) + minilm@10
- `convex+bge@10`: hybrid cand=50 convex(alpha=0.60) + bge@10
- `ctx:full`: hybrid cand=50 convex(alpha=0.60)
- `ctx:budget300`: hybrid cand=50 convex(alpha=0.60)
- `ctx:compress-4`: hybrid cand=50 convex(alpha=0.60)
- `ctx:compress-2`: hybrid cand=50 convex(alpha=0.60)
- `ctx:compress+0`: hybrid cand=50 convex(alpha=0.60)
- `ctx:compress+2`: hybrid cand=50 convex(alpha=0.60)
- `ctx:budget150`: hybrid cand=50 convex(alpha=0.60)
- `ctx:budget400`: hybrid cand=50 convex(alpha=0.60)
- `ctx:budget650`: hybrid cand=50 convex(alpha=0.60)
- `ctx:budget1000`: hybrid cand=50 convex(alpha=0.60)
- `ctx:compress-4+edges`: hybrid cand=50 convex(alpha=0.60)

## ndcg@10 by slice

| config | CONTRADICT (n=103) | SUPPORT (n=197) |
|---|---:|---:|
| lexical | 0.8637 | 0.8481 |
| lexical+rm3 | 0.7601 | 0.8085 |
| convex | 0.9238 | 0.9120 |
| convex+rm3 | 0.9186 | 0.8992 |
| convex\|per-doc1 | 0.9238 | 0.9120 |
| convex\|mmr0.9 | 0.9212 | 0.8791 |
| convex\|mmr0.7 | 0.9029 | 0.8615 |
| convex\|mmr0.5 | 0.8580 | 0.8067 |
| convex+minilm@10 | 0.9255 | 0.8963 |
| convex+bge@10 | 0.9157 | 0.9194 |
| ctx:full | 0.9238 | 0.9120 |
| ctx:budget300 | 0.9238 | 0.9120 |
| ctx:compress-4 | 0.9238 | 0.9120 |
| ctx:compress-2 | 0.9238 | 0.9120 |
| ctx:compress+0 | 0.9238 | 0.9120 |
| ctx:compress+2 | 0.9238 | 0.9120 |
| ctx:budget150 | 0.9238 | 0.9120 |
| ctx:budget400 | 0.9238 | 0.9120 |
| ctx:budget650 | 0.9238 | 0.9120 |
| ctx:budget1000 | 0.9238 | 0.9120 |
| ctx:compress-4+edges | 0.9238 | 0.9120 |

## Assembled context (top 10 chunks)

ctx_evrecall: share of annotated evidence sentences present in the text handed to the LLM.

| config | ctx_evrecall | mean tokens | evidence per 100 tokens |
|---|---:|---:|---:|
| ctx:full | 0.9723 | 2221 | 0.044 |
| ctx:budget300 | 0.6506 | 252 | 0.258 |
| ctx:compress-4 | 0.7878 | 640 | 0.123 |
| ctx:compress-2 | 0.6950 | 416 | 0.167 |
| ctx:compress+0 | 0.6045 | 253 | 0.238 |
| ctx:compress+2 | 0.4861 | 142 | 0.342 |
| ctx:budget150 | 0.0670 | 89 | 0.075 |
| ctx:budget400 | 0.6953 | 342 | 0.203 |
| ctx:budget650 | 0.8567 | 593 | 0.144 |
| ctx:budget1000 | 0.9372 | 937 | 0.100 |
| ctx:compress-4+edges | 0.7878 | 640 | 0.123 |

## Abstention (304 unanswerable queries)

Can the top hit's score tell answerable from unanswerable queries? AUROC 0.5 = no signal, 1.0 = perfect. Declined = share of unanswerable queries below the threshold that still keeps 90% of answerable ones.

| config | AUROC | declined @ 90% kept | threshold |
|---|---:|---:|---:|
| lexical | 0.710 | 0.276 | 18.1 |
| lexical+rm3 | 0.702 | 0.326 | 47.9 |
| convex | 0.704 | 0.382 | 0.864 |
| convex+rm3 | 0.719 | 0.365 | 0.8072 |
| convex\|per-doc1 | 0.704 | 0.382 | 0.864 |
| convex\|mmr0.9 | 0.703 | 0.398 | 0.7882 |
| convex\|mmr0.7 | 0.703 | 0.398 | 0.7882 |
| convex\|mmr0.5 | 0.703 | 0.398 | 0.7882 |
| convex+minilm@10 | 0.828 | 0.507 | 1.157 |
| convex+bge@10 | 0.839 | 0.526 | 0.346 |
| ctx:full | 0.704 | 0.382 | 0.864 |
| ctx:budget300 | 0.704 | 0.382 | 0.864 |
| ctx:compress-4 | 0.704 | 0.382 | 0.864 |
| ctx:compress-2 | 0.704 | 0.382 | 0.864 |
| ctx:compress+0 | 0.704 | 0.382 | 0.864 |
| ctx:compress+2 | 0.704 | 0.382 | 0.864 |
| ctx:budget150 | 0.704 | 0.382 | 0.864 |
| ctx:budget400 | 0.704 | 0.382 | 0.864 |
| ctx:budget650 | 0.704 | 0.382 | 0.864 |
| ctx:budget1000 | 0.704 | 0.382 | 0.864 |
| ctx:compress-4+edges | 0.704 | 0.382 | 0.864 |
