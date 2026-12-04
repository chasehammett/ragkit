package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/retrieve"
)

func envFrom(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadConfigDefaultsAndOverrides(t *testing.T) {
	c, err := LoadConfig(envFrom(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != "hybrid" || c.ChunkWords != 200 || c.ChunkOverlap != 30 || c.Candidates != 50 || c.Table != "rag_chunks" || c.Reranker() != nil || c.LLM() != nil {
		t.Fatalf("%+v", c)
	}
	e := c.Embedder()
	if !strings.HasPrefix(e.QueryPrefix, "Represent this") || e.DocPrefix != "" {
		t.Fatal("bge prefixes")
	}
	c, err = LoadConfig(envFrom(map[string]string{
		"RAG_EMBED_PREFIX": "e5", "RAG_EMBED_QUERY_PREFIX": "Q> ", "RAG_RERANK_URL": "http://r", "RAG_RERANK_FORMAT": "cohere",
		"RAG_LLM_URL": "http://l", "RAG_CHUNK_WORDS": "100", "RAG_CHUNK_OVERLAP": "0",
	}))
	if err != nil {
		t.Fatal(err)
	}
	e = c.Embedder()
	if e.QueryPrefix != "Q> " || e.DocPrefix != "passage: " || c.Reranker() == nil || c.LLM() == nil || c.Splitter().Overlap != 0 {
		t.Fatalf("%+v", e)
	}
	c.DocPrefix = "D> "
	if c.Embedder().DocPrefix != "D> " || !strings.Contains(c.Fingerprint(), `dp="D> "`) {
		t.Fatal("doc prefix override")
	}
}

func TestLoadConfigErrors(t *testing.T) {
	_, err := LoadConfig(envFrom(map[string]string{
		"RAG_EMBED_PREFIX": "x", "RAG_MODE": "fast", "RAG_RERANK_FORMAT": "y", "RAG_CANDIDATES": "lots", "RAG_CHUNK_OVERLAP": "500",
		"RAG_FUSION": "sum", "RAG_ALPHA": "1.5",
	}))
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{"RAG_EMBED_PREFIX", "unknown mode", "RAG_RERANK_FORMAT", "RAG_CANDIDATES", "Overlap", "RAG_FUSION", "RAG_ALPHA"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

type run struct {
	code           int
	stdout, stderr string
}

func cli(t *testing.T, vars map[string]string, args ...string) run {
	t.Helper()
	var out, errb bytes.Buffer
	code := Main(context.Background(), args, Env{
		Stdout: &out, Stderr: &errb, Getenv: envFrom(vars), Embedder: embed.Hashing{Dim: 64},
		Serve: func(ctx context.Context, addr string, h http.Handler) error {
			if addr != ":9999" {
				return errors.New("unexpected addr " + addr)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
			if w.Body.String() != "ok" {
				return errors.New("health")
			}
			return nil
		},
	})
	return run{code, out.String(), errb.String()}
}

func writeCorpus(t *testing.T, dir string) {
	t.Helper()
	os.MkdirAll(filepath.Join(dir, "qrels"), 0o755)
	os.WriteFile(filepath.Join(dir, "corpus.jsonl"), []byte(
		`{"_id":"apple","title":"Apples","text":"apples are red fruit that grow on trees in orchards"}
{"_id":"rocket","title":"Rockets","text":"rockets burn liquid fuel to reach orbit around the earth"}
{"_id":"bread","title":"Bread","text":"bread is baked from flour water salt and yeast in an oven"}
`), 0o644)
	os.WriteFile(filepath.Join(dir, "queries.jsonl"), []byte(
		`{"_id":"q1","text":"red fruit from orchards"}
{"_id":"q2","text":"what fuel do rockets burn"}
`), 0o644)
	os.WriteFile(filepath.Join(dir, "qrels", "test.tsv"), []byte("q1\tapple\t1\nq2\trocket\t1\n"), 0o644)
}

func TestHelpAndUnknown(t *testing.T) {
	if r := cli(t, nil); r.code != 2 || !strings.Contains(r.stderr, "Usage") {
		t.Fatal(r)
	}
	if r := cli(t, nil, "help"); r.code != 0 || !strings.Contains(r.stdout, "rag eval") {
		t.Fatal(r)
	}
	if r := cli(t, nil, "frobnicate"); r.code != 2 {
		t.Fatal(r)
	}
	if r := cli(t, map[string]string{"RAG_MODE": "x"}, "search", "q"); r.code != 2 {
		t.Fatal(r)
	}
	if r := cli(t, nil, "search", "-h"); r.code != 0 {
		t.Fatal(r)
	}
}

func TestIngestSearchServe(t *testing.T) {
	dir := t.TempDir()
	writeCorpus(t, dir)
	docs := filepath.Join(dir, "docs")
	os.MkdirAll(docs, 0o755)
	os.WriteFile(filepath.Join(docs, "rockets.md"), []byte("# Rockets\n\nRockets burn liquid fuel to reach orbit."), 0o644)
	vars := map[string]string{"RAG_INDEX": filepath.Join(dir, "x.idx")}

	if r := cli(t, vars, "ingest", "--jsonl", filepath.Join(dir, "corpus.jsonl")); r.code != 0 || !strings.Contains(r.stdout, "indexed 3 documents") {
		t.Fatal(r)
	}
	if r := cli(t, vars, "ingest", "--dir", docs); r.code != 0 || !strings.Contains(r.stdout, "indexed 1 documents") {
		t.Fatal(r)
	}
	r := cli(t, vars, "search", "--k", "2", "--mode", "lexical", "rockets", "orbit")
	if r.code != 0 || !strings.Contains(r.stdout, " 1. [") || !strings.Contains(r.stdout, "Rockets") {
		t.Fatal(r)
	}
	r = cli(t, vars, "search", "--json", "--k", "1", "red", "fruit")
	var res struct {
		Hits []struct {
			Chunk struct {
				DocID string `json:"doc_id"`
			} `json:"chunk"`
		} `json:"hits"`
	}
	if json.Unmarshal([]byte(r.stdout), &res); r.code != 0 || len(res.Hits) != 1 || res.Hits[0].Chunk.DocID != "apple" {
		t.Fatal(r)
	}
	if r := cli(t, vars, "serve", "--addr", ":9999"); r.code != 0 || !strings.Contains(r.stderr, "unauthenticated") {
		t.Fatal(r)
	}
	// Changing the model invalidates the index.
	vars["RAG_EMBED_MODEL"] = "other"
	if r := cli(t, vars, "search", "x"); r.code != 1 || !strings.Contains(r.stderr, "was built with") {
		t.Fatal(r)
	}
}

func TestCommandErrors(t *testing.T) {
	dir := t.TempDir()
	vars := map[string]string{"RAG_INDEX": filepath.Join(dir, "x.idx")}
	cases := [][]string{
		{"ingest"},
		{"ingest", "--dir", "a", "--jsonl", "b"},
		{"ingest", "--jsonl", filepath.Join(dir, "missing.jsonl")},
		{"ingest", "--bogus"},
		{"search"},
		{"search", "--mode", "x", "q"},
		{"search", "--rerank", "q"},
		{"search", "--bogus"},
		{"ask"},
		{"ask", "q"},
		{"ask", "--bogus"},
		{"serve", "--bogus"},
		{"eval"},
		{"eval", "--data", dir},
		{"eval", "--bogus"},
		{"synth"},
		{"synth", "--corpus", "x", "--out", "y"},
		{"synth", "--bogus"},
	}
	for _, args := range cases {
		if r := cli(t, vars, args...); r.code == 0 {
			t.Errorf("%v: expected failure", args)
		}
	}
	os.WriteFile(filepath.Join(dir, "x.idx"), []byte("junk"), 0o644)
	for _, args := range [][]string{{"search", "q"}, {"serve"}, {"ingest", "--dir", dir}} {
		if r := cli(t, vars, args...); r.code != 1 {
			t.Errorf("%v with corrupt index: %+v", args, r)
		}
	}
	llm := map[string]string{"RAG_INDEX": filepath.Join(dir, "x.idx"), "RAG_LLM_URL": "http://127.0.0.1:1"}
	if r := cli(t, llm, "ask", "q"); r.code != 1 {
		t.Error("ask with corrupt index")
	}
	if r := cli(t, llm, "synth", "--corpus", filepath.Join(dir, "missing"), "--out", dir); r.code != 1 {
		t.Error("synth missing corpus")
	}
}

func fakeModels(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rerank":
			var req struct{ Texts []string }
			json.NewDecoder(r.Body).Decode(&req)
			out := []map[string]any{}
			for i, tx := range req.Texts {
				out = append(out, map[string]any{"index": i, "score": float64(len(tx))})
			}
			json.NewEncoder(w).Encode(out)
		case "/chat/completions":
			var req struct{ Messages []struct{ Content string } }
			json.NewDecoder(r.Body).Decode(&req)
			reply := "Rockets burn liquid fuel [1]."
			if strings.Contains(req.Messages[0].Content, "search queries") {
				reply = "Which fuel powers a launch vehicle?"
			}
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}}}})
		default:
			w.WriteHeader(404)
		}
	}))
}

