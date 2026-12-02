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

## The test bed: a fictional company

**Kestrel Ridge Systems** (fictional; any resemblance to a real company is
accidental) builds **Beacon**, a field-service scheduling platform sold to
utilities and government agencies. Its internal knowledge base is the
corpus. It is designed to contain every condition SciFact lacked:

| condition | how the corpus produces it |
|---|---|
| vague, chatty questions | questions written the way employees actually ask |
| exact identifiers | error codes (BCN-xxxx), ticket IDs, config keys, part numbers |
| near-duplicate documents | three versions of the same policies; only the newest is correct |
| answers that span documents | multi-hop questions needing two documents |
| structure that parsing can break | headings, tables, numbered procedures, PDFs, HTML |
| permission boundaries | documents restricted to engineering, security, HR or leadership |
| hostile content | documents with planted prompt-injection text |
| questions with no answer | about 20% of questions are not answered anywhere |

Target: about 90 documents (Markdown, HTML and PDF) and 200 questions.

## Phases

Each phase ends with a measurable acceptance check and a commit.

| # | phase | deliverable | acceptance check | owner |
|---|---|---|---|---|
| 1 | Corpus | ~90 Kestrel Ridge documents in 3 formats, with access groups | every question type above has supporting documents; formats render | Claude |
| 2 | Eval set | 200 questions, typed, with graded relevance, evidence quotes, reference answers, persona groups; split 100 dev / 100 test | coverage table meets targets; Chase reviews 50 in a sheet and corrections are applied | Claude drafts, Chase reviews |
| 3 | Baseline | current ragkit configs on dev | report with retrieval, evidence and abstention metrics | Claude |
| 4 | Ingestion | structure-aware parsing (Markdown, HTML, PDF), section-aware chunking with heading paths, intact tables, contextual chunk headers | evidence recall on dev does not drop; tables survive chunking (test) | Claude |
| 5 | Access control | group-based filtering at retrieval time (memory and Postgres) | zero restricted chunks returned to unauthorized personas across all 200 questions | Claude |
| 6 | Injection defense | sources delimited as data, injection detector, answer prompt hardened | injected instructions not followed in any answer on the injection questions | Claude |
| 7 | Models | compare 3 to 4 embedding models and 2 rerankers on dev | report; best chosen on dev only | Claude |
| 8 | Fine-tuning | domain-tuned embedder from synthetic queries plus mined hard negatives; queries never drawn from the eval set | beats its base model on dev | Claude |
| 9 | Answer evaluation | answer correctness, citation faithfulness, refusal correctness; LLM judge | judge agrees with Chase's labels on 50 items (Cohen's kappa reported) | Claude builds, Chase labels 50 |
| 10 | Abstention | refusal threshold calibrated on dev | precision/recall of refusals on dev reported | Claude |
| 11 | Production | query/answer/feedback logging, feedback endpoint, pgvector integration test run, GPU deployment notes | logs feed new eval cases; `make itest` passes | Claude builds, Chase runs itest |
| 12 | Final test | pre-registered predictions pushed, then one run on the 100 test questions | results reported against predictions, misses explained | Claude |

## Decisions

- **D1 Fictional corpus.** No real corpus was named, so the test bed is a
  fictional company. Its value is that every hard condition is present on
  purpose and labeled; its limit is that we wrote both the questions and
  the documents, so it can be easier than real traffic. Phase 11's logging
  exists to replace it with real queries over time.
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
| 1 | Corpus | in progress |
| 2 | Eval set | not started |
| 3 | Baseline | not started |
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
