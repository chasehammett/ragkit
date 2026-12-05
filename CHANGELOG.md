# Changelog

Everything that changed in ragkit, every bug we found, and every result
that changed a decision, with the reason. Newest first. Fixes name what
was wrong, why it mattered, and what changed. Experiment details live in
`experiments/*/README.md` and `docs/PLAN.md`; this file is the index.

## 2026-12-04: independent review findings, all fixed or measured

An adversarial review of a fresh clone (commit `d5e71fc`) ran the tests,
deliberately broke the code 24 ways, probed error paths with the real
binary, and scanned all of git history. Everything below came from that
review. The review itself is a separate doc.

### Fixed: bugs
- **A failed re-upload deleted the document.** `Index` deleted a document's
  chunks before embedding the new version, so any embedder outage during a
  re-index lost the document (reproduced: search went from `[keys.md#0]` to
  `[]`; on Postgres the delete was committed, so the loss was permanent).
  Stores now have `ReplaceDocuments`, which swaps a document's chunks
  atomically (one transaction on Postgres, one lock in memory), and
  `Index` embeds first. Re-running the same probe now keeps the old
  version. Indexing also streams batch by batch instead of chunking the
  whole corpus into memory first (a 58 MB file had peaked at 383 MB).
- **Binary files were indexed as text.** 4 KB of random bytes saved as
  `.md` came back as search hit #2. `core.CheckText` rejects NUL bytes,
  invalid UTF-8, and text that is more than 5% control or replacement
  characters: directory ingest skips such files and names them, JSONL
  ingest fails with the line number, and the upload API returns 400.
- **The answer context had no budget.** `ask` sent every retrieved chunk,
  up to `k` = 100 (about 27k tokens), with no check against the LLM's
  context. Default budget is now 4,000 tokens (`RAG_CONTEXT_TOKENS`).
- **Citations were never checked.** Answers now report `citations`,
  `invalid_citations` (numbers with no such source) and `uncited`; the CLI
  warns on both.
- **A post-rerank score floor compared two scales.** Candidates below the
  rerank depth kept first-stage scores (RRF ~0.03, convex 0 to 1) while the
  head had reranker logits, so unreranked chunks could pass a floor on
  their old scores. They now sit just below the lowest reranked score.
- **MMR could not work on Postgres.** Its searches never returned
  embeddings, so MMR would fail with "chunk has no embedding" (found by
  reading the code). Postgres hits now carry embeddings.
- **An index built with the test-only hashing embedder could be reused with
  a real model**, because the fingerprint recorded the model name instead
  of the embedder actually used. Fixed; found while adding CI.
- **The out-of-the-box default was not the measured best.** It was hybrid
  RRF, which scored 0.510 nDCG@10 on WixQA dev, below plain dense (0.527).
  Default is now convex fusion at alpha 0.6 (0.552 WixQA, 0.885 SciFact),
  set by `RAG_FUSION` / `RAG_ALPHA`. Neither gain over dense is significant
  after Holm correction. This replaces the SciFact pre-registration's
  "keep RRF" decision, which predates any measurement of RRF against dense.

### Fixed: measurement
- **The latency column was wrong for comparing configs.** The eval caches
  query embeddings, so the first config to embed paid for it and every
  later one got cache hits. Dense showed 98 ms against hybrid's 10 ms,
  though hybrid does strictly more work. Queries are now embedded once
  before any config runs: dense measures 3 ms, convex 11 ms, plus 17 ms
  (p50) to embed the query, reported on its own line. Reports also flag
  rerank cache hits, since a warm cache makes reranking look free.
- **Reranker latency, timed cold, one query at a time:** MiniLM p50 657 ms;
  bge-reranker-base p50 5.2 s, p95 19.4 s on a 2-core CPU. The earlier
  2.6 s and 17.9 s figures had four queries competing for two cores.
- **The eval measured documents, but the LLM receives chunks.** New
  `served_recall@6` scores the 6 chunks `/ask` sends exactly as sent:
  convex delivers a labeled article for 66.4% against dense's 62.8%, and
  the bge reranker lowers it to 62.2%. `served_docs@6` shows the 6 chunks
  come from about 4.7 distinct articles.
- **The chunk-to-document merge in the eval was untested.** Breaking it
  left every test green, and since `Score` does not deduplicate, a
  multi-chunk document would count several times. A regression test now
  fails on that exact mutation.

