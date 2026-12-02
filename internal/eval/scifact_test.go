package eval

import (
	"bytes"
	"context"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/retrieve"
)

func scifactFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "corpus.jsonl"),
		`{"doc_id": 10, "title": "Statins", "abstract": ["Statins lower LDL cholesterol. ", "They reduce cardiac events.", "Side effects include myalgia."]}
{"doc_id": 20, "title": "Aspirin", "abstract": ["Aspirin inhibits COX enzymes.", "It reduces PGE2 synthesis."]}
{"doc_id": 30, "title": "Unrelated", "abstract": ["Rockets reach orbit."]}
`)
	writeFile(t, filepath.Join(dir, "claims_dev.jsonl"),
		`{"id": 1, "claim": "Statins reduce LDL.", "evidence": {"10": [{"sentences": [0], "label": "SUPPORT"}, {"sentences": [0, 1], "label": "SUPPORT"}]}, "cited_doc_ids": [10, 30]}
{"id": 2, "claim": "Aspirin increases PGE2.", "evidence": {"20": [{"sentences": [1], "label": "CONTRADICT"}]}, "cited_doc_ids": [20]}
{"id": 3, "claim": "No evidence anywhere.", "evidence": {}, "cited_doc_ids": [30]}
{"id": 4, "claim": "Mixed claim.", "evidence": {"10": [{"sentences": [2], "label": "SUPPORT"}], "20": [{"sentences": [0], "label": "CONTRADICT"}]}, "cited_doc_ids": [10, 20]}

`)
	return dir
}

func TestLoadSciFactUsesEvidenceNotCitations(t *testing.T) {
	ds, err := LoadSciFact(scifactFixture(t), "dev")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ds.QueryIDs, []string{"1", "2", "4"}) {
		t.Fatalf("claim without evidence must be dropped: %v", ds.QueryIDs)
	}
	if !reflect.DeepEqual(ds.Qrels["1"], Qrels{"10": 1, "30": 0}) {
		t.Fatalf("cited-without-evidence must be judged non-relevant: %v", ds.Qrels["1"])
	}
	if !reflect.DeepEqual(ds.Evidence["1"], []string{"Statins lower LDL cholesterol.", "They reduce cardiac events."}) {
		t.Fatalf("evidence (trimmed, deduped): %q", ds.Evidence["1"])
	}
	if ds.Slice["1"] != "SUPPORT" || ds.Slice["2"] != "CONTRADICT" || ds.Slice["4"] != "MIXED" {
		t.Fatalf("%v", ds.Slice)
	}
	if ds.Corpus[0].ID != "10" || ds.Corpus[0].Text != "Statins lower LDL cholesterol. They reduce cardiac events. Side effects include myalgia." {
		t.Fatalf("%+v", ds.Corpus[0])
	}
	if ds.Name != "scifact-dev" {
		t.Fatal(ds.Name)
	}
}

