# Retrieval evaluation: scifact-dev

188 judged queries, 5183 documents, 7709 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `convex-a0.6+bge@10` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | evrecall@5 | evrecall@10 | evrecall@20 | judged@10 | served_recall@6 | served_docs@6 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| convex-a0.6+bge@10 | 0.8751 | 0.8532 | 0.9272 | 0.9580 | 0.9750 | 0.9028 | 0.9437 | 0.9645 | 0.1122 | 0.9325 | 5.0053 | [0.8381, 0.9119] | baseline | | | | 4ms | 2309ms |

Latency is per query with the query embedding already cached, so configs are timed alike. Embedding a query costs p50 24ms, p95 32ms on top, for every config that uses dense retrieval.

> 2946 rerank scores came from the cache, so latency for reranked configs is understated. Delete the cache (or omit --rerank-cache) to time reranking.

Configs:

- `convex-a0.6+bge@10`: hybrid cand=50 convex(alpha=0.60) + bge@10

## ndcg@10 by slice

| config | CONTRADICT (n=64) | SUPPORT (n=124) |
|---|---:|---:|
| convex-a0.6+bge@10 | 0.8191 | 0.9041 |

## Abstention (112 unanswerable queries)

Can the top hit's score tell answerable from unanswerable queries? AUROC 0.5 = no signal, 1.0 = perfect. Declined = share of unanswerable queries below the threshold that still keeps 90% of answerable ones.

| config | AUROC | declined @ 90% kept | threshold |
|---|---:|---:|---:|
| convex-a0.6+bge@10 | 0.836 | 0.482 | 0.25 |

Fixed floor 0.346 (chosen on another split), applied unchanged here:

| config | answerable kept | unanswerable declined |
|---|---:|---:|
| convex-a0.6+bge@10 | 0.883 | 0.545 |

## Misses for best config `convex-a0.6+bge@10` (6 queries with ndcg@10 = 0)

- **1110** Suboptimal nutrition is not predictive of chronic disease
  - expected: 13770184 (Global, regional, and national comparative risk assessment of 79 behav…)
  - got #1: 8529693 (Maternal and child undernutrition: consequences for adult health and h…)
- **1221** The genomic aberrations found in matasteses are very similar to those found in the primary tumor.
  - expected: 19736671 (Evolution of metastasis revealed by mutational landscapes of chemicall…)
  - got #1: 4325398 (Pancreatic cancer genomes reveal aberrations in axon guidance pathway …)
- **239** Cellular aging closely links to an older appearance.
  - expected: 14079881 (Perceived age as clinically useful biomarker of ageing: cohort study.)
  - got #1: 3230557 (The Hallmarks of Aging)
- **431** FoxO3a activation in neuronal death is mediated by reactive oxygen species (ROS).
  - expected: 28937856 (Stress-dependent regulation of FOXO transcription factors by the SIRT1…)
  - got #1: 19922508 (Monitoring starvation-induced reactive oxygen species formation.)
- **475** Glycolysis is one of the primary glycometabolic pathways in cells.
  - expected: 18678095 (Vesicular Glycolysis Provides On-Board Energy for Fast Axonal Transpor…)
  - got #1: 20672596 (Metabolism of glucose, glutamine, long-chain fatty acids and ketone bo…)
- **619** Increased vessel density along with a reduction in fibrosis decreases the efficacy of chemotherapy treatments.
  - expected: 20888849 (Inhibition of Hedgehog signaling enhances delivery of chemotherapy in …)
  - got #1: 1171121 (Microvessel Density and Status of p53 Protein as Potential Prognostic …)