func TestEvalAskSynthWithModels(t *testing.T) {
	srv := fakeModels(t)
	defer srv.Close()
	dir := t.TempDir()
	writeCorpus(t, dir)
	out := filepath.Join(dir, "report")
	vars := map[string]string{
		"RAG_INDEX": filepath.Join(dir, "x.idx"), "RAG_RERANK_URL": srv.URL, "RAG_LLM_URL": srv.URL, "RAG_CHUNK_WORDS": "50", "RAG_CHUNK_OVERLAP": "5",
	}
	r := cli(t, vars, "eval", "--data", dir, "--out", out, "--limit", "1", "--configs", "lexical, dense+rerank,,hybrid")
	if r.code != 0 || !strings.Contains(r.stdout, "| dense+rerank |") || !strings.Contains(r.stderr, "building eval index") {
		t.Fatal(r)
	}
	if _, err := os.Stat(filepath.Join(out, "report.json")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "report.md")); !strings.Contains(string(b), "1 judged queries") {
		t.Fatal(string(b))
	}
	// Second run reuses the cached index.
	if r := cli(t, vars, "eval", "--data", dir, "--configs", "dense"); r.code != 0 || strings.Contains(r.stderr, "building") {
		t.Fatal(r)
	}
	for _, bad := range []string{"", "nope", "dense+rerank"} {
		v := map[string]string{"RAG_INDEX": vars["RAG_INDEX"]}
		if r := cli(t, v, "eval", "--data", dir, "--configs", bad, "--index", filepath.Join(dir, "e.idx")); r.code != 1 {
			t.Errorf("configs %q: %+v", bad, r)
		}
	}
	if r := cli(t, vars, "eval", "--data", dir, "--baseline", "zzz"); r.code != 1 {
		t.Fatal(r)
	}
	if r := cli(t, vars, "eval", "--data", dir, "--out", filepath.Join(dir, "corpus.jsonl", "x")); r.code != 1 {
		t.Fatal("unwritable out dir", r)
	}

	if r := cli(t, vars, "ingest", "--jsonl", filepath.Join(dir, "corpus.jsonl")); r.code != 0 {
		t.Fatal(r)
	}
	if r := cli(t, vars, "search", "--rerank", "fuel"); r.code != 0 || !strings.Contains(r.stdout, "rerank") {
		t.Fatal(r)
	}
	r = cli(t, vars, "ask", "what", "do", "rockets", "burn")
	if r.code != 0 || !strings.Contains(r.stdout, "liquid fuel [1]") || !strings.Contains(r.stdout, "Sources:") {
		t.Fatal(r)
	}
	syn := filepath.Join(dir, "syn")
	r = cli(t, map[string]string{"RAG_LLM_URL": srv.URL, "RAG_CHUNK_WORDS": "50", "RAG_CHUNK_OVERLAP": "5"},
		"synth", "--corpus", filepath.Join(dir, "corpus.jsonl"), "--n", "5", "--out", syn)
	// MinWords (40) filters every passage in this tiny corpus.
	if r.code != 1 || !strings.Contains(r.stderr, "no passages with at least 40 words") {
		t.Fatal(r)
	}
}

