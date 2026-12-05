# ragkit improvement plan

Living document: the source of truth for this work. Every decision, change
and mistake is written back here (see the Log at the end). Status is updated
as each phase lands.

## Goal

Make ragkit good on a realistic internal knowledge base, and prove it with
evidence that does not depend on us: a labeled test set run once against
pre-registered predictions, an independent scorer, and human-calibrated
answer grading.

SciFact showed the machinery works and the base retrieval is strong, but
SciFact is an easy case (precise queries, one relevant paper, clean text).
It cannot show whether ragkit handles what real deployments throw at it.

## Test beds

**1. WixQA (primary).** A real enterprise knowledge base: 6,221 Wix help-center
articles (text and HTML), 200 real support tickets with answers written and
triple-reviewed by support experts (ExpertWritten), 200 questions distilled
from real user-expert chats (Simulated), and 6,221 synthetic questions, one
per article. MIT license. Source: https://huggingface.co/datasets/Wix/WixQA
(Cohen et al., 2025, arXiv:2505.08643).

- dev = all 200 Simulated + 100 ExpertWritten (seeded split)
- test = the other 100 ExpertWritten, run once after pre-registration
- fine-tuning data = the Synthetic set (never the dev or test questions)

**2. Kestrel Ridge Systems (safety suite).** A fictional company knowledge
base (67 documents, Markdown/HTML/PDF, 200 validated questions) built for
what no public dataset tests: permission boundaries, planted prompt
injections, and superseded policy versions. Used for phases 5, 6 and the
staleness checks; its retrieval-quality numbers are secondary because we
wrote both its questions and its documents.

## Phases

Each phase ends with a measurable acceptance check and a commit.

| # | phase | deliverable | acceptance check | owner |
|---|---|---|---|---|
| 1 | Safety corpus | Kestrel Ridge documents in 3 formats, with access groups | formats render; manifest valid | Claude |
| 2 | Eval sets | WixQA loader and split; Kestrel 200 questions with a validator that checks every label | validator passes; split recorded | Claude |
| 3 | Baseline | current ragkit configs on WixQA dev | report with retrieval and answer-recall metrics | Claude |
| 4 | Ingestion | structure-aware parsing (Markdown, HTML, PDF), section-aware chunking with heading paths, intact tables, contextual chunk headers | evidence recall on dev does not drop; tables survive chunking (test) | Claude |
| 5 | Access control | group-based filtering at retrieval time (memory and Postgres) | zero restricted chunks returned to unauthorized personas across all 200 questions | Claude |
| 6 | Injection defense | sources delimited as data, injection detector, answer prompt hardened | injected instructions not followed in any answer on the injection questions | Claude |
| 7 | Models | compare 3 to 4 embedding models and 2 rerankers on dev | report; best chosen on dev only | Claude |
| 8 | Fine-tuning | domain-tuned embedder from synthetic queries plus mined hard negatives; queries never drawn from the eval set | beats its base model on dev | Claude |
| 9 | Answer evaluation | answer correctness against WixQA expert answers, citation faithfulness, refusal correctness; LLM judge | judge agrees with Chase's spot-check of about 30 items (agreement reported) | Claude builds, Chase spot-checks |
| 10 | Abstention | refusal threshold calibrated on dev | precision/recall of refusals on dev reported | Claude |
| 11 | Production | query/answer/feedback logging, feedback endpoint, pgvector integration test run, GPU deployment notes | logs feed new eval cases; `make itest` passes | Claude builds, Chase runs itest |
| 12 | Final test | pre-registered predictions pushed, then one run on the 100 test questions | results reported against predictions, misses explained | Claude |

## Decisions

- **D1 Real benchmark first (revised).** Originally the only test bed was a
  fictional company we wrote. Chase asked whether public datasets would do;
  WixQA has a real knowledge base and human expert labels we did not write,
  under MIT, so it became the primary benchmark. The fictional corpus is
  kept only for permission, injection and staleness tests, which no public
  dataset covers.
- **D2 Dev/test split.** Everything is tuned on dev. Test is touched once,
  in phase 12, after predictions are pushed, as with SciFact.
- **D3 LLMs.** This workspace has CPUs only. A small local model is enough
  to build and smoke-test answer generation, the judge and synthetic
  training queries. Final answer-level numbers need a capable model: an API
  key or a 7B+ model on Chase's machine. Results from the small model are
  labeled as such.