### Added
- **Answer-level evaluation (`rag answers`).** No-LLM metrics:
  `ans_ctx_recall` (expert-answer terms present in the context), `ans_f1`
  against the expert answer, `cite_valid`, `cited`, `cite_relevant`,
  `refused`. With `RAG_JUDGE_URL`, an LLM judge adds correctness and
  faithfulness, and `--agreement review.jsonl` reports Cohen's kappa
  against human labels before the judge is trusted. The retrieval eval also
  reports `served_ansrecall@6`: about 74% of expert-answer terms reach the
  model for every dense-based config, 70% for BM25.
- **CI** (`.github/workflows/ci.yml`): vet, race tests, staticcheck,
  govulncheck, and a WixQA regression gate. BM25 on WixQA dev needs no model
  and is deterministic, so every push is compared against the committed
  score (`rag eval --expect experiments/wixqa/ci-expect.json`).
- **`rag eval --store postgres`** scores the deployed path (pgvector HNSW +
  `ts_rank_cd`) instead of the exact in-memory store with BM25. Not yet
  run: Postgres is unavailable in this environment. Run
  `make up && make wixqa-postgres`.
- **Abstention floor, validated on held-out data.** The README's `min_score`
  0.35 was the training-split threshold (0.346) keeping 90% of answerable
  SciFact claims for convex + bge rerank, but it was never documented or
  tested out of sample. `--abstain-floor` applies a fixed floor: on SciFact
  dev, 0.346 keeps 88.3% of answerable claims and declines 54.5% of
  unanswerable ones (AUROC 0.836 dev vs 0.839 train). The SciFact dev
  nDCG@10 for that config reproduced exactly (0.8751).

- **Chunk size, measured for the first time** (WixQA dev, paired test
  against the 200-word default). 150 words: convex nDCG@10 0.526, worse
  (p = 0.010). 300 words: 0.561, not significantly better (p = 0.40); it
  carries more of the expert answer (0.776 vs 0.744, p < 0.001), but only
  by sending about 50% more text. Default stays 200.
- **Answer-eval smoke run** with Qwen2.5-0.5B (the only LLM available here):
  the pipeline works end to end; the model cited sources in only 5 of 10
  answers, which the new `uncited` check catches. Not a quality result.

- **BM25's b parameter may be wrong for WixQA.** While checking that the CI
  gate fails on regressions, b = 0.75 scored 0.3396 against 0.3241 for the
  BEIR/Anserini default b = 0.4 (help articles are longer than abstracts).
  Not adopted: found on dev by accident, not tuned or tested. The gate
  itself was verified: removing IDF drops BM25 to 0.2229 and fails CI.

### Removed
- **`rag synth`.** WixQA ships 6,221 synthetic questions with human-written
  answers, and synth's single-positive labels were weaker.
- **The Kestrel Ridge test bed** moved to the `kestrel-testbed` branch. No
  code loaded its 67 documents or 200 questions, and its HTML and PDF files
  could not be ingested; it returns when access control (plan Phase 5) is
  built.

### Corrected
- The chunk package called itself "structure-aware"; it splits on
  separators. Its comment also said a word is about 0.75 tokens; measured
  on WixQA, 200-word chunks are median 212 bge tokens, and 10 of 17,279
  exceed the 512-token limit.

## 2026-12-02 (evening): ready to run from a fresh clone

### Fixed
- **Docker stack would not run well on Apple Silicon.** `docker-compose.yml`
  pinned `text-embeddings-inference:cpu-1.9`, which is an x86-only image; on
  an M-series Mac it runs under emulation (slow) or fails. TEI publishes a
  separate `cpu-arm64-1.9` image (verified on ghcr.io). The tag is now
  `${TEI_TAG}`, and `make up` sets it from `uname -m`.
- **Dev model server ignored the Mac GPU.** It hardcoded `device="cpu"`, so
  embedding WixQA's 17,279 chunks took about 20 minutes. It now picks CUDA,
  then Apple `mps`, then CPU (`DEVICE=cpu` forces CPU for exact
  reproduction of committed numbers).
- **`make setup` would have failed on a stock Mac Python.** PyTorch 2.15
  requires Python 3.11+ and ships Mac wheels only for Apple Silicon on
  macOS 14+ (checked on PyPI). `make setup` now checks the version first
  and says how to fix it; the README states both requirements.
- **No pinned Python dependencies.** The model server had only a pip line
  in a docstring. Added `devtools/modelserver/requirements.txt` with the
  exact versions the benchmarks ran on, and `make setup` to build the venv.

