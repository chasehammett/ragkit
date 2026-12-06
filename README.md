# ragkit

[![ci](https://github.com/chasehammett/ragkit/actions/workflows/ci.yml/badge.svg)](https://github.com/chasehammett/ragkit/actions/workflows/ci.yml)

**In plain terms:** a Go service that answers questions from a company's own
documents and cites its sources, built so every claim about its quality is
measured rather than assumed.

- **Measured on real data:** 6,221 Wix help-center articles and real support
  questions answered by Wix's experts, with a locked test set and
  significance tests on every comparison.
- **Verified:** keyword and vector baselines reproduce published numbers to
  within 0.005, metrics are re-scored by an independent library, and CI fails
  the build if retrieval quality drops.
- **Stack:** Go, Postgres + pgvector, BM25, cross-encoder reranking,
  OpenAI-compatible model APIs, Docker, GitHub Actions.

Retrieval-augmented generation in Go: chunking, vector embeddings, hybrid
(dense + BM25) retrieval, cross-encoder reranking, grounded answers with
citations, and an evaluation harness that tells you, with significance tests,
whether a change actually improved retrieval and the answers built from it.

Every model call goes over an OpenAI-compatible or TEI HTTP API, so the same
binary runs against self-hosted models (TEI, vLLM, Ollama) or hosted APIs.
Storage is Postgres + pgvector in production, or an exact in-memory index for
local work and evaluation.

```
            ┌─────────── first stage ───────────┐
query ──┬──▶ embed ─▶ vector search (cosine) ──┐ │
        │                                      ├─▶ convex fuse ─▶ top N ─▶ cross-encoder rerank ─▶ top k ─▶ LLM answer [1][2]
        └──▶ lexical search (BM25 / tsvector) ─┘ │
            └───────────────────────────────────┘
```

## Results on WixQA (primary benchmark)

[WixQA](https://huggingface.co/datasets/Wix/WixQA) (MIT) is a real company
help center: 6,221 Wix articles, with questions from real support tickets
and user chats answered by Wix's support experts. Tuned on 300 dev
questions; 100 real tickets are held back for one final pre-registered run.
[experiments/wixqa](experiments/wixqa/README.md)

| config | nDCG@10 | expert-answer terms reaching the LLM | p50 latency |
|---|---:|---:|---:|
| BM25 | 0.324 | 0.701 | 2 ms |
| dense (bge-small) | 0.527 | 0.730 | 3 ms + 17 ms query embedding |
| **convex hybrid, alpha 0.6 (default)** | **0.552** | **0.744** | 11 ms + 17 ms |
| + bge-reranker-base @20 | 0.536 | 0.744 | 5.2 s (CPU) |

- Hybrid is ahead of dense but not significantly (Holm p = 0.076).
- Rerankers do not help ranking here, and the bge reranker slightly lowers
  how often a labeled article reaches the LLM (62.2% vs 66.4%).
- Chunk size: 150 words is significantly worse (0.526); 300 words scores
  0.561 but not significantly better, and sends 50% more text, so 200 stays.
- WixQA labels are sparse (about 1.2 articles per question), so retrieval
  scores are a lower bound; `rag answers` scores the answers themselves.

## Results on SciFact

Measured with the original expert-annotated SciFact release, tuned on
training claims only, and tested once on dev against a
[pre-registration](experiments/scifact/PREREGISTRATION.md) pushed before the
dev run. Every number is re-scored by an independent scorer (ir_measures).

- **The baselines reproduce published numbers:** dense bge-small 0.718
  nDCG@10 (model card: 0.713), BM25 0.666 (BEIR paper: 0.665).
- **Tuned hybrid fusion** (convex, alpha 0.6) beat dense by +0.023 on train
  and +0.014 on dev, which is not significant on 188 claims.
  [RESULTS.md](experiments/scifact/RESULTS.md)
- **Reranking** did not improve ranking, but it is the best "is anything
  relevant here?" signal: abstention AUROC 0.84 vs 0.70 for retrieval
  scores. [STAGES.md](experiments/scifact/STAGES.md)
- **HyDE, multi-query, rewrite, RM3, MMR and per-document caps** all hurt on
  SciFact, where queries are already precise claims with one relevant
  paper. Each one is measured, with the reason it hurt.
- **Context assembly:** at equal tokens, whole top passages beat
  sentence-level compression above about 250 tokens.
- **Labels change conclusions:** BEIR's citation-based labels count 38% of
  pairs that have no evidence. Under them, the ranking of configs flips.


## Pipeline stages

`Pipeline.Search` runs five stages; every one is configured in the same JSON
spec used for evaluation and serving.

| stage | options | spec field |
|---|---|---|
| 1. pre-retrieval | `rm3`, `rewrite`, `multi_query`, `hyde` | `transforms` |
| 2. retrieval | `dense`, `lexical`, `hybrid` with `rrf` or `convex` fusion | `mode`, `fusion`, `alpha`, `rrf_k`, `candidates` |
| 3. post-retrieval | `min_score`, `per_doc`, `mmr` | `pre_rerank` |
| 4. reranking | any TEI or Cohere-format cross-encoder, head-only depth | `reranker`, `rerank_depth` |
| 5. post-rerank and assembly | `min_score` floor (abstain), token budget, sentence compression, edge ordering | `post_rerank`, `context` |

```json
[{"name": "prod", "mode": "hybrid", "fusion": "convex", "alpha": 0.6,
  "reranker": "bge", "rerank_depth": 10,
  "post_rerank": [{"type": "min_score", "min": 0.346}],
  "context": {"max_tokens": 1000, "order": "edges"}}]
```

`rag eval --config-file grid.json` compares any number of these;
`RAG_PIPELINE=pipeline.json` makes `rag search`, `rag ask` and `rag serve`
run exactly the first one, so the config you measured is the config you
ship. When nothing survives the post-rerank floor, `ask` returns "I could
not find this in the provided documents." without calling the LLM.

The 0.346 floor is not a guess. It is the score that kept 90% of answerable
SciFact training claims for this exact config (bge reranker logits). Applied
unchanged to the held-out dev split, it keeps 88.3% of answerable claims and
declines 54.5% of unanswerable ones. It is specific to that reranker:
recalibrate with `rag eval --abstain-floor` for any other.

## Run it on your computer

Needs Go 1.26+ (Go downloads the pinned 1.27.4 toolchain itself), Python
3.11+, and `make`. Works on Apple Silicon Macs (macOS 14+) and Linux;
PyTorch publishes no Intel Mac wheels, so Intel Macs need the Docker path
below. No Docker, database or API key needed for this path. If
`python3 --version` is older than 3.11 (the macOS default often is):
`brew install python@3.12` and use `make setup PY=python3.12`.

```sh
git clone https://github.com/chasehammett/ragkit.git && cd ragkit
make check            # build + vet + unit tests
make setup            # Python venv for the dev model server (PyTorch is the big download)

# Terminal 1: embedder + reranker. First start downloads the models (~200 MB).
make devserver        # :8089, uses the Mac GPU (mps) when available

# Terminal 2:
make wixqa-data       # WixQA benchmark, ~60 MB, MIT license
make wixqa-quick      # 30 questions, 3 configs: a few minutes
```

The first eval embeds all 17,279 WixQA chunks and caches the index in
`data/wixqa/ragkit-eval.idx`; later runs reuse it. That took about 20
minutes on a 2-core CPU; a Mac GPU is much faster.

To reproduce the full Phase 3 baseline (6 configs, 300 questions, both
rerankers), also run `make devserver-bge` in a third terminal, then
`make wixqa`. Results land in `reports/wixqa-dev/report.md`; compare with
`experiments/wixqa/README.md`. Running on `mps` can move scores in the third
decimal; `DEVICE=cpu make devserver` reproduces the committed numbers
exactly.

Search your own documents with the same model server:

```sh
export RAG_EMBED_URL=http://localhost:8089/v1 RAG_EMBED_PREFIX=bge \
       RAG_RERANK_URL=http://localhost:8089 RAG_RERANK_FORMAT=tei
bin/rag ingest --dir ./my-docs                # .md / .txt, recursively
bin/rag search "how do we rotate the signing keys"
```

## Quick start (self-hosted, Docker)

```sh
make up                                       # pgvector + TEI embedder + TEI reranker
cp .env.example .env && set -a && . ./.env && set +a
make build

bin/rag ingest --dir ./my-docs                # .md / .txt, recursively
bin/rag search "how do we rotate the signing keys"
bin/rag search --mode lexical --rerank=false "ERR_4012"
RAG_LLM_URL=http://localhost:8000/v1 RAG_LLM_MODEL=Qwen/Qwen3-30B-A3B bin/rag ask "how do we rotate the signing keys"
bin/rag serve --addr :8080
```

`make up` picks the TEI image for your CPU: `cpu-arm64-1.9` on Apple
Silicon, `cpu-1.9` on x86. Without `RAG_DATABASE_URL`, everything runs on a
file-backed in-memory index (`RAG_INDEX`, default `ragkit.idx`); no
database needed.

## Evaluating retrieval

```sh
# On a labeled set in BEIR layout (corpus.jsonl, queries.jsonl, qrels/test.tsv):
bin/rag eval --data ./data/scifact --out reports/scifact

# Pick configs and the baseline to compare against:
bin/rag eval --data ./data/mine --configs dense,hybrid,hybrid+rerank --baseline dense

# The original SciFact release (evidence-based labels, abstention), a JSON
# grid of configs, named rerankers, and resumable score/LLM caches:
bin/rag eval --format scifact --data raw/scifact/data --split train --sample 300 \
  --config-file grid.json --rerankers bge=http://localhost:8090 \
  --rerank-cache cache/rerank --llm-cache cache/llm.jsonl --select best.json --out reports/x

# Score a fixed abstention floor chosen on another split:
bin/rag eval --format scifact --data raw/scifact/data --split dev --abstain-floor 0.346 ...

# Regression gate: exit 1 if a config scores below the committed number (CI uses this):
bin/rag eval ... --expect experiments/wixqa/ci-expect.json

# The deployed path (pgvector + ts_rank_cd) instead of the exact in-memory store:
RAG_DATABASE_URL=postgres://... bin/rag eval ... --store postgres

# Answer-level evaluation against the reference answers (needs an LLM):
RAG_LLM_URL=... RAG_LLM_MODEL=... bin/rag answers --data data/wixqa --sample 30 --out reports/answers
```

What the report gives you:

- **nDCG@10, MRR@10, Recall@5/10/20** per config. Definitions match
  trec_eval/pytrec_eval (BEIR's scorer), so numbers line up with published
  leaderboards. `devtools/crosscheck_metrics.py` recomputes them with
  pytrec_eval and fails on any mismatch.
- **95% bootstrap CI** on the primary metric.
- **Paired randomization test** (10,000 sign-flip permutations) of each config
  against the baseline, plus per-query win/loss/tie counts. A +0.01 nDCG on
  300 queries is often noise; the p-value tells you which.
- **p50/p95 latency** per config. Query embeddings are computed once before
  any config runs and reported on their own line, so configs are timed
  alike; reranker cache hits are flagged, since they make reranking look free.
- **What reaches the LLM**: `served_recall@6` and `served_ansrecall@6` score
  the 6 chunks `/ask` sends as sent (no merging into documents), and
  `served_docs@6` counts the distinct documents among them.
- **Misses**: queries where the best config scored zero, with the expected
  document and what came back first. This is where error analysis starts.
- `report.json` has every query's ranking and metrics for deeper digging.

Evaluation runs on the exact in-memory store by default, so scores measure
the embedding model and pipeline rather than HNSW approximation error.
Document relevance is scored after collapsing chunks to their parent
document.

`rag answers` asks every question with the serving pipeline and scores the
answers without an LLM: `ans_ctx_recall` (expert-answer terms present in
the context), `ans_f1` against the expert answer, `cite_valid`, `cited`,
`cite_relevant` and `refused`. Set `RAG_JUDGE_URL` / `RAG_JUDGE_MODEL` for
an LLM judge (correctness and faithfulness). It writes `review.jsonl`: fill
in `human_correct` / `human_faithful` for about 30 items, then
`rag answers --agreement review.jsonl` reports Cohen's kappa. Don't trust
the judge below about 0.6.

## HTTP API (`rag serve`)

All endpoints except `/healthz` require `Authorization: Bearer $RAG_API_KEY` when it is set.

| method | path | body | returns |
|---|---|---|---|
| POST | `/v1/documents` | `{"documents":[{"id","title","text","meta":{}}]}` | `{"documents","chunks"}` |
| DELETE | `/v1/documents/{id}` | | 204 |
| POST | `/v1/search` | `{"query","k":10,"filter":{"team":"infra"}}` | hits + timing |
| POST | `/v1/ask` | `{"query","k":6}` | answer with `[n]` citations + sources |
| GET | `/healthz` | | `ok` |

Re-ingesting a document ID replaces all of its chunks. `filter` matches chunk
`meta` key/value pairs (jsonb containment in Postgres).

## Design choices

- **Hybrid by default.** Dense retrieval misses exact identifiers, error codes,
  part numbers, and rare terms; BM25 catches them. Reciprocal Rank Fusion
  (k=60) combines the two lists by rank, so their incomparable score scales
  don't matter. Weights are configurable per list.
- **Rerank the head, not everything.** A cross-encoder reads query and
  passage together, but it is too slow for the whole corpus, so it rescores
  the top `rerank_depth` candidates (default: all 50) and the rest keep
  first-stage order. It cannot recover documents the first stage missed.
  On SciFact, depth 10 beat 20 and 30 for both rerankers tested.
- **Asymmetric prefixes.** bge, e5, and nomic models are trained with
  query/passage instructions; `RAG_EMBED_PREFIX` sets them. Skipping them
  costs recall.
- **Title-prefixed chunks.** Each chunk is embedded and indexed as
  `title + text`, so a chunk deep in a document keeps its context.
- **Recursive chunking.** Splits on paragraphs, then lines, then sentences,
  then words, with word overlap; default 200 words / 30 overlap.
- **Index fingerprint.** The in-memory index records model, prefix, and
  chunking. Changing any of them makes ragkit refuse the stale index instead
  of silently mixing embedding spaces. Postgres refuses a table whose vector
  dimension differs from the embedder's; use one table per model.
- **pgvector settings.** HNSW (m=16, ef_construction=64), `ef_search` raised
  to max(100, k) per query, and `iterative_scan = relaxed_order` so filtered
  queries still return k rows (pgvector >= 0.8). Postgres lexical search uses
  `ts_rank_cd`, not BM25; if you need BM25 parity in Postgres at scale, add
  a BM25 extension and swap `LexicalSearch`.

## Configuration

All via `RAG_*` environment variables; see [.env.example](.env.example).

| variable | default | |
|---|---|---|
| `RAG_EMBED_URL` / `_MODEL` / `_API_KEY` | `http://localhost:8089/v1`, `BAAI/bge-small-en-v1.5` | OpenAI-compatible embeddings; `hashing` = built-in model-free embedder for CI |
| `RAG_EMBED_PREFIX` | `bge` | `bge`, `e5`, `nomic`, `none` |
| `RAG_RERANK_URL` / `_FORMAT` / `_MODEL` | unset, `tei` | `tei` or `cohere` (also vLLM, Jina) |
| `RAG_LLM_URL` / `_MODEL` / `_API_KEY` | unset | for `ask` and `answers` |
| `RAG_JUDGE_URL` / `_MODEL` / `_API_KEY` | unset | judge model for `answers` |
| `RAG_DATABASE_URL` / `RAG_TABLE` | unset, `rag_chunks` | Postgres + pgvector |
| `RAG_INDEX` | `ragkit.idx` | in-memory index file when no database |
| `RAG_CHUNK_WORDS` / `_OVERLAP` | 200 / 30 | |
| `RAG_MODE` / `RAG_CANDIDATES` | `hybrid` / 50 | |
| `RAG_FUSION` / `RAG_ALPHA` | `convex` / 0.6 | hybrid fusion: `convex` (measured best) or `rrf` |
| `RAG_CONTEXT_TOKENS` | 4000 | answer context budget; 0 = no cap |
| `RAG_API_KEY` | unset | bearer token for `serve` |
| `RAG_PIPELINE` / `RAG_RERANKERS` | unset | JSON pipeline spec for search/ask/serve; named rerankers `name=url,...` |

## Development

```sh
make test      # unit tests with -race
make cover     # coverage
make lint      # go vet + staticcheck
make vuln      # govulncheck on the built binary
make itest     # Postgres/pgvector integration test (make up first)
make devserver # Python model server on :8089 for local runs without Docker
make help      # every target
```

Layout:

```
cmd/rag              CLI entry point
internal/app         config + CLI commands
internal/chunk       recursive splitter
internal/embed       OpenAI-compatible embeddings client (+ hashing embedder for tests)
internal/lexical     BM25
internal/store       Store interface; Memory (exact) and Postgres (pgvector)
internal/retrieve    dense / lexical / hybrid RRF pipeline with optional rerank
internal/rerank      TEI and Cohere-format rerank client
internal/eval        metrics, BEIR + SciFact + WixQA loaders, runner, significance, abstention, answer eval, report, TREC runs
internal/assemble    context assembly: token budget, sentence compression, ordering
internal/llm         chat completions client
internal/server      HTTP API and grounded answers
devtools/            dev model server (+ local LLM), SciFact downloader, independent scorers
experiments/scifact  pre-registration, results, stage experiments, config grids
experiments/wixqa    primary benchmark: baseline configs, reports, results
.github/workflows    CI: tests, staticcheck, govulncheck, WixQA retrieval regression gate
docs/PLAN.md         improvement plan, decisions and status
```

What changed, what broke and why: [CHANGELOG.md](CHANGELOG.md).

## License

Apache-2.0; see [LICENSE](LICENSE) and [NOTICE](NOTICE). Files derived from
the SciFact dataset keep its Creative Commons licenses (the original release
is non-commercial); see [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
