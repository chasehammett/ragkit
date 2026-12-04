package retrieve

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/store"
)

type fakeStore struct {
	store.Store
	dense, lex   []core.Hit
	derr, lerr   error
	gotK         int
	gotFilter    core.Filter
	lexicalCalls int
}

func (f *fakeStore) VectorSearch(_ context.Context, _ []float32, k int, flt core.Filter) ([]core.Hit, error) {
	f.gotK, f.gotFilter = k, flt
	return clip(f.dense, k), f.derr
}

func (f *fakeStore) LexicalSearch(_ context.Context, _ string, k int, _ core.Filter) ([]core.Hit, error) {
	f.lexicalCalls++
	return clip(f.lex, k), f.lerr
}

func clip(h []core.Hit, k int) []core.Hit {
	out := append([]core.Hit(nil), h...)
	if len(out) > k {
		out = out[:k]
	}
	return out
}

func hits(names ...string) []core.Hit {
	var out []core.Hit
	for i, n := range names {
		out = append(out, core.Hit{Chunk: core.Chunk{ID: n, DocID: n, Text: "text " + n}, Score: float64(10 - i)})
	}
	return out
}

func names(h []core.Hit) []string {
	var out []string
	for _, x := range h {
		out = append(out, x.Chunk.ID)
	}
	return out
}

type fakeEmbed struct{ err error }

func (f fakeEmbed) Embed(_ context.Context, t []string, _ embed.Kind) ([][]float32, error) {
	return [][]float32{{1}}, f.err
}

type fakeRerank struct {
	scores map[string]float64
	err    error
	seen   []string
}

func (f *fakeRerank) Rerank(_ context.Context, _ string, docs []string) ([]float64, error) {
	f.seen = docs
	out := make([]float64, len(docs))
	for i, d := range docs {
		out[i] = f.scores[strings.TrimPrefix(d, "text ")]
	}
	return out, f.err
}

func TestModes(t *testing.T) {
	ctx := context.Background()
	st := &fakeStore{dense: hits("a", "b", "c"), lex: hits("c", "d", "a")}
	p := &Pipeline{Embedder: fakeEmbed{}, Store: st, Mode: Dense}
	r, err := p.Search(ctx, "q", 2, core.Filter{"x": "y"})
	if err != nil || !reflect.DeepEqual(names(r.Hits), []string{"a", "b"}) || st.gotK != 50 || st.gotFilter["x"] != "y" || st.lexicalCalls != 0 {
		t.Fatalf("dense: %v %v k=%d", names(r.Hits), err, st.gotK)
	}
	p.Mode = Lexical
	p.Embedder = nil
	r, _ = p.Search(ctx, "q", 2, nil)
	if !reflect.DeepEqual(names(r.Hits), []string{"c", "d"}) {
		t.Fatalf("lexical: %v", names(r.Hits))
	}
	p.Mode, p.Embedder = Hybrid, fakeEmbed{}
	r, _ = p.Search(ctx, "q", 4, nil)
	// a: 1/61+1/63, c: 1/63+1/61 (tie, a first seen), b: 1/62, d: 1/62 (b first seen)
	if !reflect.DeepEqual(names(r.Hits), []string{"a", "c", "b", "d"}) {
		t.Fatalf("hybrid: %v", names(r.Hits))
	}
	if r.Timing.Total <= 0 {
		t.Fatal("timing not recorded")
	}
}

func TestHybridCapsCandidates(t *testing.T) {
	st := &fakeStore{dense: hits("a", "b"), lex: hits("c", "d")}
	p := &Pipeline{Embedder: fakeEmbed{}, Store: st, Mode: Hybrid, Candidates: 3}
	r, _ := p.Search(context.Background(), "q", 10, nil)
	if len(r.Hits) != 4 {
		// k=10 > candidates, so n=10 and nothing is cut
		t.Fatalf("%v", names(r.Hits))
	}
	rr := &fakeRerank{scores: map[string]float64{}}
	p.Reranker = rr
	p.Search(context.Background(), "q", 1, nil)
	if len(rr.seen) != 3 {
		t.Fatalf("reranker should see Candidates=3 fused hits, saw %d", len(rr.seen))
	}
}

