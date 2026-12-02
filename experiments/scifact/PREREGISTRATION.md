# Pre-registration: hybrid fusion and reranking on SciFact (dev)

Written and pushed **before** any dev-split query was run. The commit that
adds this file is the timestamp; the dev results land in a later commit.

## Data

Original AllenAI SciFact release (Wadden et al., EMNLP 2020), not the BEIR
conversion: `https://scifact.s3-us-west-2.amazonaws.com/release/latest/data.tar.gz`

| file | sha256 |
|---|---|
| data.tar.gz | 11c621288d41ac144d29b13b0f8503b3820b7d6e8b1f6ff24dff335c196d76be |
| data/corpus.jsonl | b8d6c89624cb2ed74dee8938effc4f5d8bd2086887880af8110d64be4ceade62 |
| data/claims_train.jsonl | f4c8fa82d8bd0653a9cc8d61a6ea48c25eacea64e90af5dbf390ebb1b74372f0 |
| data/claims_dev.jsonl | 86f0435d08fdb65d1aa41d1472684f57e6e71930626497bdf4d7a9ec1a632217 |

**Relevance comes from the annotators' evidence, not citations.** BEIR's
SciFact qrels are each claim's cited abstracts. In the dev split, 130 of
BEIR's 339 relevant pairs (38%) are abstracts the annotators found contain
no evidence, and 112 of 300 claims have no evidence-backed abstract at all.
Here an abstract is relevant only if it contains annotated rationale
sentences; cited abstracts without evidence are judged non-relevant; claims
with no evidence are excluded. Dev: 188 claims. Train: 505 claims, of
which a seeded sample of 300 (`--sample 300 --seed 7`) was used for tuning.

## Fixed setup

Embedder `BAAI/bge-small-en-v1.5` (bge query prefix), 200-word chunks with
30-word overlap and title prefix, exact in-memory search, 50 candidates per
first-stage retriever, 50 chunks per query deduplicated to abstracts.
Rerankers served by `devtools/modelserver` on CPU: `bge` =
`BAAI/bge-reranker-base`, `minilm` = `cross-encoder/ms-marco-MiniLM-L6-v2`.

## What tuning did (train only)

24 configurations, reports in [train/](train/):

- First stage (12 configs): dense, BM25, RRF k in {10, 60} with weights
  {1:1, 2:1, 1:2}, convex combination alpha in {0.3, 0.5, 0.6, 0.7, 0.8, 0.9}.
- Rerank (dense and convex-0.6 first stages × MiniLM at depth {10, 20, 30}
  and bge at depth {10, 20}).
- Selection rule: highest mean nDCG@10, ties to the cheaper config.
  Selected: `convex-a0.6+bge@10`.

Train observations that motivate the hypotheses: convex-0.6 fusion beat
dense by +0.023 nDCG@10 (raw p=0.007); adding bge@10 on top of it added
only +0.002; deeper reranking was worse at every depth for both rerankers.

## Locked dev configs

[dev-configs.json](dev-configs.json): `dense`, `convex-a0.6`, `convex-a0.6+bge@10`.
No other configuration will be run on dev before the results commit.

## Hypotheses and predictions (dev, nDCG@10, 188 claims)

Prediction intervals are train mean ± 1.96·sd/√188 from per-query train
scores. They cover dev sampling noise only, not a shift between splits, and
the selected config was the best of 24 on train, so its dev score should
land in the lower half of its interval (winner's curse).

| | hypothesis | train Δ | predicted dev Δ (95%) |
|---|---|---:|---|
| H1 | convex-a0.6 > dense | +0.0226 | [+0.002, +0.043] |
| H2 | convex-a0.6+bge@10 > dense | +0.0249 | [-0.004, +0.053] |
| H3 | convex-a0.6+bge@10 vs convex-a0.6: no meaningful difference | +0.0023 | [-0.018, +0.023] |

Predicted absolute dev nDCG@10 (sampling-only intervals): dense
[0.860, 0.927], convex-a0.6 [0.887, 0.945], convex-a0.6+bge@10 [0.889, 0.948].

## Analysis plan

1. `rag eval --format scifact --split dev --config-file dev-configs.json`
   (baseline `dense`). H1 and H2 are one family: paired randomization test,
   10,000 permutations, Holm-corrected, alpha 0.05.
2. H3: same runs from the score cache, `--baseline convex-a0.6`, reported
   as an effect size with its paired test; "no meaningful difference" holds
   if |Δ| < 0.01.
3. Secondary, labelled exploratory: evidence recall@5/@10, the
   SUPPORT/CONTRADICT slices, and the same configs on BEIR's cited-paper
   labels (`--format beir`) to show how much the label choice moves the
   numbers.
4. Every number is re-scored from the TREC run files with
   `devtools/score_runs.py` (ir_measures / pytrec_eval); any difference
   above 1e-6 invalidates the report.

## Decision rule (committed in advance)

- If H1 holds: ragkit's default hybrid becomes convex fusion, alpha 0.6.
- The reranker becomes a default only if H2 holds **and** H3's Δ is
  positive and at least 0.01. Otherwise it stays opt-in, because on CPU it
  adds seconds per query for no measured gain.
- Whatever the outcome, results are reported as they come out, including
  misses against these predictions.
