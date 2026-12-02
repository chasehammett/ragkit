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

## Benchmark: BEIR SciFact

5,183 scientific abstracts, 300 test queries, CPU only. Embedder
`BAAI/bge-small-en-v1.5`, 200-word chunks, exact search. Full reports in
[docs/benchmarks](docs/benchmarks).

**All 300 queries, 50 candidates, small reranker (`ms-marco-MiniLM-L6-v2`)**

| config | nDCG@10 | MRR@10 | R@10 | R@20 | Δ vs dense (p) |
|---|---:|---:|---:|---:|---:|
| dense | 0.718 | 0.688 | 0.834 | 0.874 | baseline |
| lexical (BM25) | 0.669 | 0.634 | 0.797 | 0.836 | -0.048 (0.011) |
| hybrid | 0.710 | 0.675 | 0.840 | 0.893 | -0.007 (0.52) |
| dense+rerank | 0.701 | 0.669 | 0.826 | 0.881 | -0.016 (0.23) |
| hybrid+rerank | 0.703 | 0.673 | 0.823 | 0.887 | -0.015 (0.33) |

**First 100 queries, 20 candidates, reranker comparison**

| config | nDCG@10 | MRR@10 | R@5 |
|---|---:|---:|---:|
| dense | 0.709 | 0.679 | 0.740 |
| hybrid | 0.690 | 0.655 | 0.721 |
| hybrid + MiniLM-L6 rerank (22M) | 0.726 | 0.699 | 0.802 |
| hybrid + bge-reranker-base (278M) | **0.736** | **0.701** | **0.808** |

What this shows:

- **The numbers are trustworthy.** Dense matches the model card's SciFact
  score (0.713) and BM25 matches the BEIR paper (0.665) within half a point.
  Every metric was recomputed with pytrec_eval; max difference 5.6e-16.
- **Hybrid buys recall, not ranking, here.** Best recall@20 of any first stage
  (0.893), but nDCG@10 is a wash against dense on scientific text. On
  corpora full of identifiers and jargon BM25 matters more; measure yours.
- **Reranker quality and candidate depth both matter.** The 22M MS MARCO
  reranker hurts slightly at 50 candidates (not significant) and lifts hybrid
  by +0.036 at 20 (not significance-tested). bge-reranker-base
  beats hybrid alone by +0.046 nDCG@10 (p=0.042, 22 wins / 9 losses). Against
  dense it is +0.027 but not significant on 100 queries, so a full-set run on
  a GPU is the next measurement before making it the default.
- CPU rerank latency (2 to 15 s/query here) is not representative; TEI or
  vLLM on a GPU runs 20 to 50 pairs in tens of milliseconds.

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
- **Rerank the top 50.** A cross-encoder reads query and passage together and
  is much more precise than a bi-encoder, but too slow for the whole corpus.
  It cannot recover documents the first stage missed, so first-stage recall@50
  is the ceiling; the eval report shows both.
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
internal/eval        metrics, BEIR loader, runner, significance tests, report, synth
internal/llm         chat completions client
internal/server      HTTP API and grounded answers
devtools/            dev model server, SciFact downloader, pytrec_eval cross-check
```
