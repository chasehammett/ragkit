package store

import (
	"context"
	"encoding/gob"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/lexical"
)

func ch(id, doc, text string, vec ...float32) core.Chunk {
	return core.Chunk{ID: id, DocID: doc, Text: text, Embedding: vec, Meta: map[string]string{"doc": doc}}
}

func ids(hits []core.Hit) []string {
	var out []string
	for _, h := range hits {
		out = append(out, h.Chunk.ID)
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func seed(t *testing.T) *Memory {
	t.Helper()
	m := NewMemory(lexical.Params{})
	err := m.Upsert(context.Background(), []core.Chunk{
		ch("a#0", "a", "apples and pears", 1, 0),
		ch("a#1", "a", "pear tart recipe", 0.8, 0.6),
		ch("b#0", "b", "rocket engines", 0, 1),
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestVectorAndLexicalSearch(t *testing.T) {
	ctx := context.Background()
	m := seed(t)
	h, err := m.VectorSearch(ctx, []float32{1, 0}, 2, nil)
	if err != nil || !eq(ids(h), []string{"a#0", "a#1"}) || h[0].Score != 1 {
		t.Fatalf("%v %v", ids(h), err)
	}
	h, _ = m.VectorSearch(ctx, []float32{1, 0}, 5, core.Filter{"doc": "b"})
	if !eq(ids(h), []string{"b#0"}) {
		t.Fatal(ids(h))
	}
	h, _ = m.LexicalSearch(ctx, "pears", 5, nil)
	if !eq(ids(h), []string{"a#0", "a#1"}) {
		t.Fatal(ids(h))
	}
	h, _ = m.LexicalSearch(ctx, "pears", 5, core.Filter{"doc": "b"})
	if len(h) != 0 {
		t.Fatal(ids(h))
	}
	if h, _ := m.VectorSearch(ctx, []float32{1, 0}, 0, nil); h != nil {
		t.Fatal("k=0")
	}
	if _, err := m.VectorSearch(ctx, []float32{1}, 1, nil); !errors.Is(err, ErrDimension) {
		t.Fatal(err)
	}
	if n, _ := m.Count(ctx); n != 3 || m.Dim() != 2 || m.Close() != nil {
		t.Fatal("count/dim/close")
	}
}

func TestUpsertReplacesAndDeleteRemoves(t *testing.T) {
	ctx := context.Background()
	m := seed(t)
	if err := m.Upsert(ctx, []core.Chunk{ch("a#0", "a", "zucchini", 0, 1)}); err != nil {
		t.Fatal(err)
	}
	if n, _ := m.Count(ctx); n != 3 {
		t.Fatalf("count %d", n)
	}
	if h, _ := m.LexicalSearch(ctx, "apples", 5, nil); len(h) != 0 {
		t.Fatal("stale text still indexed")
	}
	if h, _ := m.LexicalSearch(ctx, "zucchini", 5, nil); !eq(ids(h), []string{"a#0"}) {
		t.Fatal(ids(h))
	}
	if err := m.DeleteDocument(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if n, _ := m.Count(ctx); n != 1 {
		t.Fatalf("count %d", n)
	}
	h, _ := m.VectorSearch(ctx, []float32{1, 0}, 5, nil)
	if !eq(ids(h), []string{"b#0"}) {
		t.Fatal(ids(h))
	}
	if len(m.slots) != 1 {
		t.Fatalf("expected compaction, have %d slots", len(m.slots))
	}
	if err := m.DeleteDocument(ctx, "missing"); err != nil {
		t.Fatal(err)
	}
}

func TestUpsertValidation(t *testing.T) {
	ctx := context.Background()
	m := NewMemory(lexical.Params{})
	if err := m.Upsert(ctx, []core.Chunk{{ID: "", Embedding: []float32{1}}}); err == nil {
		t.Fatal("empty id")
	}
	if err := m.Upsert(ctx, []core.Chunk{{ID: "x"}}); !errors.Is(err, ErrDimension) {
		t.Fatal("empty embedding", err)
	}
	m = seed(t)
	if err := m.Upsert(ctx, []core.Chunk{ch("z", "z", "t", 1, 2, 3)}); !errors.Is(err, ErrDimension) {
		t.Fatal(err)
	}
	if h, _ := NewMemory(lexical.Params{}).VectorSearch(ctx, []float32{1}, 3, nil); h != nil {
		t.Fatal("empty store")
	}
}

func TestParallelSearchMatchesExact(t *testing.T) {
	ctx := context.Background()
	m := NewMemory(lexical.Params{})
	var cs []core.Chunk
	for i := range 20050 {
		x := float32(i%1000) / 1000
		cs = append(cs, core.Chunk{ID: string(rune('a'+i%26)) + string(rune(i)), DocID: "d", Text: "t", Embedding: []float32{x, 1 - x}})
	}
	if err := m.Upsert(ctx, cs); err != nil {
		t.Fatal(err)
	}
	h, err := m.VectorSearch(ctx, []float32{1, 0}, 5, nil)
	if err != nil || len(h) != 5 {
		t.Fatal(err, len(h))
	}
	for _, x := range h {
		if x.Score < 0.999 {
			t.Fatalf("not the best match: %v", x.Score)
		}
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := m.VectorSearch(cctx, []float32{1, 0}, 5, nil); err == nil {
		t.Fatal("expected context error")
	}
}

func TestSaveLoad(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "idx")
	m := seed(t)
	m.Fingerprint = "fp"
	m.DeleteDocument(ctx, "b")
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	l, err := LoadMemory(path, lexical.Params{})
	if err != nil {
		t.Fatal(err)
	}
	if l.Fingerprint != "fp" || l.Dim() != 2 {
		t.Fatal("metadata lost")
	}
	h, _ := l.VectorSearch(ctx, []float32{1, 0}, 5, nil)
	if !eq(ids(h), []string{"a#0", "a#1"}) {
		t.Fatal(ids(h))
	}
	if _, err := LoadMemory(filepath.Join(dir, "missing"), lexical.Params{}); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "junk"), []byte("junk"), 0o644)
	if _, err := LoadMemory(filepath.Join(dir, "junk"), lexical.Params{}); err == nil {
		t.Fatal("junk")
	}
	f, _ := os.Create(filepath.Join(dir, "v2"))
	gob.NewEncoder(f).Encode(snapshot{Version: 2})
	f.Close()
	if _, err := LoadMemory(filepath.Join(dir, "v2"), lexical.Params{}); err == nil {
		t.Fatal("version")
	}
	f, _ = os.Create(filepath.Join(dir, "baddim"))
	gob.NewEncoder(f).Encode(snapshot{Version: 1, Chunks: []core.Chunk{{ID: "x"}}})
	f.Close()
	if _, err := LoadMemory(filepath.Join(dir, "baddim"), lexical.Params{}); err == nil {
		t.Fatal("bad chunk")
	}
	if err := m.Save(filepath.Join(dir, "nope", "idx")); err == nil {
		t.Fatal("missing dir")
	}
}

// testReplaceDocuments runs against any Store: a valid replace swaps a
// document's chunks; an invalid one (bad dimension) changes nothing.
func testReplaceDocuments(t *testing.T, s Store) {
	t.Helper()
	ctx := context.Background()
	if err := s.ReplaceDocuments(ctx, []string{"r"}, []core.Chunk{ch("r#0", "r", "rhubarb old", 0, 1), ch("r#1", "r", "rhubarb extra", 0, 1)}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceDocuments(ctx, []string{"r"}, []core.Chunk{ch("r#0", "r", "rhubarb new", 1, 0)}); err != nil {
		t.Fatal(err)
	}
	h, _ := s.LexicalSearch(ctx, "rhubarb", 5, nil)
	if !eq(ids(h), []string{"r#0"}) || h[0].Chunk.Text != "rhubarb new" {
		t.Fatalf("replace left %v", ids(h))
	}
	if err := s.ReplaceDocuments(ctx, []string{"r"}, []core.Chunk{ch("r#0", "r", "rhubarb broken", 1)}); !errors.Is(err, ErrDimension) {
		t.Fatalf("want dimension error, got %v", err)
	}
	h, _ = s.LexicalSearch(ctx, "rhubarb", 5, nil)
	if !eq(ids(h), []string{"r#0"}) || h[0].Chunk.Text != "rhubarb new" {
		t.Fatalf("failed replace changed the store: %v", ids(h))
	}
	if err := s.ReplaceDocuments(ctx, []string{"r"}, nil); err != nil {
		t.Fatal(err)
	}
	if h, _ := s.LexicalSearch(ctx, "rhubarb", 5, nil); len(h) != 0 {
		t.Fatalf("replace with no chunks should remove the document: %v", ids(h))
	}
}

func TestMemoryReplaceDocuments(t *testing.T) {
	m := NewMemory(lexical.Params{})
	if err := m.Upsert(context.Background(), []core.Chunk{ch("x#0", "x", "unrelated", 1, 0)}); err != nil {
		t.Fatal(err)
	}
	testReplaceDocuments(t, m)
}
