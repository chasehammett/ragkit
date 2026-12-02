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
| 1 | Safety corpus | done (67 docs) |
| 2 | Eval sets | done (Kestrel 200 validated; WixQA loader + fixed split) |
| 3 | Baseline | done (WixQA dev: convex hybrid 0.552 nDCG@10) |
| 4 | Ingestion | not started |
| 5 | Access control | not started |
| 6 | Injection defense | not started |
| 7 | Models | not started |
| 8 | Fine-tuning | not started |
| 9 | Answer evaluation | not started |
| 10 | Abstention | not started |
| 11 | Production | not started |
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