func TestSynthWritesDataset(t *testing.T) {
	srv := fakeModels(t)
	defer srv.Close()
	dir := t.TempDir()
	long := strings.Repeat("rockets burn liquid fuel to reach orbit ", 10)
	os.WriteFile(filepath.Join(dir, "c.jsonl"), []byte(`{"id":"r","title":"Rockets","text":"`+long+`"}`+"\n"), 0o644)
	out := filepath.Join(dir, "syn")
	r := cli(t, map[string]string{"RAG_LLM_URL": srv.URL}, "synth", "--corpus", filepath.Join(dir, "c.jsonl"), "--n", "3", "--out", out)
	if r.code != 0 || !strings.Contains(r.stdout, "wrote 1 queries") {
		t.Fatal(r)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "queries.jsonl")); !strings.Contains(string(b), "launch vehicle") {
		t.Fatal(string(b))
	}
	if r := cli(t, map[string]string{"RAG_LLM_URL": srv.URL}, "synth", "--corpus", filepath.Join(dir, "c.jsonl"), "--n", "3", "--out", filepath.Join(dir, "c.jsonl", "x")); r.code != 1 {
		t.Fatal("unwritable", r)
	}
}

func TestOpenStorePostgresProbeFailure(t *testing.T) {
	c, _ := LoadConfig(envFrom(map[string]string{"RAG_DATABASE_URL": "postgres://nobody@127.0.0.1:1/x"}))
	if _, _, err := c.OpenStore(context.Background(), failingEmbedder{}); err == nil || !strings.Contains(err.Error(), "probe") {
		t.Fatal(err)
	}
	if _, _, err := c.OpenStore(context.Background(), embed.Hashing{Dim: 4}); err == nil {
		t.Fatal("unreachable database should fail")
	}
}

