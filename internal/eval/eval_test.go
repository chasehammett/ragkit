package eval

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/lexical"
	"github.com/chasehammett/ragkit/internal/retrieve"
	"github.com/chasehammett/ragkit/internal/store"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-4 }

func TestScoreHandComputed(t *testing.T) {
	ranked := []string{"d1", "d2", "d3", "d4"}
	rel := Qrels{"d2": 1, "d4": 2, "d9": 1, "d1": 0}
	m := Score(ranked, rel, []int{1, 3, 5})
	want := map[string]float64{
		"ndcg@1": 0, "recall@1": 0, "precision@1": 0, "mrr@1": 0, "map@1": 0, "hit@1": 0,
		"ndcg@3": 0.6309 / 3.1309, "recall@3": 1.0 / 3, "precision@3": 1.0 / 3, "mrr@3": 0.5, "map@3": 0.5 / 3, "hit@3": 1,
		"judged@1": 1, "judged@3": 2.0 / 3, "judged@5": 0.6,
		"ndcg@5": (0.6309 + 2/math.Log2(5)) / 3.1309, "recall@5": 2.0 / 3, "precision@5": 0.4, "mrr@5": 0.5, "map@5": 1.0 / 3, "hit@5": 1,
	}
	for k, v := range want {
		if !near(m[k], v) {
			t.Errorf("%s = %.5f, want %.5f", k, m[k], v)
		}
	}
	if len(m) != len(want) {
		t.Errorf("unexpected metrics: %v", m)
	}
	perfect := Score([]string{"d4", "d2", "d9"}, rel, []int{3})
	if !near(perfect["ndcg@3"], 1) || !near(perfect["map@3"], 1) {
		t.Fatalf("perfect ranking: %v", perfect)
	}
	none := Score(nil, Qrels{}, []int{10})
	if none["ndcg@10"] != 0 || none["recall@10"] != 0 {
		t.Fatal(none)
	}
}

func TestDedupeDocs(t *testing.T) {
	if got := DedupeDocs([]string{"a", "b", "a", "c", "b"}); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatal(got)
	}
}

func TestStats(t *testing.T) {
	if Mean(nil) != 0 || Mean([]float64{1, 2, 3}) != 2 {
		t.Fatal("mean")
	}
	lo, hi := BootstrapCI([]float64{0, 1, 0, 1, 0, 1, 0, 1}, 0.95, 2000, 1)
	if lo >= 0.5 || hi <= 0.5 || lo < 0 || hi > 1 {
		t.Fatalf("ci %f %f", lo, hi)
	}
	if lo, hi := BootstrapCI(nil, 0.95, 10, 1); lo != 0 || hi != 0 {
		t.Fatal("empty ci")
	}
	if Percentile([]float64{4, 1, 3, 2}, 0.5) != 2.5 || quantile(nil, 0.5) != 0 {
		t.Fatal("percentile")
	}
	a := []float64{0.5, 0.6, 0.7, 0.4}
	if d, p := PairedRandomization(a, a, 1000, 1); d != 0 || p != 1 {
		t.Fatalf("identical systems: d=%f p=%f", d, p)
	}
	var x, y []float64
	for i := range 60 {
		x = append(x, 0.6+float64(i%3)*0.01)
		y = append(y, 0.4+float64(i%5)*0.01)
	}
	if d, p := PairedRandomization(x, y, 2000, 1); d < 0.15 || p > 0.001 {
		t.Fatalf("clear difference: d=%f p=%f", d, p)
	}
	if d, p := PairedRandomization(nil, nil, 10, 1); d != 0 || p != 1 {
		t.Fatal("empty")
	}
}

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) string {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "corpus.jsonl"),
		`{"_id":"apple","title":"Apples","text":"apples are red fruit that grow on trees"}
{"_id":"rocket","title":"Rockets","text":"rockets burn fuel to reach orbit"}
{"_id":"bread","title":"Bread","text":"bread is baked from flour water and yeast"}
`)
	writeFile(t, filepath.Join(dir, "queries.jsonl"),
		`{"_id":"q1","text":"red fruit on trees"}
{"_id":"q2","text":"how do rockets reach orbit"}
{"_id":"q3","text":"no judgments"}
{"_id":"q4","text":"only negative judgments"}
`)
	writeFile(t, filepath.Join(dir, "qrels", "test.tsv"),
		"query-id\tcorpus-id\tscore\nq1\tapple\t1\nq2\trocket\t2\nq4\tbread\t0\nq9\tbread\t1\n\n")
	return dir
}

