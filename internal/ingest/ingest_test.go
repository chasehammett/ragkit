package ingest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/chunk"
	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/lexical"
	"github.com/chasehammett/ragkit/internal/store"
)

func TestIndexReplacesDocumentChunks(t *testing.T) {
	ctx := context.Background()
	m := store.NewMemory(lexical.Params{})
	var progress [][2]int
	ix := &Indexer{Splitter: chunk.Splitter{MaxWords: 5}, Embedder: embed.Hashing{Dim: 16}, Store: m, BatchSize: 2,
		Progress: func(d, tot int) { progress = append(progress, [2]int{d, tot}) }}
	long := core.Document{ID: "d", Text: "one two three four five. six seven eight nine ten. eleven twelve."}
	n, err := ix.Index(ctx, []core.Document{long})
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
	if len(progress) != 2 || progress[1] != [2]int{3, 3} {
		t.Fatal(progress)
	}
	long.Text = "short now"
	if n, err := ix.Index(ctx, []core.Document{long}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if c, _ := m.Count(ctx); c != 1 {
		t.Fatalf("stale chunks left: %d", c)
	}
}

type badEmbedder struct{ n int }

func (b badEmbedder) Embed(_ context.Context, t []string, _ embed.Kind) ([][]float32, error) {
	if b.n < 0 {
		return nil, errors.New("down")
	}
	return make([][]float32, b.n), nil
}

type badStore struct {
	store.Store
	delErr, upErr error
}

func (b badStore) DeleteDocument(context.Context, string) error { return b.delErr }
func (b badStore) Upsert(context.Context, []core.Chunk) error   { return b.upErr }
func (b badStore) ReplaceDocuments(context.Context, []string, []core.Chunk) error {
	if b.delErr != nil {
		return b.delErr
	}
	return b.upErr
}

func TestIndexErrors(t *testing.T) {
	ctx := context.Background()
	doc := []core.Document{{ID: "d", Text: "x"}}
	boom := errors.New("boom")
	cases := map[string]*Indexer{
		"split":  {Splitter: chunk.Splitter{MaxWords: 1, Overlap: 1}, Store: badStore{}},
		"delete": {Embedder: embed.Hashing{}, Store: badStore{delErr: boom}},
		"nil":    {Store: badStore{}},
		"embed":  {Embedder: badEmbedder{n: -1}, Store: badStore{}},
		"count":  {Embedder: badEmbedder{n: 5}, Store: badStore{}},
		"upsert": {Embedder: embed.Hashing{}, Store: badStore{upErr: boom}},
	}
	for name, ix := range cases {
		if _, err := ix.Index(ctx, doc); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestLoadDir(t *testing.T) {
	root := t.TempDir()
	write := func(rel, s string) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	write("a.md", "intro\n#   \n## Real Title\nbody")
	write("sub/b.txt", "plain text")
	write("c.go", "package c")
	write(".git/d.md", "# hidden")
	write("binary.md", "\x00\x01\xff\xfe garbage")
	docs, skipped, err := LoadDirSkipped(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 1 || !strings.HasPrefix(skipped[0], "binary.md: not text") {
		t.Fatalf("skipped %v", skipped)
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].ID < docs[j].ID })
	if len(docs) != 2 || docs[0].ID != "a.md" || docs[0].Title != "Real Title" || docs[1].ID != "sub/b.txt" || docs[1].Title != "b" || docs[1].Meta["source"] != "sub/b.txt" {
		t.Fatalf("%+v", docs)
	}
	if _, err := LoadDir(filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing dir")
	}
	os.Chmod(filepath.Join(root, "a.md"), 0)
	defer os.Chmod(filepath.Join(root, "a.md"), 0o644)
	if os.Geteuid() != 0 {
		if _, err := LoadDir(root); err == nil {
			t.Fatal("unreadable file")
		}
	}
}

func TestReadJSONLRejectsBinary(t *testing.T) {
	_, err := ReadJSONL(strings.NewReader(`{"id":"a","text":"fine"}` + "\n" + `{"id":"b","text":"bad\u0000bytes"}` + "\n"))
	if !errors.Is(err, core.ErrNotText) || !strings.Contains(err.Error(), "line 2 (b)") {
		t.Fatalf("got %v", err)
	}
}

func TestReadJSONL(t *testing.T) {
	in := `{"id":"1","title":"T","text":"x","meta":{"k":"v"}}

{"_id":"2","text":"y"}
`
	docs, err := ReadJSONL(strings.NewReader(in))
	if err != nil || len(docs) != 2 || docs[0].Meta["k"] != "v" || docs[1].ID != "2" {
		t.Fatalf("%+v %v", docs, err)
	}
	if _, err := ReadJSONL(strings.NewReader("{bad")); err == nil {
		t.Fatal("bad json")
	}
	if _, err := ReadJSONL(strings.NewReader(`{"text":"no id"}`)); err == nil {
		t.Fatal("missing id")
	}
	p := filepath.Join(t.TempDir(), "c.jsonl")
	os.WriteFile(p, []byte(in), 0o644)
	if d, err := LoadJSONL(p); err != nil || len(d) != 2 {
		t.Fatal(err)
	}
	if _, err := LoadJSONL(p + ".missing"); err == nil {
		t.Fatal("missing file")
	}
}

// A failed re-index must leave the old version searchable. Before the fix,
// Index deleted the document first, so an embedder outage lost it.
func TestFailedReindexKeepsOldVersion(t *testing.T) {
	ctx := context.Background()
	m := store.NewMemory(lexical.Params{})
	good := &Indexer{Embedder: embed.Hashing{Dim: 16}, Store: m}
	if _, err := good.Index(ctx, []core.Document{{ID: "keys.md", Text: "rotate signing keys every 90 days"}, {ID: "other.md", Text: "unrelated"}}); err != nil {
		t.Fatal(err)
	}
	down := &Indexer{Embedder: badEmbedder{n: -1}, Store: m}
	if _, err := down.Index(ctx, []core.Document{{ID: "keys.md", Text: "rotate signing keys every 60 days"}}); err == nil {
		t.Fatal("expected embed error")
	}
	hits, err := m.LexicalSearch(ctx, "rotate signing keys", 5, nil)
	if err != nil || len(hits) != 1 || hits[0].Chunk.DocID != "keys.md" || !strings.Contains(hits[0].Chunk.Text, "90 days") {
		t.Fatalf("old version lost after failed re-index: %v %v", hits, err)
	}
	if c, _ := m.Count(ctx); c != 2 {
		t.Fatalf("count %d, want 2", c)
	}
}

// Documents larger than one batch are still replaced whole.
func TestIndexBatchesWholeDocuments(t *testing.T) {
	ctx := context.Background()
	m := store.NewMemory(lexical.Params{})
	long := core.Document{ID: "long", Text: strings.Repeat("word ", 50)}
	ix := &Indexer{Splitter: chunk.Splitter{MaxWords: 5}, Embedder: embed.Hashing{Dim: 16}, Store: m, BatchSize: 3}
	var calls [][2]int
	ix.Progress = func(done, total int) { calls = append(calls, [2]int{done, total}) }
	n, err := ix.Index(ctx, []core.Document{long, {ID: "short", Text: "tiny"}})
	if err != nil || n != 11 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if c, _ := m.Count(ctx); c != 11 {
		t.Fatalf("count %d", c)
	}
	if last := calls[len(calls)-1]; last != [2]int{11, 11} {
		t.Fatalf("progress %v", calls)
	}
}
