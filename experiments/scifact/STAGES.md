# Pipeline stages on SciFact (exploratory, training claims only)

Every pre-retrieval, post-retrieval, reranking and context-assembly stage,
measured on SciFact **training** claims (`--sample 300 --seed 7`; LLM stages
on `--sample 100`). The dev split was used once, for the pre-registered test
in [RESULTS.md](RESULTS.md), and is not touched here. These are exploratory
results: single comparisons, reported with their p-values, not a
pre-registered family. Full reports: [stages/report.md](stages/report.md),
[stages/report-llm.md](stages/report-llm.md). All numbers re-scored with
`devtools/score_runs.py` (ir_measures); max difference 5.6e-16.

Base = convex hybrid (alpha 0.6), nDCG@10 0.916. LLM = Qwen2.5-0.5B-Instruct (local, greedy).

## Pre-retrieval

| technique | base | with it | Δ | p |
|---|---:|---:|---:|---:|
| RM3 on BM25 (300) | 0.854 | 0.792 | -0.062 | <0.001 |
| RM3 on hybrid (300) | 0.916 | 0.906 | -0.010 | 0.07 |
| LLM rewrite on dense (100) | 0.903 | 0.890 | -0.013 | 0.32 |
| multi-query x3 on dense (100) | 0.903 | 0.891 | -0.012 | 0.33 |
| HyDE on dense (100) | 0.903 | 0.814 | -0.089 | <0.001 |
| HyDE on hybrid (100) | 0.922 | 0.887 | -0.035 | 0.03 |

SciFact queries are declarative claims already worded like abstract
sentences, so there is little question/document gap for these to close, and
their costs remain: HyDE drifted ("Integrated care..." became "Integrative
approaches..."), RM3 added generic feedback terms. Multi-query raised
evidence recall@20 (0.975 to 0.990) while lowering top-10 ranking. A larger
LLM was not tested.

## Post-retrieval (before reranking)

| filter | nDCG@10 | evidence recall@10 | Δ nDCG (Holm p) |
|---|---:|---:|---:|
| none | 0.916 | 0.972 | |
| per_doc max 1 | 0.916 | 0.806 | 0 (doc metrics deduplicate anyway) |
| MMR λ 0.9 | 0.894 | 0.954 | -0.023 (0.09) |
| MMR λ 0.7 | 0.876 | 0.884 | -0.040 (0.002) |
| MMR λ 0.5 | 0.824 | 0.681 | -0.092 (0.002) |

One relevant abstract per claim: diversity and per-document caps remove the
second chunk of the right paper. The per-doc damage is invisible to nDCG and
visible only in evidence recall.

## Reranking and abstention

| top score from | nDCG@10 | abstention AUROC | unanswerable declined at 90% answerable kept |
|---|---:|---:|---:|
| BM25 | 0.854 | 0.710 | 28% |
| convex hybrid | 0.916 | 0.704 | 38% |
| + MiniLM-L6 @10 | 0.906 | 0.828 | 51% |
| + bge-reranker-base @10 | 0.918 | 0.839 | 53% |

Abstention uses the 304 training claims whose cited abstracts the
annotators found contain no evidence. The cross-encoder barely changes
ranking but is a much better "anything relevant here?" detector, which is
what a post-rerank `min_score` floor relies on.

## Context assembly (top 10 chunks of the base)

| method | evidence in context | mean tokens |
|---|---:|---:|
| everything | 97.2% | 2221 |
| budget 1000 | 93.7% | 937 |
| budget 650 | 85.7% | 593 |
| budget 400 | 69.5% | 342 |
| budget 300 | 65.1% | 252 |
| budget 150 | 6.7% | 89 |
| compression, logit ≥ -4 (MiniLM) | 78.8% | 640 |
| compression, ≥ -2 | 69.5% | 416 |
| compression, ≥ 0 | 60.5% | 253 |
| compression, ≥ 2 | 48.6% | 142 |

At equal tokens, whole top-ranked passages deliver as much evidence as
sentence compression or more, down to about 250 tokens; below that, where no
whole passage fits, compression is the only option. `order: edges` changes
position, not content; its effect needs answer-level evaluation (not run).

## What this changes in ragkit's defaults

Nothing is turned on by default from these results. Every stage stays
opt-in per config file, and the measured cases where each one hurts are
documented in the course (docs/learn).
