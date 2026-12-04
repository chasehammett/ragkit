package app

import (
	"os"

	"github.com/chasehammett/ragkit/internal/embed"
	"path/filepath"
	"strings"
	"testing"
)

func writeWixQA(t *testing.T, dir string) {
	t.Helper()
	put := func(rel, body string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("wix_kb_corpus/wix_kb_corpus.jsonl",
		`{"id":"a1","title":"Rockets","contents":"Rockets burn liquid fuel to reach orbit.","url":"u","article_type":"article"}`+"\n"+
			`{"id":"a2","title":"Gardens","contents":"Water tomatoes twice a week.","url":"u","article_type":"article"}`+"\n")
	put("wixqa_expertwritten/test.jsonl", `{"question":"what fuel do rockets burn","answer":"Rockets burn liquid fuel.","article_ids":["a1"]}`+"\n"+
		`{"question":"how often to water tomatoes","answer":"Twice a week.","article_ids":["a2"]}`+"\n")
	put("wixqa_simulated/test.jsonl", `{"question":"rocket fuel type","answer":"Liquid fuel.","article_ids":["a1"]}`+"\n")
}

func TestAnswersCommand(t *testing.T) {
	srv := fakeModels(t)
	defer srv.Close()
	dir := t.TempDir()
	writeWixQA(t, dir)
	out := filepath.Join(dir, "ans")
	vars := map[string]string{"RAG_LLM_URL": srv.URL, "RAG_LLM_MODEL": "fake", "RAG_JUDGE_URL": srv.URL, "RAG_JUDGE_MODEL": "judge"}
	r := cli(t, vars, "answers", "--data", dir, "--split", "dev", "--out", out)
	if r.code != 0 {
		t.Fatalf("code %d: %s", r.code, r.stderr)
	}
	for _, want := range []string{"# Answer evaluation: wixqa-dev", "ans_ctx_recall", "cite_valid", "| partial | 1.000 |", "judge `judge`"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q in:\n%s", want, r.stdout)
		}
	}
	review := filepath.Join(out, "review.jsonl")
	b, err := os.ReadFile(review)
	if err != nil {
		t.Fatal(err)
	}
	// A human agrees on every correctness label.
	filled := strings.ReplaceAll(string(b), `"human_correct":""`, `"human_correct":"partial"`)
	os.WriteFile(review, []byte(filled), 0o644)
	r = cli(t, nil, "answers", "--agreement", review)
	if r.code != 0 || !strings.Contains(r.stdout, "correctness: 1.000 over 2 items") {
		t.Fatalf("agreement: %d %s %s", r.code, r.stdout, r.stderr)
	}
	if r := cli(t, nil, "answers", "--data", dir); r.code != 1 || !strings.Contains(r.stderr, "RAG_LLM_URL") {
		t.Errorf("answers without an LLM: %d %s", r.code, r.stderr)
	}
	if r := cli(t, nil, "answers"); r.code != 1 {
		t.Error("answers without --data")
	}
	os.WriteFile(review, []byte(string(b)), 0o644)
	if r := cli(t, nil, "answers", "--agreement", review); r.code != 1 {
		t.Error("agreement with no human labels should fail")
	}
}

func TestEvalExpectGate(t *testing.T) {
	dir := t.TempDir()
	writeCorpus(t, dir)
	vars := map[string]string{"RAG_INDEX": filepath.Join(dir, "x.idx"), "RAG_CHUNK_WORDS": "50", "RAG_CHUNK_OVERLAP": "5"}
	exp := filepath.Join(dir, "expect.json")
	run := func(body string) run {
		os.WriteFile(exp, []byte(body), 0o644)
		return cli(t, vars, "eval", "--data", dir, "--configs", "lexical", "--expect", exp)
	}
	if r := run(`{"lexical": 0.0}`); r.code != 0 || !strings.Contains(r.stderr, "expect ok: lexical") {
		t.Fatalf("passing gate: %d %s", r.code, r.stderr)
	}
	if r := run(`{"lexical": 2.0}`); r.code != 1 || !strings.Contains(r.stderr, "regression: lexical") {
		t.Fatalf("failing gate: %d %s", r.code, r.stderr)
	}
	if r := run(`{"dense": 0.1}`); r.code != 1 || !strings.Contains(r.stderr, "dense: not evaluated") {
		t.Fatalf("missing config: %d %s", r.code, r.stderr)
	}
	if r := run(`not json`); r.code != 1 {
		t.Fatal("bad expect file")
	}
}

func TestHashingEmbedderOption(t *testing.T) {
	var e Env
	if _, ok := e.embedder(Config{EmbedURL: "hashing"}).(embed.Hashing); !ok {
		t.Fatal("RAG_EMBED_URL=hashing should select the built-in hashing embedder")
	}
	if _, ok := e.embedder(Config{EmbedURL: "http://x/v1", EmbedPrefix: "none"}).(*embed.Client); !ok {
		t.Fatal("a URL should select the HTTP client")
	}
}

func TestHashingIndexNeverReusedWithRealModel(t *testing.T) {
	real := Config{EmbedModel: "BAAI/bge-small-en-v1.5", EmbedPrefix: "bge", ChunkWords: 200, ChunkOverlap: 30}
	hash := real
	hash.EmbedURL = "hashing"
	if real.Fingerprint() == hash.Fingerprint() {
		t.Fatal("an index built with the hashing embedder has the same fingerprint as a real-model index")
	}
}

func TestEvalStoreFlag(t *testing.T) {
	dir := t.TempDir()
	writeCorpus(t, dir)
	if r := cli(t, nil, "eval", "--data", dir, "--configs", "lexical", "--store", "redis"); r.code != 1 || !strings.Contains(r.stderr, "--store must be") {
		t.Fatalf("%d %s", r.code, r.stderr)
	}
	if r := cli(t, nil, "eval", "--data", dir, "--configs", "lexical", "--store", "postgres"); r.code != 1 || !strings.Contains(r.stderr, "RAG_DATABASE_URL") {
		t.Fatalf("%d %s", r.code, r.stderr)
	}
}