### Added
- `make help`, `make setup`, `make devserver-bge`, `make wixqa-data`,
  `make wixqa-quick` (30-question smoke test), `make wixqa` (full
  baseline), `make up` / `make down`, `make check` (build, vet, tests).
- README "Run it on your computer" section: clone to first result with no
  Docker, database or API key.
- This changelog.

### Verified
- Fresh `git clone` into an empty directory, following only the README:
  `make check` passes; the pinned Python requirements resolve (70
  packages, no conflicts); `make setup` with a Python 3.9 stops with the
  fix-it message; `make wixqa-data` downloads and validates WixQA;
  `make wixqa-quick` runs end to end. Its dense and BM25 rankings and
  scores are identical to the committed baseline on all 30 sampled
  questions (CPU), so the committed numbers reproduce.

## 2026-12-02: WixQA becomes the primary benchmark (Phase 3 baseline)

### Added
- `internal/eval/wixqa.go`: loader for WixQA (Cohen et al., 2025, MIT).
  Fixed seeded split: dev = 200 Simulated + 100 ExpertWritten; test = the
  other 100 ExpertWritten, untouched until the final pre-registered run.
  Rejects any question that cites an article missing from the knowledge
  base. Tests cover split disjointness, split stability and bad labels.
- `devtools/get_wixqa.py`: download plus an integrity check (0 missing
  article ids across all 6,621 questions).
- `experiments/wixqa/`: baseline grid, report, TREC runs, results write-up,
  data license note.

### Discovered
- Dense retrieval beats BM25 by +0.20 nDCG@10 (0.527 vs 0.324). Customers
  phrase tickets in their own words, not article vocabulary.
- Convex hybrid (alpha 0.6) is best at 0.552, but not significant over
  dense after Holm correction (p = 0.076).
- Neither reranker helps (MiniLM +0.008, bge-reranker-base +0.009, both
  p > 0.5). bge-reranker-base costs 18 s per query on a 2-core CPU.
- **WixQA labels are sparse**: about 1.2 cited articles per question and
  judged@10 = 0.088. Many "misses" return a sibling article that plausibly
  answers the question, so retrieval scores are a lower bound. This raised
  the priority of answer-level grading (Phase 9).
- The WixQA paper reports no nDCG or recall, so absolute numbers cannot be
  matched. Its two directional findings reproduce: dense beats BM25, and
  Simulated is harder than ExpertWritten.

### Changed
- **Decision D1 revised.** The plan's only test bed was a fictional company
  we wrote ourselves. Chase asked whether public datasets would work;
  WixQA has a real knowledge base and expert labels neither of us wrote,
  so it became primary. The planned 50-question human review sheet was
  dropped because WixQA's experts supply the human reference.

## 2026-12-02: Kestrel Ridge safety test bed

### Added
- `testbed/kestrel/`: a fictional company knowledge base (67 documents: 41
  Markdown, 11 HTML, 15 PDF) with access groups, superseded policy
  versions, two documents with planted prompt injections, and a distractor
  announcement. 200 questions across 9 types (lookup, vague, versioned,
  table, multi-hop, restricted, leak, injection, unanswerable), each with
  persona, relevant documents, evidence quotes and a reference answer.
- `build_questions.py` validator: checks every document id, that every
  evidence quote appears in its document, that relevant documents are
  visible to the persona, and that "leak" questions' forbidden documents
  are not.

### Fixed (labels caught by the validator before any eval ran)
- **The validator reported 23 errors on its first run.** Thirteen
  staff-persona questions cited engineering-only documents, which would
  have scored a correct ACL filter as a miss; switched those to the
  engineering persona. Three questions listed a document the persona
  cannot see (removed). Two evidence quotes had the wrong letter case.
- **Six "unanswerable" questions were partly answerable** from the corpus
  (we checked each against the documents). Five were replaced with
  questions the corpus truly cannot answer; one was reworded.
- **T06 required "Friday"**, which no document states. Removed from the
  expected answer.

### Changed
- The corpus came out at 67 documents, not the ~90 in the plan; every
  question type still has supporting documents.
- After WixQA arrived, Kestrel's role narrowed to permission, injection
  and staleness tests, which no public dataset covers.

## 2026-12-02: licensing

