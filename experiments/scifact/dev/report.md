# Retrieval evaluation: scifact-dev

188 judged queries, 5183 documents, 7709 chunks. Retrieval depth 50 chunks, deduped to documents. Significance: paired randomization test on ndcg@10 vs `dense` (10000 permutations); CI is a 95% bootstrap.

| config | ndcg@10 | mrr@10 | recall@5 | recall@10 | recall@20 | evrecall@5 | evrecall@10 | evrecall@20 | judged@10 | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| dense | 0.8712 | 0.8491 | 0.9035 | 0.9527 | 0.9750 | 0.8673 | 0.9331 | 0.9668 | 0.1117 | [0.8352, 0.9090] | baseline | | | | 47ms | 64ms |
| convex-a0.6 | 0.8849 | 0.8671 | 0.9210 | 0.9580 | 0.9750 | 0.8931 | 0.9437 | 0.9645 | 0.1122 | [0.8483, 0.9202] | +0.0138 | 0.187 | 0.375 | 18/15/155 | 2ms | 4ms |
| convex-a0.6+bge@10 | 0.8751 | 0.8532 | 0.9272 | 0.9580 | 0.9750 | 0.9028 | 0.9437 | 0.9645 | 0.1122 | [0.8381, 0.9119] | +0.0040 | 0.792 | 0.792 | 22/24/142 | 5876ms | 6908ms |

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

## Misses for best config `convex-a0.6` (6 queries with ndcg@10 = 0)

- **1110** Suboptimal nutrition is not predictive of chronic disease
  - expected: 13770184 (Global, regional, and national comparative risk assessment of 79 behav…)
  - got #1: 44624045 (Risk of hospitalization or death from ischemic heart disease among Bri…)
- **1221** The genomic aberrations found in matasteses are very similar to those found in the primary tumor.
  - expected: 19736671 (Evolution of metastasis revealed by mutational landscapes of chemicall…)
  - got #1: 21479575 (High prevalence of evolutionarily conserved and species-specific genom…)
- **239** Cellular aging closely links to an older appearance.
  - expected: 14079881 (Perceived age as clinically useful biomarker of ageing: cohort study.)
  - got #1: 3230557 (The Hallmarks of Aging)
- **431** FoxO3a activation in neuronal death is mediated by reactive oxygen species (ROS).
  - expected: 28937856 (Stress-dependent regulation of FOXO transcription factors by the SIRT1…)
  - got #1: 19922508 (Monitoring starvation-induced reactive oxygen species formation.)
- **475** Glycolysis is one of the primary glycometabolic pathways in cells.
  - expected: 18678095 (Vesicular Glycolysis Provides On-Board Energy for Fast Axonal Transpor…)
  - got #1: 195689757 (Targeting metabolic remodeling in glioblastoma multiforme.)
- **619** Increased vessel density along with a reduction in fibrosis decreases the efficacy of chemotherapy treatments.
  - expected: 20888849 (Inhibition of Hedgehog signaling enhances delivery of chemotherapy in …)
  - got #1: 1171121 (Microvessel Density and Status of p53 Protein as Potential Prognostic …)