func TestLoadBEIRSelectsJudgedQueries(t *testing.T) {
	ds, err := LoadBEIR(fixture(t), "test")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ds.QueryIDs, []string{"q1", "q2"}) || len(ds.Corpus) != 3 || ds.Qrels["q2"]["rocket"] != 2 {
		t.Fatalf("%+v", ds.QueryIDs)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := fixture(t)
	if _, err := LoadBEIR(dir, "dev"); err == nil {
		t.Fatal("missing split")
	}
	if _, err := LoadBEIR(t.TempDir(), "test"); err == nil {
		t.Fatal("missing corpus")
	}
	d2 := fixture(t)
	os.Remove(filepath.Join(d2, "queries.jsonl"))
	if _, err := LoadBEIR(d2, "test"); err == nil {
		t.Fatal("missing queries")
	}
	for name, body := range map[string]string{"fields": "a\tb\n", "score": "q\td\t1\nq\td\tx\n"} {
		p := filepath.Join(t.TempDir(), name+".tsv")
		writeFile(t, p, body)
		if _, err := LoadQrels(p); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := NewDataset("x", nil, map[string]string{"q": "t"}, map[string]Qrels{"q": {"d": 0}}); err == nil {
		t.Fatal("no relevant judgments")
	}
}

func TestWriteBEIRRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	corpus := []core.Document{{ID: "d1", Title: "T", Text: "x", Meta: map[string]string{"k": "v"}}}
	queries := map[string]string{"b": "second", "a": "first"}
	qrels := map[string]Qrels{"a": {"d1": 1, "d0": 2}, "b": {"d1": 1}}
	if err := WriteBEIR(dir, "test", corpus, queries, qrels); err != nil {
		t.Fatal(err)
	}
	ds, err := LoadBEIR(dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ds.Queries, queries) || !reflect.DeepEqual(ds.Qrels, qrels) || ds.Corpus[0].Meta["k"] != "v" {
		t.Fatalf("%+v", ds)
	}
	if err := WriteBEIR(filepath.Join(dir, "corpus.jsonl", "x"), "test", nil, queries, qrels); err == nil {
		t.Fatal("expected mkdir error")
	}
	if err := writeJSONL(filepath.Join(dir, "nope", "f"), 0, nil); err == nil {
		t.Fatal("expected create error")
	}
	if err := writeJSONL(filepath.Join(dir, "bad.jsonl"), 1, func(int) any { return math.NaN() }); err == nil {
		t.Fatal("expected encode error")
	}
}

// buildIndex indexes the fixture with the lexical hashing embedder.
func buildIndex(t *testing.T, ds *Dataset) *store.Memory {
	t.Helper()
	m := store.NewMemory(lexical.Params{})
	var cs []core.Chunk
	h := embed.Hashing{Dim: 128}
	for _, d := range ds.Corpus {
		c := core.Chunk{ID: d.ID + "#0", DocID: d.ID, Title: d.Title, Text: d.Text}
		v, _ := h.Embed(context.Background(), []string{c.EmbedText()}, embed.Document)
		c.Embedding = v[0]
		cs = append(cs, c)
	}
	if err := m.Upsert(context.Background(), cs); err != nil {
		t.Fatal(err)
	}
	return m
}

type reversed struct{}

func (reversed) Rerank(_ context.Context, _ string, docs []string) ([]float64, error) {
	out := make([]float64, len(docs))
	for i := range docs {
		out[i] = float64(i) // worst first-stage hit becomes best
	}
	return out, nil
}