type failingEmbedder struct{}

func (failingEmbedder) Embed(context.Context, []string, embed.Kind) ([][]float32, error) {
	return nil, errors.New("down")
}

func TestListenAndServe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := listenAndServe(ctx, "127.0.0.1:0", http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
	if err := listenAndServe(context.Background(), "256.0.0.1:bad", http.NotFoundHandler()); err == nil {
		t.Fatal("bad addr")
	}
}

func TestEnvEmbedderDefault(t *testing.T) {
	c, _ := LoadConfig(envFrom(nil))
	if _, ok := (Env{}).embedder(c).(*embed.Client); !ok {
		t.Fatal("default embedder should be the HTTP client")
	}
}

func cliWith(t *testing.T, emb embed.Embedder, vars map[string]string, args ...string) run {
	t.Helper()
	var out, errb bytes.Buffer
	code := Main(context.Background(), args, Env{Stdout: &out, Stderr: &errb, Getenv: envFrom(vars), Embedder: emb})
	return run{code, out.String(), errb.String()}
}

func TestPersistAndEmbedFailures(t *testing.T) {
	dir := t.TempDir()
	writeCorpus(t, dir)
	noDir := map[string]string{"RAG_INDEX": filepath.Join(dir, "missing", "x.idx")}
	if r := cli(t, noDir, "ingest", "--jsonl", filepath.Join(dir, "corpus.jsonl")); r.code != 1 {
		t.Fatal("ingest save failure", r)
	}
	if r := cli(t, noDir, "eval", "--data", dir, "--index", filepath.Join(dir, "missing", "e.idx")); r.code != 1 {
		t.Fatal("eval save failure", r)
	}
	vars := map[string]string{"RAG_INDEX": filepath.Join(dir, "x.idx")}
	if r := cliWith(t, failingEmbedder{}, vars, "ingest", "--jsonl", filepath.Join(dir, "corpus.jsonl")); r.code != 1 {
		t.Fatal("ingest embed failure", r)
	}
	if r := cliWith(t, failingEmbedder{}, vars, "eval", "--data", dir, "--index", filepath.Join(dir, "f.idx")); r.code != 1 {
		t.Fatal("eval embed failure", r)
	}
	if r := cliWith(t, failingEmbedder{}, vars, "search", "q"); r.code != 1 {
		t.Fatal("search embed failure", r)
	}
	if r := cliWith(t, failingEmbedder{}, map[string]string{"RAG_INDEX": vars["RAG_INDEX"], "RAG_LLM_URL": "http://127.0.0.1:1"}, "ask", "q"); r.code != 1 {
		t.Fatal("ask embed failure", r)
	}
	if r := cliWith(t, failingEmbedder{}, map[string]string{"RAG_DATABASE_URL": "postgres://x@127.0.0.1:1/x"}, "serve"); r.code != 1 {
		t.Fatal("serve store failure", r)
	}
}

func TestSnippet(t *testing.T) {
	if s := snippet(strings.Repeat("ab ", 10), 5); s != "ab ab…" {
		t.Fatalf("%q", s)
	}
	if s := snippet("a\n b", 5); s != "a b" {
		t.Fatalf("%q", s)
	}
}

func TestServingDefaultsToMeasuredBestFusion(t *testing.T) {
	c, err := LoadConfig(envFrom(map[string]string{}))
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := c.Serving("s", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Mode != retrieve.Hybrid || p.Fusion != retrieve.FusionConvex || p.Alpha != 0.6 {
		t.Fatalf("default serving pipeline %s/%s/%v, want hybrid/convex/0.6", p.Mode, p.Fusion, p.Alpha)
	}
	c, _ = LoadConfig(envFrom(map[string]string{"RAG_FUSION": "rrf", "RAG_ALPHA": "0.3"}))
	if p, _, _ = c.Serving("s", nil, nil); p.Fusion != retrieve.FusionRRF || p.Alpha != 0.3 {
		t.Fatalf("override ignored: %s %v", p.Fusion, p.Alpha)
	}
}
