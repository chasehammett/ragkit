package store

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/chasehammett/ragkit/internal/core"
)

func TestOrQuery(t *testing.T) {
	cases := map[string]string{
		"What causes Type-2 diabetes?": "what | causes | type | 2 | diabetes",
		"  ' & | ! ":                   "",
		"Café naïve":                   "café | naïve",
	}
	for in, want := range cases {
		if got := OrQuery(in); got != want {
			t.Errorf("OrQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOpenPostgresValidatesBeforeConnecting(t *testing.T) {
	ctx := context.Background()
	if _, err := OpenPostgres(ctx, "postgres://x", "Bad-Name", 3); err == nil {
		t.Fatal("bad table")
	}
	if _, err := OpenPostgres(ctx, "postgres://x", "ok", 0); err == nil {
		t.Fatal("bad dim")
	}
	if _, err := OpenPostgres(ctx, "::not a dsn::", "ok", 3); err == nil {
		t.Fatal("bad dsn")
	}
}

// TestPostgresIntegration runs against a real pgvector database:
//
//	docker compose up -d db
//	RAG_TEST_DATABASE_URL=postgres://rag:rag@localhost:5433/rag go test ./internal/store/
func TestPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("RAG_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RAG_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	p, err := OpenPostgres(ctx, dsn, "ragkit_test", 2)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.pool.Exec(ctx, "TRUNCATE ragkit_test")

	if _, err := OpenPostgres(ctx, dsn, "ragkit_test", 3); !errors.Is(err, ErrDimension) {
		t.Fatalf("dimension guard: %v", err)
	}
	if err := p.Upsert(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.Upsert(ctx, []core.Chunk{{ID: "", Embedding: []float32{1, 0}}}); err == nil {
		t.Fatal("empty id")
	}
	if err := p.Upsert(ctx, []core.Chunk{{ID: "x", Embedding: []float32{1}}}); !errors.Is(err, ErrDimension) {
		t.Fatal(err)
	}
	err = p.Upsert(ctx, []core.Chunk{
		ch("a#0", "a", "apples and pears", 1, 0),
		ch("a#1", "a", "pear tart recipe", 0.8, 0.6),
		{ID: "b#0", DocID: "b", Text: "rocket engines", Embedding: []float32{0, 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	h, err := p.VectorSearch(ctx, []float32{1, 0}, 2, nil)
	if err != nil || !eq(ids(h), []string{"a#0", "a#1"}) || h[0].Chunk.Meta["doc"] != "a" {
		t.Fatalf("%v %v", ids(h), err)
	}
	if _, err := p.VectorSearch(ctx, []float32{1}, 2, nil); !errors.Is(err, ErrDimension) {
		t.Fatal(err)
	}
	h, _ = p.VectorSearch(ctx, []float32{1, 0}, 5, core.Filter{"doc": "a"})
	if len(h) != 2 {
		t.Fatal(ids(h))
	}
	h, err = p.LexicalSearch(ctx, "pears?", 5, nil)
	if err != nil || len(h) != 2 {
		t.Fatalf("%v %v", ids(h), err)
	}
	if h, _ := p.LexicalSearch(ctx, "?!", 5, nil); h != nil {
		t.Fatal("empty query")
	}
	if err := p.Upsert(ctx, []core.Chunk{ch("a#0", "a", "zucchini", 0, 1)}); err != nil {
		t.Fatal(err)
	}
	if h, _ := p.LexicalSearch(ctx, "zucchini", 5, nil); !eq(ids(h), []string{"a#0"}) {
		t.Fatal(ids(h))
	}
	if err := p.DeleteDocument(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if n, err := p.Count(ctx); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	// Hits carry their embeddings so MMR works on Postgres.
	if h, err := p.VectorSearch(ctx, []float32{1, 0}, 5, nil); err != nil || len(h) == 0 || len(h[0].Chunk.Embedding) != 2 {
		t.Fatalf("vector hits without embeddings: %v", err)
	}
	if h, err := p.LexicalSearch(ctx, "zucchini cherry apple", 5, nil); err != nil || (len(h) > 0 && len(h[0].Chunk.Embedding) != 2) {
		t.Fatalf("lexical hits without embeddings: %v", err)
	}
	testReplaceDocuments(t, p)
}