func TestLoadSciFactErrors(t *testing.T) {
	dir := scifactFixture(t)
	if _, err := LoadSciFact(dir, "train"); err == nil {
		t.Fatal("missing split")
	}
	if _, err := LoadSciFact(t.TempDir(), "dev"); err == nil {
		t.Fatal("missing corpus")
	}
	cases := map[string]string{
		"bad json":     `{`,
		"unknown doc":  `{"id": 1, "claim": "c", "evidence": {"99": [{"sentences": [0], "label": "SUPPORT"}]}}`,
		"bad sentence": `{"id": 1, "claim": "c", "evidence": {"10": [{"sentences": [7], "label": "SUPPORT"}]}}`,
		"no evidence":  `{"id": 1, "claim": "c", "evidence": {}}`,
	}
	for name, body := range cases {
		writeFile(t, filepath.Join(dir, "claims_x.jsonl"), body+"\n")
		if _, err := LoadSciFact(dir, "x"); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	writeFile(t, filepath.Join(dir, "corpus.jsonl"), "{bad\n")
	if _, err := LoadSciFact(dir, "dev"); err == nil {
		t.Fatal("bad corpus")
	}
}

func TestEvidenceRecall(t *testing.T) {
	chunks := []string{"intro text", "Statins  lower LDL\ncholesterol. More.", "They reduce cardiac events."}
	ev := []string{"Statins lower LDL cholesterol.", "They reduce cardiac events.", "Never retrieved."}
	got := EvidenceRecall(chunks, ev, []int{1, 2, 3, 10})
	want := map[string]float64{"evrecall@1": 0, "evrecall@2": 1.0 / 3, "evrecall@3": 2.0 / 3, "evrecall@10": 2.0 / 3}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	if EvidenceRecall(chunks, nil, []int{5})["evrecall@5"] != 0 {
		t.Fatal("no evidence")
	}
}

func TestHolm(t *testing.T) {
	got := Holm([]float64{0.01, 0.04, 0.03, 0.005})
	want := []float64{0.03, 0.06, 0.06, 0.02}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-12 {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if Holm([]float64{0.9, 0.8})[0] != 1 || len(Holm(nil)) != 0 {
		t.Fatal("capped at 1 / empty")
	}
}

func TestSample(t *testing.T) {
	ds := &Dataset{}
	for i := range 50 {
		ds.QueryIDs = append(ds.QueryIDs, string(rune('A'+i)))
	}
	a, b := *ds, *ds
	a.Sample(10, 1)
	b.Sample(10, 1)
	if len(a.QueryIDs) != 10 || !reflect.DeepEqual(a.QueryIDs, b.QueryIDs) || !sort.StringsAreSorted(a.QueryIDs) {
		t.Fatalf("%v %v", a.QueryIDs, b.QueryIDs)
	}
	c := *ds
	c.Sample(10, 2)
	if reflect.DeepEqual(a.QueryIDs, c.QueryIDs) {
		t.Fatal("different seeds should differ")
	}
	d := *ds
	d.Sample(0, 1)
	d.Sample(500, 1)
	if len(d.QueryIDs) != 50 {
		t.Fatal("n<=0 or n>=len keeps all")
	}
}

func TestRunWithEvidenceSlicesAndTREC(t *testing.T) {
	ds, err := LoadSciFact(scifactFixture(t), "dev")
	if err != nil {
		t.Fatal(err)
	}
	m := buildIndex(t, ds)
	pipes := []*retrieve.Pipeline{
		{Name: "lex", Store: m, Mode: retrieve.Lexical},
		{Name: "lex rev/x", Store: m, Mode: retrieve.Lexical, Reranker: reversed{}},
		{Name: "lex2", Store: m, Mode: retrieve.Lexical, Candidates: 2},
	}
	rep, err := Run(context.Background(), ds, pipes, Options{Ks: []int{1, 5, 10}, Permutations: 100, Resamples: 100})
	if err != nil {
		t.Fatal(err)
	}
	c := rep.Configs[0]
	if _, ok := c.Mean["evrecall@5"]; !ok || c.Mean["judged@1"] == 0 {
		t.Fatalf("missing evidence/judged metrics: %v", c.Mean)
	}
	if c.BySlice["SUPPORT"]["n"] != 1 || c.BySlice["CONTRADICT"]["n"] != 1 || c.BySlice["MIXED"]["n"] != 1 {
		t.Fatalf("%v", c.BySlice)
	}
	for _, cfg := range rep.Configs[1:] {
		if cfg.VsBaseline.PHolm < cfg.VsBaseline.PValue {
			t.Fatal("Holm-adjusted p must be >= raw p")
		}
	}
	var buf bytes.Buffer
	rep.Markdown(&buf, ds, 0)
	md := buf.String()
	for _, want := range []string{"evrecall@5", "evrecall@10", "judged@10", "p (Holm)", "## ndcg@10 by slice", "CONTRADICT (n=1)", "- `lex`: lexical cand=50"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in\n%s", want, md)
		}
	}
	for i, l := range strings.Split(md, "\n") {
		if strings.HasPrefix(l, "| config |") {
			next := strings.Split(md, "\n")[i+1]
			if strings.Count(l, "|") != strings.Count(next, "|") {
				t.Errorf("table %d: header/separator mismatch:\n%s\n%s", i, l, next)
			}
		}
	}

	dir := filepath.Join(t.TempDir(), "runs")
	if err := rep.WriteTREC(dir, ds); err != nil {
		t.Fatal(err)
	}
	q, _ := os.ReadFile(filepath.Join(dir, "qrels.txt"))
	if !strings.Contains(string(q), "1 0 10 1\n1 0 30 0\n") {
		t.Fatalf("qrels:\n%s", q)
	}
	run, err := os.ReadFile(filepath.Join(dir, "lex_rev_x.run"))
	if err != nil {
		t.Fatal(err)
	}
	first := strings.Fields(strings.SplitN(string(run), "\n", 2)[0])
	if len(first) != 6 || first[1] != "Q0" || first[3] != "1" || first[5] != "lex_rev_x" {
		t.Fatalf("bad run line %q", first)
	}
	if err := rep.WriteTREC(filepath.Join(dir, "qrels.txt", "x"), ds); err == nil {
		t.Fatal("expected mkdir error")
	}
	os.Remove(filepath.Join(dir, "lex.run"))
	os.MkdirAll(filepath.Join(dir, "lex.run"), 0o755)
	if err := rep.WriteTREC(dir, ds); err == nil {
		t.Fatal("expected run write error")
	}
	if _, err := Run(context.Background(), ds, pipes, Options{Ks: []int{1, 3}}); err == nil || !strings.Contains(err.Error(), "not computed") {
		t.Fatalf("primary outside Ks must be rejected: %v", err)
	}
	for _, p := range []string{"ndcg10", "foo@10", "ndcg@7"} {
		if primaryComputable(p, []int{10}) {
			t.Errorf("%q should not be computable", p)
		}
	}
	if !primaryComputable("evrecall@10", []int{5, 10}) {
		t.Fatal("evrecall@10")
	}
}

func TestWriteTRECQrelsError(t *testing.T) {
	ds, _ := LoadSciFact(scifactFixture(t), "dev")
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "qrels.txt"), 0o755)
	if err := (&Report{}).WriteTREC(dir, ds); err == nil {
		t.Fatal("expected qrels write error")
	}
}