func TestRunAndReport(t *testing.T) {
	ds, _ := LoadBEIR(fixture(t), "test")
	m := buildIndex(t, ds)
	emb := embed.Hashing{Dim: 128}
	pipes := []*retrieve.Pipeline{
		{Name: "lexical", Store: m, Mode: retrieve.Lexical},
		{Name: "dense", Store: m, Embedder: emb, Mode: retrieve.Dense},
		{Name: "dense+bad", Store: m, Embedder: emb, Mode: retrieve.Dense, Reranker: reversed{}},
	}
	rep, err := Run(context.Background(), ds, pipes, Options{Permutations: 200, Resamples: 200})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Queries != 2 || rep.Chunks != 3 || len(rep.Configs) != 3 {
		t.Fatalf("%+v", rep)
	}
	lex := rep.Configs[0]
	if lex.Mean["ndcg@10"] != 1 || lex.VsBaseline != nil || lex.Queries[0].Ranked[0] != "apple" {
		t.Fatalf("lexical should be perfect: %+v", lex.Mean)
	}
	bad := rep.Configs[2]
	if bad.Mean["mrr@10"] >= 1 || bad.VsBaseline.Losses == 0 || bad.VsBaseline.Delta >= 0 {
		t.Fatalf("reversed reranker should lose: %+v %+v", bad.Mean, bad.VsBaseline)
	}

	rep.QueryEmbedP50, rep.QueryEmbedP95 = 90*time.Millisecond, 120*time.Millisecond
	rep.Notes = []string{"5 rerank scores came from the cache"}
	var buf bytes.Buffer
	if err := rep.Markdown(&buf, ds, 1); err != nil {
		t.Fatal(err)
	}
	md := buf.String()
	for _, want := range []string{"| lexical |", "baseline", "| dense+bad |", "ndcg@10", "recall@20", "served_recall@6", "served_docs@6", "Embedding a query costs p50 90ms, p95 120ms", "> 5 rerank scores came from the cache", "## Misses for best config `lexical` (0 queries"} {
		if !strings.Contains(md, want) {
			t.Errorf("report missing %q:\n%s", want, md)
		}
	}
	if strings.ContainsAny(md, "\u2014\u2013") {
		t.Error("report contains em/en dashes")
	}
	lines := strings.Split(md, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "| config |") {
			if a, b := strings.Count(l, "|"), strings.Count(lines[i+1], "|"); a != b {
				t.Errorf("header has %d pipes, separator has %d", a, b)
			}
			if a, b := strings.Count(l, "|"), strings.Count(lines[i+2], "|"); a != b {
				t.Errorf("header has %d pipes, first row has %d", a, b)
			}
		}
	}
}

