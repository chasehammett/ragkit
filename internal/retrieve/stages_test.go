package retrieve

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/lexical"
	"github.com/chasehammett/ragkit/internal/store"
)

type scriptLLM struct {
	reply string
	err   error
	got   []string
}

func (s *scriptLLM) Complete(_ context.Context, system, user string) (string, error) {
	s.got = append(s.got, system+"|"+user)
	return s.reply, s.err
}

func TestApplyTransforms(t *testing.T) {
	ctx := context.Background()
	qs, err := ApplyTransforms(ctx, nil, "q")
	if err != nil || len(qs) != 1 || qs[0].Dense != "q" || qs[0].DenseKind != embed.Query || qs[0].Origin != "original" {
		t.Fatal(qs, err)
	}
	mq := MultiQuery{LLM: &scriptLLM{reply: "1. alpha\n- beta\n\n\"q\"\nalpha\n5% of cases\nextra"}, N: 4}
	qs, _ = ApplyTransforms(ctx, []QueryTransform{mq}, "q")
	var got []string
	for _, q := range qs {
		got = append(got, q.Lexical)
	}
	// Copies of the original and repeats don't use up the N slots; a leading "5%" is kept.
	if !reflect.DeepEqual(got, []string{"q", "alpha", "beta", "5% of cases", "extra"}) {
		t.Fatalf("%q", got)
	}
	if _, err := ApplyTransforms(ctx, []QueryTransform{MultiQuery{LLM: &scriptLLM{err: errors.New("x")}}}, "q"); err == nil || !strings.Contains(err.Error(), "multi-query(n=3)") {
		t.Fatal(err)
	}
	if _, err := ApplyTransforms(ctx, []QueryTransform{emptyT{}}, "q"); err == nil {
		t.Fatal("no queries")
	}
}

type emptyT struct{}

func (emptyT) Transform(context.Context, Query) ([]Query, error) { return nil, nil }
func (emptyT) String() string                                    { return "empty" }

func TestLLMTransforms(t *testing.T) {
	ctx := context.Background()
	q := Query{Lexical: "do statins raise LDL", Dense: "do statins raise LDL", DenseKind: embed.Query, Origin: "original"}
	l := &scriptLLM{reply: "  statins LDL cholesterol effect \nsecond line"}
	out, _ := Rewrite{LLM: l}.Transform(ctx, q)
	if out[0].Lexical != "statins LDL cholesterol effect" || out[0].Dense != out[0].Lexical || out[0].Origin != "original+rewrite" {
		t.Fatalf("%+v", out)
	}
	if out, _ := (Rewrite{LLM: &scriptLLM{reply: " "}}).Transform(ctx, q); out[0] != q {
		t.Fatal("empty rewrite keeps original")
	}
	h, _ := HyDE{LLM: &scriptLLM{reply: " Statins lower LDL by inhibiting HMG-CoA reductase. "}}.Transform(ctx, q)
	if h[0].Lexical != q.Lexical || h[0].DenseKind != embed.Document || !strings.HasPrefix(h[0].Dense, "Statins lower") {
		t.Fatalf("%+v", h)
	}
	if h, _ := (HyDE{LLM: &scriptLLM{}}).Transform(ctx, q); h[0] != q {
		t.Fatal("empty hyde keeps original")
	}
	for _, tr := range []QueryTransform{Rewrite{LLM: &scriptLLM{err: errors.New("x")}}, HyDE{LLM: &scriptLLM{err: errors.New("x")}}} {
		if _, err := tr.Transform(ctx, q); err == nil {
			t.Errorf("%s: expected error", tr)
		}
	}
	if (Rewrite{}).String() != "llm-rewrite" || (HyDE{}).String() != "hyde" || (MultiQuery{}).String() != "multi-query(n=3)" {
		t.Fatal("names")
	}
}

