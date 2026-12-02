package eval

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeWix(t *testing.T, nExpert int) string {
	t.Helper()
	dir := t.TempDir()
	put := func(rel, body string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("wix_kb_corpus/wix_kb_corpus.jsonl",
		`{"id":"a1","title":"Payments","contents":"Wix Payments verification.","url":"u1","article_type":"article"}`+"\n"+
			`{"id":"a2","title":"Domains","contents":"Connect a domain.","url":"u2","article_type":"known_issue"}`+"\n")
	var ew strings.Builder
	for i := 0; i < nExpert; i++ {
		fmt.Fprintf(&ew, `{"question":"expert %d","answer":"ans %d","article_ids":["a1","a2"]}`+"\n", i, i)
	}
	put("wixqa_expertwritten/test.jsonl", ew.String())
	put("wixqa_simulated/test.jsonl", `{"question":"sim q","answer":"sim a","article_ids":["a2"]}`+"\n")
	put("wixqa_synthetic/test.jsonl", `{"question":"syn q","answer":"syn a","article_ids":["a1"]}`+"\n")
	return dir
}

func TestLoadWixQASplits(t *testing.T) {
	dir := writeWix(t, 10)
	dev, err := LoadWixQA(dir, "dev")
	if err != nil {
		t.Fatal(err)
	}
	test, err := LoadWixQA(dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	// dev = 5 expert + 1 simulated; test = the other 5 expert, disjoint.
	if len(dev.Queries) != 6 || len(test.Queries) != 5 {
		t.Fatalf("dev %d test %d, want 6 and 5", len(dev.Queries), len(test.Queries))
	}
	for id := range test.Queries {
		if _, ok := dev.Queries[id]; ok {
			t.Fatalf("%s is in both dev and test", id)
		}
	}
	if dev.Answers["sim-0000"] != "sim a" || dev.Slice["sim-0000"] != "wixqa_simulated" {
		t.Fatalf("answer/slice not kept: %q %q", dev.Answers["sim-0000"], dev.Slice["sim-0000"])
	}
	if dev.Qrels["sim-0000"]["a2"] != 1 {
		t.Fatalf("qrels: %v", dev.Qrels["sim-0000"])
	}
	// The split is fixed: loading again gives the same test ids.
	again, _ := LoadWixQA(dir, "test")
	for id := range test.Queries {
		if _, ok := again.Queries[id]; !ok {
			t.Fatalf("split not stable: %s missing", id)
		}
	}
}

func TestLoadWixQARejectsUnknownArticle(t *testing.T) {
	dir := writeWix(t, 2)
	os.WriteFile(filepath.Join(dir, "wixqa_simulated/test.jsonl"),
		[]byte(`{"question":"q","answer":"a","article_ids":["nope"]}`+"\n"), 0o644)
	if _, err := LoadWixQA(dir, "simulated"); err == nil || !strings.Contains(err.Error(), "unknown article") {
		t.Fatalf("want unknown article error, got %v", err)
	}
	if _, err := LoadWixQA(dir, "bogus"); err == nil {
		t.Fatal("want error for unknown split")
	}
}
