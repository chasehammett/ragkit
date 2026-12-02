.PHONY: build test cover lint vuln itest scifact devserver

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

# Postgres/pgvector integration test (needs `docker compose up -d db`).
itest:
	RAG_TEST_DATABASE_URL=postgres://rag:rag@localhost:5433/rag go test -race -run Postgres -v ./internal/store/

# Local dev model server (Python, sentence-transformers) on :8089.
devserver:
	cd devtools/modelserver && uvicorn server:app --port 8089

# Benchmark on BEIR SciFact (5,183 docs, 300 test queries). Fetch with devtools/get_scifact.py first.
scifact: build
	RAG_EMBED_URL=http://localhost:8089/v1 RAG_RERANK_URL=http://localhost:8089 RAG_RERANK_FORMAT=tei \
		./bin/rag eval --data data/scifact --out reports/scifact
