.PHONY: help build test cover lint vuln itest up down setup devserver devserver-bge devserver-llm scifact-data scifact wixqa-data wixqa wixqa-quick wixqa-postgres wixqa-answers wixqa-gate check

PY      ?= python3
VENV    := devtools/modelserver/.venv
VPY     := $(VENV)/bin/python
EMBED   := RAG_EMBED_URL=http://localhost:8089/v1 RAG_EMBED_PREFIX=bge
ARCH    := $(shell uname -m)
TEI_TAG ?= $(if $(filter arm64 aarch64,$(ARCH)),cpu-arm64-1.9,cpu-1.9)

help:
	@echo "make setup        create the Python venv for the dev model server"
	@echo "make devserver    embedder (bge-small) + MiniLM reranker on :8089"
	@echo "make devserver-bge  second reranker (bge-reranker-base) on :8090"
	@echo "make build test   build bin/rag and run the Go tests"
	@echo "make wixqa-data   download WixQA (MIT) into data/wixqa"
	@echo "make wixqa-quick  smoke test: 30 dev questions, 3 configs"
	@echo "make wixqa        full baseline on WixQA dev (needs both devservers)"
	@echo "make wixqa-gate   CI regression gate: BM25 on WixQA dev vs the committed score (no models)"
	@echo "make wixqa-postgres  the same configs on Postgres/pgvector, the deployed path (needs make up)"
	@echo "make wixqa-answers   answer-level eval on 30 dev questions (needs an LLM: RAG_LLM_URL/_MODEL)"
	@echo "make up / down    docker stack: pgvector + TEI ($(TEI_TAG))"
	@echo "make itest        Postgres/pgvector integration test (after make up)"

build:
	go build -o bin/rag ./cmd/rag

test:
	go test -race ./internal/...

cover:
	go test -race -coverprofile=coverage.out ./internal/...
	go tool cover -func=coverage.out | tail -1

lint:
	go vet ./...
	staticcheck ./...

vuln: build
	govulncheck -mode=binary bin/rag

# Docker stack. TEI_TAG is cpu-arm64-1.9 on Apple Silicon, cpu-1.9 on x86.
up:
	TEI_TAG=$(TEI_TAG) docker compose up -d

down:
	docker compose down

# Postgres/pgvector integration test (needs `make up`).
itest:
	RAG_TEST_DATABASE_URL=postgres://rag:rag@localhost:5433/rag go test -race -run Postgres -v ./internal/store/

# Dev model server (Python 3.11+, sentence-transformers). Uses the Mac GPU
# (mps) or CUDA when present; DEVICE=cpu reproduces the committed numbers exactly.
setup: $(VPY)
$(VPY): devtools/modelserver/requirements.txt
	@$(PY) -c 'import sys; sys.exit(0 if sys.version_info >= (3, 11) else 1)' || { \
	  echo "$(PY) is $$($(PY) --version 2>&1); PyTorch needs Python 3.11+."; \
	  echo "On a Mac: brew install python@3.12, then: make setup PY=python3.12"; exit 1; }
	$(PY) -m venv $(VENV)
	$(VPY) -m pip install --upgrade pip
	$(VPY) -m pip install -r devtools/modelserver/requirements.txt
	touch $(VPY)

devserver: $(VPY)
	cd devtools/modelserver && .venv/bin/uvicorn server:app --port 8089

devserver-bge: $(VPY)
	cd devtools/modelserver && RERANK_MODEL=BAAI/bge-reranker-base .venv/bin/uvicorn server:app --port 8090

# SciFact (BEIR layout).
scifact-data:
	$(PY) devtools/get_scifact.py

scifact: build
	$(EMBED) RAG_RERANK_URL=http://localhost:8089 RAG_RERANK_FORMAT=tei \
		./bin/rag eval --data data/scifact --out reports/scifact

# WixQA: the primary benchmark. See experiments/wixqa/README.md.
wixqa-data:
	$(PY) devtools/get_wixqa.py data/wixqa

wixqa-quick: build
	$(EMBED) ./bin/rag eval --format wixqa --data data/wixqa --split dev --abstain=false \
		--configs dense,lexical,hybrid --baseline dense --sample 30 --out reports/wixqa-quick

wixqa: build
	$(EMBED) ./bin/rag eval --format wixqa --data data/wixqa --split dev --abstain=false \
		--config-file experiments/wixqa/baseline-configs.json --baseline dense \
		--rerankers minilm=http://localhost:8089,bge=http://localhost:8090 \
		--rerank-cache data/wixqa/rerank-cache --out reports/wixqa-dev

wixqa-gate: build
	RAG_EMBED_URL=hashing ./bin/rag eval --format wixqa --data data/wixqa --split dev --abstain=false \
		--configs lexical --index data/wixqa/ci.idx --out reports/wixqa-gate \
		--expect experiments/wixqa/ci-expect.json

# The deployed path: pgvector HNSW + Postgres ts_rank_cd instead of the exact
# in-memory store + BM25. Compare with experiments/wixqa/dev-baseline-v2.
wixqa-postgres: build
	$(EMBED) RAG_DATABASE_URL=postgres://rag:rag@localhost:5433/rag ./bin/rag eval --format wixqa --data data/wixqa \
		--split dev --abstain=false --store postgres --baseline dense \
		--config-file experiments/wixqa/postgres-configs.json --out reports/wixqa-postgres

# Answer-level eval. Any OpenAI-compatible LLM works, e.g. Ollama on a Mac:
#   RAG_LLM_URL=http://localhost:11434/v1 RAG_LLM_MODEL=qwen2.5:7b-instruct make wixqa-answers
# Optional judge: RAG_JUDGE_URL / RAG_JUDGE_MODEL (/ RAG_JUDGE_API_KEY).
wixqa-answers: build
	$(EMBED) ./bin/rag answers --data data/wixqa --split dev --sample 30 --out reports/wixqa-answers

# A small local LLM for smoke tests (Qwen2.5-0.5B, CPU): far too weak to judge quality.
devserver-llm: $(VPY)
	cd devtools/modelserver && LLM_MODEL=Qwen/Qwen2.5-0.5B-Instruct .venv/bin/uvicorn server:app --port 8091

# Everything a fresh clone should pass before you trust it.
check: build
	go vet ./...
	go test ./...