func TestReportListsMisses(t *testing.T) {
	ds, _ := LoadBEIR(fixture(t), "test")
	ds.Queries["q1"] = strings.Repeat("unmatched words ", 20)
	ds.Queries["q2"] = "zzz"
	m := buildIndex(t, ds)
	rep, err := Run(context.Background(), ds, []*retrieve.Pipeline{{Name: "lex", Store: m, Mode: retrieve.Lexical}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	rep.Markdown(&buf, ds, 1)
	md := buf.String()
	if !strings.Contains(md, "(2 queries with ndcg@10 = 0)") || !strings.Contains(md, "expected: apple (Apples)") || !strings.Contains(md, "and 1 more") || !strings.Contains(md, "…") {
		t.Fatalf("%s", md)
	}
	if fmtP(0.0001) != "<0.001" || fmtP(0.25) != "0.250" {
		t.Fatal("fmtP")
	}
}

func TestReportShowsTopHitForMiss(t *testing.T) {
	ds, _ := LoadBEIR(fixture(t), "test")
	ds.Qrels["q1"] = Qrels{"bread": 1} // q1 retrieves apple, but bread is "relevant"
	m := buildIndex(t, ds)
	rep, _ := Run(context.Background(), ds, []*retrieve.Pipeline{{Name: "lex", Store: m, Mode: retrieve.Lexical}}, Options{})
	var buf bytes.Buffer
	rep.Markdown(&buf, ds, 5)
	if !strings.Contains(buf.String(), "got #1: apple (Apples)") {
		t.Fatal(buf.String())
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestRunErrors(t *testing.T) {
	ds, _ := LoadBEIR(fixture(t), "test")
	m := buildIndex(t, ds)
	ctx := context.Background()
	if _, err := Run(ctx, ds, nil, Options{}); err == nil {
		t.Fatal("no pipelines")
	}
	dup := []*retrieve.Pipeline{{Name: "a", Store: m, Mode: retrieve.Lexical}, {Name: "a", Store: m, Mode: retrieve.Lexical}}
	if _, err := Run(ctx, ds, dup, Options{}); err == nil {
		t.Fatal("duplicate names")
	}
	if _, err := Run(ctx, ds, dup[:1], Options{Baseline: "zzz"}); err == nil {
		t.Fatal("unknown baseline")
	}
	broken := []*retrieve.Pipeline{{Name: "x", Store: m, Mode: retrieve.Dense}}
	if _, err := Run(ctx, ds, broken, Options{Workers: 1}); err == nil || !strings.Contains(err.Error(), "needs an embedder") {
		t.Fatal(err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	many := &Dataset{Name: "x", Queries: map[string]string{}, Qrels: map[string]Qrels{}}
	for i := range 50 {
		id := string(rune('A' + i))
		many.Queries[id], many.Qrels[id] = "apples", Qrels{"apple": 1}
		many.QueryIDs = append(many.QueryIDs, id)
	}
	if _, err := Run(cctx, many, dup[:1], Options{Workers: 1}); err == nil {
		t.Fatal("cancelled context")
	}
	rep := &Report{}
	if err := rep.Markdown(failWriter{}, nil, 0); err == nil {
		t.Fatal("writer error")
	}
	var cr ConfigResult
	aggregate(&cr, Options{}.withDefaults())
	if len(cr.Mean) != 0 {
		t.Fatal("empty aggregate")
	}
}

// Documents split into several chunks must be counted once. Without the
// dedupe step in Run, three chunks of one relevant document would fill the
// top 3 and push recall and nDCG above what they really are.
func TestRunDedupesChunksToDocuments(t *testing.T) {
	ctx := context.Background()
	m := store.NewMemory(lexical.Params{})
	var cs []core.Chunk
	for _, d := range []struct{ id, text string }{
		{"apple", "apple orchard harvest"},
		{"apple", "apple cider pressing"},
		{"apple", "apple pie baking"},
		{"pear", "pear orchard"},
	} {
		c := core.Chunk{ID: fmt.Sprintf("%s#%d", d.id, len(cs)), DocID: d.id, Text: d.text}
		v, _ := embed.Hashing{Dim: 16}.Embed(ctx, []string{c.EmbedText()}, embed.Document)
		c.Embedding = v[0]
		cs = append(cs, c)
	}
	if err := m.Upsert(ctx, cs); err != nil {
		t.Fatal(err)
	}
	ds, err := NewDataset("multi", []core.Document{{ID: "apple"}, {ID: "pear"}},
		map[string]string{"q": "apple orchard"}, map[string]Qrels{"q": {"apple": 1, "pear": 1}})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Run(ctx, ds, []*retrieve.Pipeline{{Name: "lex", Store: m, Mode: retrieve.Lexical}}, Options{Permutations: 10, Resamples: 10})
	if err != nil {
		t.Fatal(err)
	}
	q := rep.Configs[0].Queries[0]
	if len(q.Ranked) != 2 || q.Ranked[0] != "apple" || q.Ranked[1] != "pear" {
		t.Fatalf("ranked %v, want [apple pear] with each document once", q.Ranked)
	}
	for name, v := range q.Metrics {
		if v > 1+1e-9 && !strings.HasPrefix(name, "served_docs") {
			t.Errorf("%s = %v > 1: a document was counted more than once", name, v)
		}
	}
	if q.Metrics["recall@1"] != 0.5 || q.Metrics["recall@3"] != 1 {
		t.Errorf("recall@1 %v recall@3 %v, want 0.5 and 1", q.Metrics["recall@1"], q.Metrics["recall@3"])
	}
	// served_recall@2 looks at the first 2 chunks as sent: both are apple.
	if got := Served([]string{"apple", "apple", "pear"}, Qrels{"apple": 1, "pear": 1}, 2); got["served_recall@2"] != 0.5 || got["served_docs@2"] != 1 {
		t.Errorf("Served = %v", got)
	}
}
