package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/eval"
)

func writeSciFact(t *testing.T, dir string) {
	t.Helper()
	os.WriteFile(filepath.Join(dir, "corpus.jsonl"), []byte(
		`{"doc_id": 1, "title": "Apples", "abstract": ["Apples are red fruit.", "They grow on trees in orchards."]}
{"doc_id": 2, "title": "Rockets", "abstract": ["Rockets burn liquid fuel.", "They reach orbit."]}
{"doc_id": 3, "title": "Bread", "abstract": ["Bread is baked from flour."]}
`), 0o644)
	os.WriteFile(filepath.Join(dir, "claims_dev.jsonl"), []byte(
		`{"id": 7, "claim": "Red fruit grows in orchards.", "evidence": {"1": [{"sentences": [1], "label": "SUPPORT"}]}, "cited_doc_ids": [1, 3]}
{"id": 8, "claim": "Rockets burn solid fuel.", "evidence": {"2": [{"sentences": [0], "label": "CONTRADICT"}]}, "cited_doc_ids": [2]}
{"id": 9, "claim": "Unanswerable.", "evidence": {}, "cited_doc_ids": [3]}
`), 0o644)
}

func TestEvalSciFactConfigFileCacheSelect(t *testing.T) {
	srv := fakeModels(t)
	defer srv.Close()
	dir := t.TempDir()
	writeSciFact(t, dir)
	grid := filepath.Join(dir, "grid.json")
	os.WriteFile(grid, []byte(`[
		{"name": "dense", "mode": "dense"},
		{"name": "convex", "mode": "hybrid", "fusion": "convex", "alpha": 0.6},
		{"name": "convex+r@1", "mode": "hybrid", "fusion": "convex", "alpha": 0.6, "reranker": "r", "rerank_depth": 1}
	]`), 0o644)
	sel := filepath.Join(dir, "selected.json")
	out := filepath.Join(dir, "out")
	cache := filepath.Join(dir, "cache")
	vars := map[string]string{"RAG_INDEX": filepath.Join(dir, "x.idx")}
	args := []string{"eval", "--format", "scifact", "--data", dir, "--split", "dev", "--index", filepath.Join(dir, "e.idx"),
		"--config-file", grid, "--rerankers", "r=" + srv.URL, "--rerank-cache", cache, "--select", sel, "--out", out, "--failures", "0"}
	r := cli(t, vars, args...)
	if r.code != 0 {
		t.Fatal(r)
	}
	if !strings.Contains(r.stdout, "2 judged queries") || !strings.Contains(r.stdout, "evrecall@10") || !strings.Contains(r.stdout, "CONTRADICT (n=1)") {
		t.Fatalf("%s", r.stdout)
	}
	if !strings.Contains(r.stderr, "rerank cache: r: 2 cached, 0 hits, 2 new") {
		t.Fatalf("%s", r.stderr)
	}
	var picked []Spec
	b, _ := os.ReadFile(sel)
	if err := json.Unmarshal(b, &picked); err != nil || len(picked) != 1 || picked[0].Name == "" {
		t.Fatalf("%s %v", b, err)
	}
	for _, f := range []string{"report.md", "report.json", "runs/qrels.txt", "runs/dense.run", "runs/convex+r@1.run"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Error(err)
		}
	}
	// Second run is served entirely from the score cache.
	r = cli(t, vars, args...)
	if r.code != 0 || !strings.Contains(r.stderr, "2 cached, 2 hits, 0 new") {
		t.Fatal(r)
	}
	// Sampling and selection write errors.
	if r := cli(t, vars, append(args[:len(args)-6], "--sample", "1", "--select", filepath.Join(dir, "nope", "s.json"))...); r.code != 1 {
		t.Fatal(r)
	}
}

func TestEvalFlagErrors(t *testing.T) {
	dir := t.TempDir()
	writeSciFact(t, dir)
	vars := map[string]string{"RAG_INDEX": filepath.Join(dir, "x.idx")}
	base := []string{"eval", "--format", "scifact", "--data", dir, "--split", "dev", "--index", filepath.Join(dir, "e.idx")}
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte(`[{"name": "x", "mode": "dense", "reranker": "nope"}]`), 0o644)
	cases := [][]string{
		{"eval", "--format", "trec", "--data", dir},
		append(append([]string{}, base...), "--config-file", filepath.Join(dir, "missing.json")),
		append(append([]string{}, base...), "--rerankers", "noequals"),
		append(append([]string{}, base...), "--config-file", bad),
		append(append([]string{}, base...), "--config-file", bad, "--rerankers", "nope=http://x", "--rerank-cache", filepath.Join(dir, "corpus.jsonl")),
		append(append([]string{}, base...), "--out", filepath.Join(dir, "corpus.jsonl", "o")),
	}
	for _, args := range cases {
		if r := cli(t, vars, args...); r.code != 1 {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

func TestSpecHelpers(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"json": "{", "empty": "[]"} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(body), 0o644)
		if _, err := LoadSpecs(p); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if m, err := ParseRerankers(" a=http://x , ,b=http://y"); err != nil || m["a"] != "http://x" || m["b"] != "http://y" {
		t.Fatal(m, err)
	}
	for _, s := range []string{"=x", "a=", "a"} {
		if _, err := ParseRerankers(s); err == nil {
			t.Errorf("%q: expected error", s)
		}
	}
	if _, err := pipelines([]Spec{{Mode: "dense"}}, nil, nil, &rerankerSet{}); err == nil {
		t.Fatal("unnamed spec")
	}
	if _, err := pipelines([]Spec{{Name: "x", Mode: "fast"}}, nil, nil, &rerankerSet{}); err == nil {
		t.Fatal("bad mode")
	}
	rs := &rerankerSet{urls: map[string]string{"a": "http://x"}}
	r1, _ := rs.get("a")
	r2, _ := rs.get("a")
	if r1 != r2 || rs.stats() != "" || rs.Close() != nil {
		t.Fatal("rerankers are built once; no caches means no stats")
	}
	rep := &eval.Report{Options: eval.Options{Primary: "ndcg@10"}, Configs: []eval.ConfigResult{
		{Mean: map[string]float64{"ndcg@10": 0.5}}, {Mean: map[string]float64{"ndcg@10": 0.7}}, {Mean: map[string]float64{"ndcg@10": 0.7}},
	}}
	if got := selectBest(rep, []Spec{{Name: "a"}, {Name: "b"}, {Name: "c"}}); got.Name != "b" {
		t.Fatalf("ties go to the earlier spec, got %s", got.Name)
	}
	if _, err := simpleSpecs(" , "); err == nil {
		t.Fatal("no configs")
	}
}
