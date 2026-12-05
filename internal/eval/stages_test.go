package eval

import (
	"bytes"
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/assemble"
	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/retrieve"
	"github.com/chasehammett/ragkit/internal/store"
)

func TestAUROC(t *testing.T) {
	if AUROC([]float64{3, 4}, []float64{1, 2}) != 1 || AUROC([]float64{1}, []float64{2}) != 0 {
		t.Fatal("perfect / inverted")
	}
	if AUROC([]float64{1, 2}, []float64{1, 2}) != 0.5 || AUROC(nil, []float64{1}) != 0.5 {
		t.Fatal("ties / empty")
	}
	// pos {1,3,5} vs neg {2,4}: pairs won = (3>2)+(5>2)+(5>4) = 3 of 6.
	if AUROC([]float64{1, 3, 5}, []float64{2, 4}) != 0.5 {
		t.Fatal("mixed")
	}
}

func TestRunContextAndAbstention(t *testing.T) {
	ds, err := LoadSciFact(scifactFixture(t), "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds.Unanswerable) != 1 || ds.Unanswerable["3"] != "No evidence anywhere." {
		t.Fatalf("%v", ds.Unanswerable)
	}
	m := buildIndex(t, ds)
	pipes := []*retrieve.Pipeline{
		{Name: "lex", Store: m, Mode: retrieve.Lexical},
		{Name: "lex|ctx", Store: m, Mode: retrieve.Lexical},
	}
	opt := Options{Permutations: 50, Resamples: 50, Contexts: map[string]*assemble.Builder{"lex|ctx": {MaxTokens: 1000}}}
	rep, err := Run(context.Background(), ds, pipes, opt)
	if err != nil {
		t.Fatal(err)
	}
	c := rep.Configs[1]
	if c.Mean["ctx_tokens"] <= 0 || c.Mean["ctx_evrecall"] <= 0 {
		t.Fatalf("context metrics missing: %v", c.Mean)
	}
	if _, ok := rep.Configs[0].Mean["ctx_tokens"]; ok {
		t.Fatal("config without a builder must not get context metrics")
	}
	ab := c.Abstain
	if ab == nil || ab.Unanswerable != 1 || ab.AUROC < 0 || ab.AUROC > 1 {
		t.Fatalf("%+v", ab)
	}
	var buf bytes.Buffer
	rep.Markdown(&buf, ds, 0)
	for _, want := range []string{"## Assembled context (top 10 chunks)", "| lex\\|ctx |", "## Abstention (1 unanswerable queries)", "declined @ 90% kept"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
	if topScore(nil) != math.Inf(-1) {
		t.Fatal("no hits ranks below everything")
	}

	// A fixed floor below every score keeps everything and declines nothing;
	// one above every score does the opposite.
	for _, tc := range []struct{ floor, kept, declined float64 }{{math.Inf(-1), 1, 0}, {1e9, 0, 1}} {
		f := tc.floor
		opt.AbstainFloor = &f
		rep, err := Run(context.Background(), ds, pipes[:1], opt)
		if err != nil {
			t.Fatal(err)
		}
		ab := rep.Configs[0].Abstain
		if ab.Floor == nil || ab.KeptAtFloor != tc.kept || ab.DeclinedAtFloor != tc.declined {
			t.Fatalf("floor %v: %+v", f, ab)
		}
		var buf bytes.Buffer
		rep.Markdown(&buf, ds, 0)
		if !strings.Contains(buf.String(), "applied unchanged here") {
			t.Fatal("fixed floor table missing")
		}
	}
}

type failCompress struct{}

func (failCompress) Rerank(context.Context, string, []string) ([]float64, error) {
	return nil, errors.New("down")
}

type failOn struct {
	store.Store
	query string
}

func (f failOn) LexicalSearch(ctx context.Context, q string, k int, flt core.Filter) ([]core.Hit, error) {
	if q == f.query {
		return nil, errors.New("boom")
	}
	return f.Store.LexicalSearch(ctx, q, k, flt)
}

func TestRunContextAndAbstentionErrors(t *testing.T) {
	ds, _ := LoadSciFact(scifactFixture(t), "dev")
	m := buildIndex(t, ds)
	p := []*retrieve.Pipeline{{Name: "x", Store: m, Mode: retrieve.Lexical}}
	opt := Options{Workers: 1, Contexts: map[string]*assemble.Builder{"x": {Compress: &assemble.Compressor{Reranker: failCompress{}}}}}
	if _, err := Run(context.Background(), ds, p, opt); err == nil || !strings.Contains(err.Error(), "context") {
		t.Fatal(err)
	}
	p[0].Store = failOn{Store: m, query: "No evidence anywhere."}
	if _, err := Run(context.Background(), ds, p, Options{}); err == nil || !strings.Contains(err.Error(), "unanswerable") {
		t.Fatal(err)
	}
}