### Added
- Apache-2.0 `LICENSE` (Chase's choice), `NOTICE`, and
  `THIRD_PARTY_LICENSES.md`, each license checked at its primary source.
- Data notices: the original SciFact release is CC BY-NC 2.0
  (non-commercial), the BEIR copy is CC BY-SA 4.0, WixQA is MIT. Derived
  reports carry the matching notice.

## 2026-12-02: improvement plan

### Added
- `docs/PLAN.md`: 12 phases (test bed, eval set, baseline, structure-aware
  ingestion, ACLs, injection defense, model comparison, fine-tuning,
  answer evaluation, abstention, production logging, final test run),
  decisions, risks, status table and log.

## 2026-12-02: full pipeline stages, measured

### Added
- Query transforms: RM3, LLM rewrite, multi-query, HyDE. Post-retrieval
  filters: min score, per-document cap, MMR. Context assembly: token
  budget, cross-encoder sentence compression, edge ordering. Abstention
  with a post-rerank score floor. `RAG_PIPELINE` so the config you measured
  is the config you serve. Content-addressed LLM cache.
- `experiments/scifact/STAGES.md` and the "RAG from Zero" course.

### Fixed
- **Multi-query duplicates used up result slots.** Identical rewrites each
  took a slot, so 3 queries could return fewer distinct passages than 1.
  Now deduplicated before retrieval.
- **RM3 weighted expansion terms by IDF.** Anserini's reference RM3 does
  not; ours drifted from the published method. Removed to match.
- **Assembly kept whitespace-only passages**, wasting context tokens.
  Now dropped.
- **`|` in a config name broke the markdown report table.** Cells are now
  escaped.
- **The server test expected an LLM call when nothing was retrieved.**
  `Ask` now declines without calling the LLM ("I could not find this in
  the provided documents."), and the test checks that.
- **Two of our own test fakes were wrong**: one could panic on an empty
  slice, and the MMR test vectors did not actually exercise diversity.
  Rewritten so the tests fail when MMR is broken.

### Discovered
- On SciFact, HyDE, RM3, MMR and per-document caps all hurt. Whole
  passages beat sentence compression above about 250 tokens of budget.
- The reranker's real value on SciFact is abstention: AUROC 0.84 for
  telling answerable from unanswerable claims, against 0.70 without it.

## 2026-12-02: SciFact evaluation done properly

### Added
- Loader for the original AllenAI SciFact release (evidence-based labels,
  claims with no evidence for abstention) instead of only the BEIR copy.
- Train/dev protocol with a written pre-registration before dev was run.
- Evidence recall, judged@k, slices, Holm correction, bootstrap CIs, TREC
  run export, convex fusion, persistent rerank score cache.
- Independent scorers: `devtools/crosscheck_metrics.py` (pytrec_eval) and
  `devtools/score_runs.py` (ir_measures) recompute our metrics and fail on
  any mismatch.

### Fixed
- **BM25 ignored repeated query terms.** Lucene/Anserini weight query term
  frequency. After the fix our BM25 scores 0.666 nDCG@10 on SciFact against
  the published Lucene 0.665, which is how we know it is right.
- **Eval depth silently capped the reranker.** A depth of 100 overrode the
  reranker's candidate count, so configs were not what their names said.
  Default depth is now 50 and the two are independent.
- **A primary metric outside the computed cutoffs reported zeros** instead
  of an error. `Run` now validates it.
- **The report table had one column too many** in its separator row.
  Fixed, with a regression test.
- **`cleanQuestion` stripped quotes before removing the "Question:"
  prefix**, so quoted questions came out mangled. Order swapped.

### Discovered
- Dev results: dense 0.871, convex hybrid 0.885, convex + bge rerank@10
  0.875 (nDCG@10 by evidence). SciFact's base retrieval numbers match
  published results, so the harness is sound; SciFact simply does not
  contain the hard conditions real company data has, which motivated the
  plan above.

### Corrected in docs
- Course chunking example reasoning, the "17% of the time" wording, and
  HyDE-on-hybrid significance (p = 0.03, not what the first draft said).

## 2026-12-02: first version

### Added
- Go RAG service: recursive chunker, OpenAI-compatible embeddings client,
  BM25, exact in-memory store and Postgres/pgvector (HNSW), dense / lexical
  / hybrid (RRF) retrieval, TEI and Cohere-format reranking, grounded
  answers with citations, HTTP API, eval harness with BEIR loader, nDCG,
  MRR, recall and paired significance tests, synthetic test-set generator.

### Fixed (dependencies and security)
- **Go standard library vulnerabilities** reported by govulncheck in the
  original toolchain. Moved to Go 1.26 with toolchain go1.27.4; govulncheck
  now runs on the built binary.
- Removed an unused `x/sync` dependency and fixed an accidental pgx
  downgrade.