func TestRerankReorders(t *testing.T) {
	st := &fakeStore{dense: hits("a", "b", "c")}
	rr := &fakeRerank{scores: map[string]float64{"a": 0.1, "b": 0.2, "c": 0.9}}
	p := &Pipeline{Embedder: fakeEmbed{}, Store: st, Mode: Dense, Reranker: rr}
	r, err := p.Search(context.Background(), "q", 2, nil)
	if err != nil || !reflect.DeepEqual(names(r.Hits), []string{"c", "b"}) || r.Hits[0].Score != 0.9 {
		t.Fatalf("%v %v", names(r.Hits), err)
	}
	rr.err = errors.New("boom")
	if _, err := p.Search(context.Background(), "q", 2, nil); err == nil {
		t.Fatal("rerank error")
	}
}

func TestErrors(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	cases := map[string]*Pipeline{
		"no store":    {Mode: Dense, Embedder: fakeEmbed{}},
		"no embedder": {Mode: Hybrid, Store: &fakeStore{}},
		"bad mode":    {Mode: "x", Store: &fakeStore{}, Embedder: fakeEmbed{}},
		"embed err":   {Mode: Dense, Store: &fakeStore{}, Embedder: fakeEmbed{err: boom}},
		"dense err":   {Mode: Dense, Store: &fakeStore{derr: boom}, Embedder: fakeEmbed{}},
		"lex err":     {Mode: Hybrid, Store: &fakeStore{lerr: boom}, Embedder: fakeEmbed{}},
	}
	for name, p := range cases {
		if _, err := p.Search(ctx, "q", 3, nil); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if r, err := (&Pipeline{}).Search(ctx, "q", 0, nil); err != nil || r.Hits != nil {
		t.Fatal("k=0 should be a no-op")
	}
}

func TestParseMode(t *testing.T) {
	for _, s := range []string{"dense", "lexical", "hybrid"} {
		if m, err := ParseMode(s); err != nil || string(m) != s {
			t.Fatal(s)
		}
	}
	if _, err := ParseMode("bm25"); err == nil {
		t.Fatal("expected error")
	}
}

func TestRRFWeights(t *testing.T) {
	out := RRF(60, []float64{2}, hits("a", "b"), hits("b"))
	// a: 2/61 = .0328 ; b: 2/62 + 1/61 = .0486 (second list gets default weight 1)
	if !reflect.DeepEqual(names(out), []string{"b", "a"}) || math.Abs(out[0].Score-(2.0/62+1.0/61)) > 1e-12 {
		t.Fatalf("%v %v", names(out), out[0].Score)
	}
}

func scored(pairs ...any) []core.Hit {
	var out []core.Hit
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, core.Hit{Chunk: core.Chunk{ID: pairs[i].(string), Text: "text " + pairs[i].(string)}, Score: pairs[i+1].(float64)})
	}
	return out
}

func TestConvexHandComputed(t *testing.T) {
	dense := scored("a", 0.9, "b", 0.7, "c", 0.5) // norm: a=1, b=0.5, c=0
	lex := scored("c", 12.0, "d", 4.0)            // norm: c=1, d=0
	out := Convex(0.6, dense, lex)
	// a=.6, b=.3, c=0+.4=.4, d=0 (d first seen after c)
	want := map[string]float64{"a": 0.6, "b": 0.3, "c": 0.4, "d": 0}
	if !reflect.DeepEqual(names(out), []string{"a", "c", "b", "d"}) {
		t.Fatalf("%v", names(out))
	}
	for _, h := range out {
		if math.Abs(h.Score-want[h.Chunk.ID]) > 1e-12 {
			t.Errorf("%s=%v want %v", h.Chunk.ID, h.Score, want[h.Chunk.ID])
		}
	}
	// Equal scores in a list normalize to 1; empty lists are ignored.
	flat := Convex(0.5, scored("x", 3.0, "y", 3.0), nil)
	if flat[0].Score != 0.5 || flat[1].Score != 0.5 || flat[0].Chunk.ID != "x" {
		t.Fatalf("%+v", flat)
	}
}