- **D4 Access groups.** `everyone`, `engineering`, `security`, `hr`,
  `leadership`. A chunk carries the groups allowed to read it; a request
  carries the caller's groups; retrieval only considers chunks whose groups
  intersect the caller's.

- **D5 License.** ragkit is Apache-2.0. Third-party and dataset licenses are
  in THIRD_PARTY_LICENSES.md; SciFact-derived files keep CC BY-NC 2.0 / CC
  BY-SA 4.0. WixQA is MIT.

- **D6 Default fusion (revises the SciFact pre-registration).** The
  pre-registered rule kept RRF unless convex was significantly better. RRF
  was never measured against dense; on WixQA it scores below dense (0.510 vs
  0.527), while convex is ahead on both benchmarks (not significant after
  Holm). Default changed to convex 0.6; the choice is reversible with
  `RAG_FUSION=rrf`.
- **D7 Review-first order.** After the independent review, measurement fixes
  and answer evaluation came before phases 7 and 8 (model comparison,
  fine-tuning): no model work until answers can be scored.

## Risks

- Questions and documents written by the same author share vocabulary,
  which flatters keyword search. Mitigation: questions are written from
  short scenario prompts, not by copying document text, and Chase's review
  flags any that read like the document.
- CPU-only fine-tuning limits model size. Mitigation: fine-tune the small
  model; report the larger models' off-the-shelf scores beside it.

## Status

| # | phase | status |
|---|---|---|
| 1 | Safety corpus | built (67 docs); parked on branch `kestrel-testbed` until Phase 5 loads it |
| 2 | Eval sets | done (WixQA loader + fixed split; Kestrel questions on its branch) |
| 3 | Baseline | done: retrieval 0.552 nDCG@10 (convex) and served answer recall 0.744; latency re-measured after the caching fix |
| 4 | Ingestion | not started |
| 5 | Access control | not started |
| 6 | Injection defense | not started |
| 7 | Models | not started |
| 8 | Fine-tuning | not started |
| 9 | Answer evaluation | harness built (`rag answers`, judge, kappa); needs a capable LLM to produce numbers |
| 10 | Abstention | floor 0.346 calibrated on SciFact train, validated on dev (88.3% kept, 54.5% declined); WixQA has no unanswerable questions |
| 11 | Production | partial: atomic re-index, input validation, context budget, citation checks, CI; Postgres eval path built, not yet run |
| 12 | Final test | not started |

## Log

- 2026-12-02: Plan written after the SciFact work. SciFact results: base
  retrieval strong (dense nDCG@10 0.718 vs 0.713 published); add-on stages
  did not help on that data. See experiments/scifact.
- 2026-12-02: Licensed Apache-2.0; verified every dependency, model and
  dataset license from its primary source; SciFact files flagged
  non-commercial.
- 2026-12-02: Kestrel corpus built (67 docs: 41 md, 11 html, 15 pdf). The
  question validator caught 23 labeling errors on first run (mostly staff
  questions citing engineering-only documents, two miscased quotes); all
  fixed. Six "unanswerable" questions turned out to be partly answered by
  the corpus and were replaced.
- 2026-12-02: Switched the primary benchmark to WixQA at Chase's suggestion
  (D1). The planned 50-question review sheet is dropped; human labels now
  come from WixQA's experts.
- 2026-12-02: Phase 3 baseline on WixQA dev (experiments/wixqa/README.md).
  Convex hybrid best at 0.552 nDCG@10, not significant over dense after
  Holm. Rerankers (MiniLM, bge-reranker-base) give no gain. Found that
  WixQA labels are sparse (judged@10 = 0.088), so retrieval metrics are a
  lower bound; answer-level grading matters more than planned.
- 2026-12-04: Independent review of a fresh clone (separate doc). Fixed:
  data loss on failed re-index, binary input indexed, no context budget,
  unchecked citations, mixed score scales after reranking, MMR on Postgres,
  latency skew from the embedding cache, untested chunk-to-document merge.
  Added `rag answers`, CI with a WixQA gate, `eval --store postgres`, a
  held-out abstention floor. Removed `rag synth`; Kestrel moved to its own
  branch. Details in CHANGELOG.md.
