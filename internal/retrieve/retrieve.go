// Package retrieve composes first-stage retrieval (dense, lexical, or a
// hybrid of both fused with Reciprocal Rank Fusion) with optional
// cross-encoder reranking.
package retrieve

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/rerank"
	"github.com/chasehammett/ragkit/internal/store"
)

// Mode selects first-stage retrieval.
type Mode string

const (
	Dense   Mode = "dense"
	Lexical Mode = "lexical"
	Hybrid  Mode = "hybrid"
)

// ParseMode validates a mode string.
func ParseMode(s string) (Mode, error) {
	switch m := Mode(s); m {
	case Dense, Lexical, Hybrid:
		return m, nil
	}
	return "", fmt.Errorf("retrieve: unknown mode %q (want dense, lexical, or hybrid)", s)
}

// Pipeline is one retrieval configuration.
type Pipeline struct {
	Name     string
	Embedder embed.Embedder // required for Dense and Hybrid
	Store    store.Store
	Reranker rerank.Reranker // nil disables reranking
	// RerankerName labels the reranker in reports (e.g. the model ID).
	RerankerName string
	Mode         Mode

	// Candidates is how many results each first-stage retriever returns. Default 50.
	Candidates int
	// RerankDepth is how many fused candidates the reranker rescores. The
	// rest follow in first-stage order. Default: Candidates.
	RerankDepth int

	// Fusion combines dense and lexical lists in Hybrid mode: FusionRRF
	// (default) or FusionConvex.
	Fusion Fusion
	// RRFK is the Reciprocal Rank Fusion constant. Default 60 (Cormack et al. 2009).
	RRFK float64
	// DenseWeight and LexicalWeight scale each list's RRF contribution. Default 1 each.
	DenseWeight, LexicalWeight float64
	// Alpha is the dense weight for FusionConvex: alpha*dense + (1-alpha)*lexical
	// on per-query min-max normalized scores. Default 0.5.
	Alpha float64
}

// Fusion selects how hybrid lists are combined.
type Fusion string

const (
	// FusionRRF combines by rank only.
	FusionRRF Fusion = "rrf"
	// FusionConvex combines normalized scores; tuned convex combinations often
	// beat RRF (Bruch, Gai, Ingber 2023, "An Analysis of Fusion Functions for
	// Hybrid Retrieval").
	FusionConvex Fusion = "convex"
)

// Timing breaks down where a query spent its time.
type Timing struct {
	Embed    time.Duration `json:"embed_ns"`
	Retrieve time.Duration `json:"retrieve_ns"`
	Rerank   time.Duration `json:"rerank_ns"`
	Total    time.Duration `json:"total_ns"`
}

// Result is ranked hits plus timing.
type Result struct {
	Hits   []core.Hit `json:"hits"`
	Timing Timing     `json:"timing"`
}

func (p *Pipeline) defaults() Pipeline {
	q := *p
	if q.Candidates <= 0 {
		q.Candidates = 50
	}
	if q.RRFK <= 0 {
		q.RRFK = 60
	}
	if q.DenseWeight == 0 {
		q.DenseWeight = 1
	}
	if q.LexicalWeight == 0 {
		q.LexicalWeight = 1
	}
	if q.Fusion == "" {
		q.Fusion = FusionRRF
	}
	if q.Alpha == 0 {
		q.Alpha = 0.5
	}
	if q.RerankDepth <= 0 {
		q.RerankDepth = q.Candidates
	}
	return q
}

func (p Pipeline) validate() error {
	if _, err := ParseMode(string(p.Mode)); err != nil {
		return err
	}
	switch p.Fusion {
	case FusionRRF, FusionConvex:
	default:
		return fmt.Errorf("retrieve: unknown fusion %q (want rrf or convex)", p.Fusion)
	}
	if p.Alpha < 0 || p.Alpha > 1 {
		return fmt.Errorf("retrieve: alpha %v outside [0, 1]", p.Alpha)
	}
	return nil
}

// Describe is a one-line summary of the effective configuration.
func (p *Pipeline) Describe() string {
	c := p.defaults()
	d := fmt.Sprintf("%s cand=%d", c.Mode, c.Candidates)
	if c.Mode == Hybrid {
		if c.Fusion == FusionConvex {
			d += fmt.Sprintf(" convex(alpha=%.2f)", c.Alpha)
		} else {
			d += fmt.Sprintf(" rrf(k=%g, w=%g:%g)", c.RRFK, c.DenseWeight, c.LexicalWeight)
		}
	}
	if c.Reranker != nil {
		name := c.RerankerName
		if name == "" {
			name = "reranker"
		}
		d += fmt.Sprintf(" + %s@%d", name, c.RerankDepth)
	}
	return d
}