func TestHybridConvexPipeline(t *testing.T) {
	st := &fakeStore{dense: scored("a", 0.9, "b", 0.1), lex: scored("b", 5.0, "c", 1.0)}
	p := &Pipeline{Embedder: fakeEmbed{}, Store: st, Mode: Hybrid, Fusion: FusionConvex, Alpha: 0.4}
	r, err := p.Search(context.Background(), "q", 3, nil)
	// a=.4, b=0+.6=.6, c=0
	if err != nil || !reflect.DeepEqual(names(r.Hits), []string{"b", "a", "c"}) {
		t.Fatalf("%v %v", names(r.Hits), err)
	}
}

func TestRerankHeadKeepsTail(t *testing.T) {
	st := &fakeStore{dense: hits("a", "b", "c", "d")}
	rr := &fakeRerank{scores: map[string]float64{"a": 0.1, "b": 0.9, "c": 0.99, "d": 0.5}}
	p := &Pipeline{Embedder: fakeEmbed{}, Store: st, Mode: Dense, Reranker: rr, RerankDepth: 2}
	r, err := p.Search(context.Background(), "q", 4, nil)
	if err != nil || !reflect.DeepEqual(names(r.Hits), []string{"b", "a", "c", "d"}) || len(rr.seen) != 2 {
		t.Fatalf("%v %v seen=%d", names(r.Hits), err, len(rr.seen))
	}
	// The tail keeps its order but moves onto the reranker's scale, just
	// below the lowest reranked score (a = 0.1).
	if r.Hits[2].Score >= 0.1 || r.Hits[3].Score >= r.Hits[2].Score || r.Hits[2].Score < 0.09 {
		t.Fatalf("tail scores %v %v", r.Hits[2].Score, r.Hits[3].Score)
	}
	// A post-rerank floor on the reranker's scale must not let unreranked
	// candidates through on their first-stage scores (8 and 7 here).
	p.PostRerank = []Filter{MinScore{Min: 0.2}}
	r, err = p.Search(context.Background(), "q", 4, nil)
	if err != nil || !reflect.DeepEqual(names(r.Hits), []string{"b"}) {
		t.Fatalf("floor 0.2 kept %v (%v)", names(r.Hits), err)
	}
	if _, err := RerankHead(context.Background(), shortRerank{}, "q", hits("a", "b"), 2); err == nil {
		t.Fatal("expected count mismatch error")
	}
}

type shortRerank struct{}

func (shortRerank) Rerank(context.Context, string, []string) ([]float64, error) {
	return []float64{1}, nil
}

func TestValidateAndDescribe(t *testing.T) {
	st := &fakeStore{}
	for _, p := range []*Pipeline{
		{Mode: Hybrid, Store: st, Embedder: fakeEmbed{}, Fusion: "max"},
		{Mode: Hybrid, Store: st, Embedder: fakeEmbed{}, Fusion: FusionConvex, Alpha: 1.5},
	} {
		if _, err := p.Search(context.Background(), "q", 1, nil); err == nil {
			t.Errorf("%+v: expected validation error", p)
		}
	}
	cases := map[string]*Pipeline{
		"dense cand=50":                              {Mode: Dense},
		"hybrid cand=20 rrf(k=10, w=2:1)":            {Mode: Hybrid, Candidates: 20, RRFK: 10, DenseWeight: 2},
		"hybrid cand=50 convex(alpha=0.60) + bge@20": {Mode: Hybrid, Fusion: FusionConvex, Alpha: 0.6, Reranker: &fakeRerank{}, RerankerName: "bge", RerankDepth: 20},
		"lexical cand=50 + reranker@50":              {Mode: Lexical, Reranker: &fakeRerank{}},
	}
	for want, p := range cases {
		if got := p.Describe(); got != want {
			t.Errorf("got %q want %q", got, want)
		}
	}
}
