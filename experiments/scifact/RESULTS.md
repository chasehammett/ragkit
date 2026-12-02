# Results: SciFact dev, scored against the pre-registration

Pre-registration: [PREREGISTRATION.md](PREREGISTRATION.md), pushed in commit
`fe79f25` before any dev query ran. One locked dev run; H3 and the BEIR-label
comparison reuse that run's cached reranker scores (0 new reranker calls
for H3). Every number was re-scored from the TREC run files in
[dev/runs](dev/runs) with ir_measures; maximum difference from ragkit's
report: 4.4e-16.

## Outcomes (nDCG@10, 188 dev claims, evidence-based relevance)

| config | predicted | observed | in range? |
|---|---|---:|---|
| dense | [0.860, 0.927] | 0.8712 | yes |
| convex-a0.6 | [0.887, 0.945] | 0.8849 | no, 0.002 below |
| convex-a0.6+bge@10 | [0.889, 0.948] | 0.8751 | no, 0.014 below |

| | hypothesis | predicted Δ | observed Δ | test | verdict |
|---|---|---|---:|---|---|
| H1 | convex-a0.6 > dense | [+0.002, +0.043] | +0.0137 | p=0.187, Holm 0.375; 18 wins / 15 losses | not confirmed |
| H2 | convex-a0.6+bge@10 > dense | [-0.004, +0.053] | +0.0039 | p=0.792, Holm 0.792 | not confirmed |
| H3 | bge@10 adds no meaningful gain over convex-a0.6 (\|Δ\| < 0.01) | [-0.018, +0.023] | -0.0098 | p=0.384; 16 wins / 21 losses | holds |

**Decision rule outcome:** H1 did not hold, so the default hybrid fusion
stays RRF; convex fusion is available as an option. The reranker stays
opt-in: on this data it costs about 6 s per query on CPU and gains nothing.

## What was predicted wrong, and why

- Both tuned configs landed below their intervals. The intervals covered
  dev sampling noise only. Two things they left out both pushed the same
  direction: the selected config was the best of 24 on train (winner's
  curse), and dev is harder than train for every config, dense included
  (0.871 vs 0.893).
- The fusion gain shrank from +0.023 on train to +0.014 on dev. It sits
  inside the predicted Δ interval, but 188 claims cannot separate it from
  zero. Detecting a +0.014 effect at this per-query variance would take
  roughly 600 or more claims.

## Exploratory (not pre-registered as tests)

**Evidence recall** (share of annotated rationale sentences inside the top-k
chunks, i.e. what the LLM would be handed):

| config | evrecall@5 | evrecall@10 | evrecall@20 |
|---|---:|---:|---:|
| dense | 0.867 | 0.933 | 0.967 |
| convex-a0.6 | 0.893 | 0.944 | 0.965 |
| convex-a0.6+bge@10 | 0.903 | 0.944 | 0.965 |

The reranker puts evidence slightly higher in the first five chunks while
lowering nDCG@10, a reminder that document-level and passage-level metrics
can disagree.

**The label choice changes the conclusion.** The same configs scored with
BEIR's labels (every cited abstract relevant, 300 claims):

| config | evidence labels (188) | BEIR labels (300) |
|---|---:|---:|
| dense | 0.871 | 0.718 |
| convex-a0.6 | 0.885 | 0.732 |
| convex-a0.6+bge@10 | 0.875 | **0.733** |

Under BEIR's labels the reranked config ranks first; under the annotators'
evidence it ranks second. Absolute scores move by about 0.15 because
BEIR counts 112 claims whose cited abstracts contain no evidence.

**Slices:** CONTRADICT claims score lower than SUPPORT claims for every
config (dense 0.839 vs 0.888), and the reranker hurt CONTRADICT claims the
most (0.819). Claims stated against their evidence are harder to retrieve
for; this deserves its own test set before anyone tunes for it.
