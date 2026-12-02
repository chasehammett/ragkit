# ragkit

Retrieval-augmented generation in Go: chunking, vector embeddings, hybrid
(dense + BM25) retrieval, cross-encoder reranking, grounded answers with
citations, and an evaluation harness that tells you, with significance tests,
whether a change actually improved retrieval.

Every model call goes over an OpenAI-compatible or TEI HTTP API, so the same
binary runs against self-hosted models (TEI, vLLM, Ollama) or hosted APIs.
Storage is Postgres + pgvector in production, or an exact in-memory index for
local work and evaluation.

```
            ┌─────────── first stage ───────────┐
query ──┬──▶ embed ─▶ vector search (cosine) ──┐ │
        │                                      ├─▶ RRF fuse ─▶ top N ─▶ cross-encoder rerank ─▶ top k ─▶ LLM answer [1][2]
        └──▶ lexical search (BM25 / tsvector) ─┘ │
            └───────────────────────────────────┘
```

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

Learn the whole thing from zero: [docs/learn](docs/learn).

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
  "post_rerank": [{"type": "min_score", "min": 0.35}],
  "context": {"max_tokens": 1000, "order": "edges"}}]
```

`rag eval --config-file grid.json` compares any number of these;
`RAG_PIPELINE=pipeline.json` makes `rag search`, `rag ask` and `rag serve`
run exactly the first one, so the config you measured is the config you
ship. When nothing survives the post-rerank floor, `ask` returns "I could
not find this in the provided documents." without calling the LLM.

## Quick start (self-hosted)

```sh
docker compose up -d                          # pgvector + TEI embedder + TEI reranker
cp .env.example .env && set -a && . ./.env && set +a
go build -o bin/rag ./cmd/rag

bin/rag ingest --dir ./my-docs                # .md / .txt, recursively
bin/rag search "how do we rotate the signing keys"
bin/rag search --mode lexical --rerank=false "ERR_4012"
RAG_LLM_URL=http://localhost:8000/v1 RAG_LLM_MODEL=Qwen/Qwen3-30B-A3B bin/rag ask "how do we rotate the signing keys"
bin/rag serve --addr :8080
```

Without `RAG_DATABASE_URL`, everything runs on a file-backed in-memory index
(`RAG_INDEX`, default `ragkit.idx`); no database needed.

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

# No labels? Generate a test set from your own corpus with an LLM:
bin/rag synth --corpus my-corpus.jsonl --n 300 --out ./data/mine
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
- **p50/p95 latency** per config, end to end.
- **Misses**: queries where the best config scored zero, with the expected
  document and what came back first. This is where error analysis starts.
- `report.json` has every query's ranking and metrics for deeper digging.

Evaluation always runs on the exact in-memory store, so scores measure the
embedding model and pipeline rather than HNSW approximation error. Document
relevance is scored after collapsing chunks to their parent document.

About `synth`: each generated question has exactly one judged positive, so
other documents that also answer it count as misses (scores are a lower
bound), and LLM-written questions lean on the passage's vocabulary, which
flatters BM25. It is good for comparing configs on your data; spot-check
`queries.jsonl` before trusting absolute numbers.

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
| `RAG_EMBED_URL` / `_MODEL` / `_API_KEY` | `http://localhost:8089/v1`, `BAAI/bge-small-en-v1.5` | OpenAI-compatible embeddings |
| `RAG_EMBED_PREFIX` | `bge` | `bge`, `e5`, `nomic`, `none` |
| `RAG_RERANK_URL` / `_FORMAT` / `_MODEL` | unset, `tei` | `tei` or `cohere` (also vLLM, Jina) |
| `RAG_LLM_URL` / `_MODEL` / `_API_KEY` | unset | for `ask` and `synth` |
| `RAG_DATABASE_URL` / `RAG_TABLE` | unset, `rag_chunks` | Postgres + pgvector |
| `RAG_INDEX` | `ragkit.idx` | in-memory index file when no database |
| `RAG_CHUNK_WORDS` / `_OVERLAP` | 200 / 30 | |
| `RAG_MODE` / `RAG_CANDIDATES` | `hybrid` / 50 | |
| `RAG_API_KEY` | unset | bearer token for `serve` |
| `RAG_PIPELINE` / `RAG_RERANKERS` | unset | JSON pipeline spec for search/ask/serve; named rerankers `name=url,...` |

## Development

```sh
make test      # unit tests with -race
make cover     # coverage
make lint      # go vet + staticcheck
make vuln      # govulncheck on the built binary
make itest     # Postgres/pgvector integration test (docker compose up -d db first)
make devserver # Python model server on :8089 for local runs without Docker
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
internal/eval        metrics, BEIR + SciFact loaders, runner, significance, abstention, report, TREC runs, synth
internal/assemble    context assembly: token budget, sentence compression, ordering
internal/llm         chat completions client
internal/server      HTTP API and grounded answers
devtools/            dev model server (+ local LLM), SciFact downloader, independent scorers
experiments/scifact  pre-registration, results, stage experiments, config grids
```

## License

Apache-2.0; see [LICENSE](LICENSE) and [NOTICE](NOTICE). Files derived from
the SciFact dataset keep its Creative Commons licenses (the original release
is non-commercial); see [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
