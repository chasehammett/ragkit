# Changelog

Everything that changed in ragkit, every bug we found, and every result
that changed a decision, with the reason. Newest first. Fixes name what
was wrong, why it mattered, and what changed. Experiment details live in
`experiments/*/README.md` and `docs/PLAN.md`; this file is the index.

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