// Search returns the top k chunks for query.
func (p *Pipeline) Search(ctx context.Context, query string, k int, f core.Filter) (Result, error) {
	cfg := p.defaults()
	start := time.Now()
	var res Result
	if k <= 0 {
		return res, nil
	}
	if cfg.Store == nil {
		return res, fmt.Errorf("retrieve: pipeline %q has no store", cfg.Name)
	}
	if cfg.Mode != Lexical && cfg.Embedder == nil {
		return res, fmt.Errorf("retrieve: mode %q needs an embedder", cfg.Mode)
	}
	if err := cfg.validate(); err != nil {
		return res, err
	}
	n := max(cfg.Candidates, k)

	var dense, lex []core.Hit
	var denseErr, lexErr error
	var wg sync.WaitGroup
	if cfg.Mode != Lexical {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.Now()
			vecs, err := cfg.Embedder.Embed(ctx, []string{query}, embed.Query)
			res.Timing.Embed = time.Since(t)
			if err != nil {
				denseErr = err
				return
			}
			dense, denseErr = cfg.Store.VectorSearch(ctx, vecs[0], n, f)
		}()
	}
	if cfg.Mode != Dense {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lex, lexErr = cfg.Store.LexicalSearch(ctx, query, n, f)
		}()
	}
	wg.Wait()
	if denseErr != nil {
		return res, denseErr
	}
	if lexErr != nil {
		return res, lexErr
	}
	res.Timing.Retrieve = time.Since(start) - res.Timing.Embed

	var cands []core.Hit
	switch cfg.Mode {
	case Dense:
		cands = dense
	case Lexical:
		cands = lex
	case Hybrid:
		if cfg.Fusion == FusionConvex {
			cands = Convex(cfg.Alpha, dense, lex)
		} else {
			cands = RRF(cfg.RRFK, []float64{cfg.DenseWeight, cfg.LexicalWeight}, dense, lex)
		}
		if len(cands) > n {
			cands = cands[:n]
		}
	}

	if cfg.Reranker != nil && len(cands) > 0 {
		t := time.Now()
		var err error
		cands, err = RerankHead(ctx, cfg.Reranker, query, cands, cfg.RerankDepth)
		if err != nil {
			return res, err
		}
		res.Timing.Rerank = time.Since(t)
	}

	if len(cands) > k {
		cands = cands[:k]
	}
	res.Hits = cands
	res.Timing.Total = time.Since(start)
	return res, nil
}

// RerankHead rescores the first depth candidates with r and sorts them by
// the new score; candidates past depth keep their first-stage order and
// score after the reranked head (their scores are on a different scale).
func RerankHead(ctx context.Context, r rerank.Reranker, query string, cands []core.Hit, depth int) ([]core.Hit, error) {
	head := cands[:min(depth, len(cands))]
	docs := make([]string, len(head))
	for i, h := range head {
		docs[i] = h.Chunk.EmbedText()
	}
	scores, err := r.Rerank(ctx, query, docs)
	if err != nil {
		return nil, err
	}
	if len(scores) != len(head) {
		return nil, fmt.Errorf("retrieve: reranker returned %d scores for %d candidates", len(scores), len(head))
	}
	out := append([]core.Hit(nil), cands...)
	for i := range head {
		out[i].Score = scores[i]
	}
	sort.SliceStable(out[:len(head)], func(i, j int) bool { return out[i].Score > out[j].Score })
	return out, nil
}

// Convex fuses a dense and a lexical list as alpha*norm(dense) +
// (1-alpha)*norm(lexical), where norm is per-query min-max scaling to [0,1]
// and a chunk missing from a list contributes 0 from it.
func Convex(alpha float64, dense, lex []core.Hit) []core.Hit {
	type acc struct {
		hit   core.Hit
		score float64
		first int
	}
	byID := map[string]*acc{}
	order := 0
	add := func(list []core.Hit, w float64) {
		if len(list) == 0 {
			return
		}
		lo, hi := list[0].Score, list[0].Score
		for _, h := range list {
			lo, hi = min(lo, h.Score), max(hi, h.Score)
		}
		for _, h := range list {
			norm := 1.0
			if hi > lo {
				norm = (h.Score - lo) / (hi - lo)
			}
			a, ok := byID[h.Chunk.ID]
			if !ok {
				a = &acc{hit: h, first: order}
				order++
				byID[h.Chunk.ID] = a
			}
			a.score += w * norm
		}
	}
	add(dense, alpha)
	add(lex, 1-alpha)
	all := make([]*acc, 0, len(byID))
	for _, a := range byID {
		all = append(all, a)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].score != all[j].score {
			return all[i].score > all[j].score
		}
		return all[i].first < all[j].first
	})
	out := make([]core.Hit, len(all))
	for i, a := range all {
		out[i] = a.hit
		out[i].Score = a.score
	}
	return out
}

// RRF fuses ranked lists: score(d) = sum_i w_i / (k + rank_i(d)), rank from 1.
// It ignores raw scores, which is the point: BM25 and cosine scores live on
// incomparable scales, but ranks do not.
func RRF(k float64, weights []float64, lists ...[]core.Hit) []core.Hit {
	type acc struct {
		hit   core.Hit
		score float64
		first int // order of first appearance, for stable ties
	}
	byID := map[string]*acc{}
	order := 0
	for li, list := range lists {
		w := 1.0
		if li < len(weights) {
			w = weights[li]
		}
		for rank, h := range list {
			a, ok := byID[h.Chunk.ID]
			if !ok {
				a = &acc{hit: h, first: order}
				order++
				byID[h.Chunk.ID] = a
			}
			a.score += w / (k + float64(rank+1))
		}
	}
	all := make([]*acc, 0, len(byID))
	for _, a := range byID {
		all = append(all, a)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].score != all[j].score {
			return all[i].score > all[j].score
		}
		return all[i].first < all[j].first
	})
	out := make([]core.Hit, len(all))
	for i, a := range all {
		out[i] = a.hit
		out[i].Score = a.score
	}
	return out
}