func rm3Store(t *testing.T) *store.Memory {
	t.Helper()
	m := store.NewMemory(lexical.Params{})
	docs := []struct{ id, text string }{
		{"a", "statin therapy lowers ldl cholesterol in patients with hyperlipidemia"},
		{"b", "atorvastatin statin reduces ldl and cardiovascular events"},
		{"c", "hyperlipidemia treatment with atorvastatin lowers ldl"},
		{"d", "rockets burn fuel"},
	}
	var cs []core.Chunk
	for _, d := range docs {
		cs = append(cs, core.Chunk{ID: d.id, DocID: d.id, Text: d.text, Embedding: []float32{1}})
	}
	if err := m.Upsert(context.Background(), cs); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRM3(t *testing.T) {
	ctx := context.Background()
	m := rm3Store(t)
	q := Query{Lexical: "statin", Dense: "statin", Origin: "original"}
	out, err := RM3{Store: m, FeedbackDocs: 2, Terms: 3, OrigWeight: 0.5}.Transform(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	exp := out[0].Lexical
	if !strings.HasPrefix(exp, "statin statin statin ") || strings.Count(exp, "statin ") < 3 || out[0].Dense != "statin" || out[0].Origin != "original+rm3" {
		t.Fatalf("%q %+v", exp, out[0])
	}
	if !strings.Contains(exp, "ldl") {
		t.Fatalf("expected ldl as an expansion term: %q", exp)
	}
	// Expansion finds c, which never mentions "statin".
	plain, _ := m.LexicalSearch(ctx, "statin", 10, nil)
	expanded, _ := m.LexicalSearch(ctx, exp, 10, nil)
	if len(plain) != 2 || len(expanded) != 3 {
		t.Fatalf("plain %d expanded %d", len(plain), len(expanded))
	}
	if none, _ := (RM3{Store: m}).Transform(ctx, Query{Lexical: "zebra"}); none[0].Lexical != "zebra" {
		t.Fatal("no feedback leaves query unchanged")
	}
	if _, err := (RM3{Store: statsStore{err: errors.New("x")}}).Transform(ctx, q); err == nil {
		t.Fatal("search error")
	}
	if (RM3{OrigWeight: 2}).String() != "rm3(fb=10,terms=10,w=0.50)" {
		t.Fatal((RM3{}).String())
	}
}

type statsStore struct {
	store.Store
	err error
}

func (s statsStore) LexicalSearch(context.Context, string, int, core.Filter) ([]core.Hit, error) {
	return nil, s.err
}

func vh(id, doc string, score float64, vec ...float32) core.Hit {
	return core.Hit{Chunk: core.Chunk{ID: id, DocID: doc, Text: "text " + id, Embedding: vec}, Score: score}
}

func TestFilters(t *testing.T) {
	ctx := context.Background()
	hs := []core.Hit{vh("a", "d1", 0.9), vh("b", "d1", 0.8), vh("c", "d2", 0.3), vh("d", "d1", 0.2)}
	out, _ := MinScore{Min: 0.3}.Apply(ctx, State{}, hs)
	if !reflect.DeepEqual(names(out), []string{"a", "b", "c"}) {
		t.Fatal(names(out))
	}
	out, _ = PerDoc{Max: 1}.Apply(ctx, State{}, hs)
	if !reflect.DeepEqual(names(out), []string{"a", "c"}) {
		t.Fatal(names(out))
	}
	if _, err := (PerDoc{}).Apply(ctx, State{}, hs); err == nil {
		t.Fatal("max 0")
	}
	if _, err := ApplyFilters(ctx, []Filter{PerDoc{}}, State{}, hs); err == nil || !strings.Contains(err.Error(), "per-doc(0)") {
		t.Fatal(err)
	}
	if (MinScore{Min: 1.5}).String() != "min-score(1.5)" || (MMR{Lambda: 0.7}).String() != "mmr(lambda=0.70,k=10)" {
		t.Fatal("names")
	}
}

func TestMMR(t *testing.T) {
	ctx := context.Background()
	q := []float32{1, 0}
	// Unit vectors. Relevance to q: a .80, b .79 (near-duplicate of a), c .28, e 0 (orthogonal to q).
	hs := []core.Hit{vh("a", "d1", 3, 0.8, 0.6), vh("b", "d2", 2, 0.79, 0.613), vh("c", "d3", 1, 0.28, 0.96), vh("e", "d4", 0, 1e-9, 1)}
	pure, _ := MMR{Lambda: 1, K: 3}.Apply(ctx, State{QueryVec: q}, hs)
	if !reflect.DeepEqual(names(pure), []string{"a", "b", "c", "e"}) {
		t.Fatalf("lambda=1 keeps relevance order: %v", names(pure))
	}
	// lambda=.3 after picking a: b = .3*.79-.7*1.0 = -.463, c = .3*.28-.7*.80 = -.476,
	// e = .3*0-.7*.60 = -.42, so e (least similar to a) is picked over the near-duplicate b.
	div, _ := MMR{Lambda: 0.3, K: 2}.Apply(ctx, State{QueryVec: q}, hs)
	if !reflect.DeepEqual(names(div), []string{"a", "e", "b", "c"}) {
		t.Fatalf("lambda=0.3: %v", names(div))
	}
	if out, _ := (MMR{Lambda: 0.5}).Apply(ctx, State{QueryVec: q}, nil); len(out) != 0 {
		t.Fatal("empty")
	}
	for _, tc := range []struct {
		m  MMR
		st State
		hs []core.Hit
	}{
		{MMR{Lambda: 2}, State{QueryVec: q}, hs},
		{MMR{Lambda: 0.5}, State{}, hs},
		{MMR{Lambda: 0.5}, State{QueryVec: q}, []core.Hit{vh("x", "d", 1)}},
	} {
		if _, err := tc.m.Apply(ctx, tc.st, tc.hs); err == nil {
			t.Errorf("%+v: expected error", tc.m)
		}
	}
}

func TestPipelineStagesEndToEnd(t *testing.T) {
	ctx := context.Background()
	st := &fakeStore{dense: []core.Hit{vh("a", "d1", 0.9, 1, 0), vh("b", "d1", 0.8, 1, 0), vh("c", "d2", 0.5, 0, 1)}}
	l := &scriptLLM{reply: "paraphrase one"}
	p := &Pipeline{
		Embedder: fakeEmbed{}, Store: st, Mode: Dense,
		Transforms: []QueryTransform{MultiQuery{LLM: l, N: 1}},
		PreRerank:  []Filter{PerDoc{Max: 1}},
		Reranker:   &fakeRerank{scores: map[string]float64{"a": 0.2, "c": 0.9}},
		PostRerank: []Filter{MinScore{Min: 0.5}},
	}
	r, err := p.Search(ctx, "q", 5, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Queries) != 2 || !reflect.DeepEqual(names(r.Hits), []string{"c"}) {
		t.Fatalf("queries=%d hits=%v", len(r.Queries), names(r.Hits))
	}
	want := "multi-query(n=1) -> dense cand=50 | per-doc(1) + reranker@50 | min-score(0.5)"
	if p.Describe() != want {
		t.Fatalf("%q", p.Describe())
	}
	for _, bad := range []*Pipeline{
		{Embedder: fakeEmbed{}, Store: st, Mode: Dense, Transforms: []QueryTransform{emptyT{}}},
		{Embedder: fakeEmbed{}, Store: st, Mode: Dense, PreRerank: []Filter{PerDoc{}}},
		{Embedder: fakeEmbed{}, Store: st, Mode: Dense, PostRerank: []Filter{PerDoc{}}},
		{Embedder: fakeEmbed{}, Store: &fakeStore{derr: errors.New("x")}, Mode: Dense, Transforms: []QueryTransform{MultiQuery{LLM: l, N: 1}}},
	} {
		if _, err := bad.Search(ctx, "q", 5, nil); err == nil {
			t.Errorf("%s: expected error", bad.Describe())
		}
	}
	// HyDE queries embed as documents, so they do not provide the query vector MMR needs.
	h := &Pipeline{Embedder: fakeEmbed{}, Store: st, Mode: Dense, Transforms: []QueryTransform{HyDE{LLM: l}}, PreRerank: []Filter{MMR{Lambda: 0.5}}}
	if _, err := h.Search(ctx, "q", 5, nil); err == nil {
		t.Fatal("mmr without query vector")
	}
}
