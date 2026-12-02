package retrieve

import (
	"context"
	"fmt"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
)

// State is what post-retrieval filters know about the request.
type State struct {
	Query    string
	QueryVec []float32 // nil in lexical-only mode
}

// Filter reorders or drops candidates after retrieval or after reranking.
type Filter interface {
	Apply(ctx context.Context, st State, hits []core.Hit) ([]core.Hit, error)
	String() string
}

// ApplyFilters runs filters in order.
func ApplyFilters(ctx context.Context, fs []Filter, st State, hits []core.Hit) ([]core.Hit, error) {
	var err error
	for _, f := range fs {
		if hits, err = f.Apply(ctx, st, hits); err != nil {
			return nil, fmt.Errorf("retrieve: %s: %w", f, err)
		}
	}
	return hits, nil
}

// MinScore drops hits scoring below Min. Scores are whatever the previous
// stage produced (fusion scores before reranking, cross-encoder logits
// after), so a threshold must be chosen for a specific stage and model.
// After reranking, an empty result is the pipeline's way of saying "nothing
// relevant": the caller can decline to answer instead of guessing.
type MinScore struct{ Min float64 }

func (m MinScore) String() string { return fmt.Sprintf("min-score(%g)", m.Min) }

// Apply implements Filter.
func (m MinScore) Apply(_ context.Context, _ State, hits []core.Hit) ([]core.Hit, error) {
	out := hits[:0:0]
	for _, h := range hits {
		if h.Score >= m.Min {
			out = append(out, h)
		}
	}
	return out, nil
}

// PerDoc keeps at most Max chunks from any one document, so one long
// document cannot crowd out others. Order is preserved.
type PerDoc struct{ Max int }

func (p PerDoc) String() string { return fmt.Sprintf("per-doc(%d)", p.Max) }

// Apply implements Filter.
func (p PerDoc) Apply(_ context.Context, _ State, hits []core.Hit) ([]core.Hit, error) {
	if p.Max <= 0 {
		return nil, fmt.Errorf("max must be >= 1")
	}
	count := map[string]int{}
	out := hits[:0:0]
	for _, h := range hits {
		if count[h.Chunk.DocID] < p.Max {
			count[h.Chunk.DocID]++
			out = append(out, h)
		}
	}
	return out, nil
}

// MMR is Maximal Marginal Relevance (Carbonell and Goldstein 1998). It
// re-selects the top K one at a time, each time picking the candidate that
// maximizes
//
//	Lambda * sim(query, d) - (1 - Lambda) * max sim(d, already selected)
//
// so near-duplicate chunks stop filling the context. Lambda=1 is pure
// relevance; lower values trade relevance for diversity. Candidates past K
// follow in their original order. Needs chunk embeddings on the hits (the
// Memory store returns them) and a query vector.
type MMR struct {
	Lambda float64
	K      int // how many to re-select; default 10
}

func (m MMR) String() string { return fmt.Sprintf("mmr(lambda=%.2f,k=%d)", m.Lambda, m.k()) }

func (m MMR) k() int {
	if m.K <= 0 {
		return 10
	}
	return m.K
}

// Apply implements Filter.
func (m MMR) Apply(_ context.Context, st State, hits []core.Hit) ([]core.Hit, error) {
	if m.Lambda < 0 || m.Lambda > 1 {
		return nil, fmt.Errorf("lambda %v outside [0, 1]", m.Lambda)
	}
	if len(hits) == 0 {
		return hits, nil
	}
	if st.QueryVec == nil {
		return nil, fmt.Errorf("needs a query embedding (dense or hybrid mode)")
	}
	for _, h := range hits {
		if len(h.Chunk.Embedding) != len(st.QueryVec) {
			return nil, fmt.Errorf("chunk %s has no embedding of the query's dimension", h.Chunk.ID)
		}
	}
	rel := make([]float64, len(hits))
	for i, h := range hits {
		rel[i] = float64(embed.Dot(st.QueryVec, h.Chunk.Embedding))
	}
	k := min(m.k(), len(hits))
	picked := make([]bool, len(hits))
	maxSim := make([]float64, len(hits)) // max similarity to anything selected so far
	out := make([]core.Hit, 0, len(hits))
	for len(out) < k {
		best, bestScore := -1, 0.0
		for i := range hits {
			if picked[i] {
				continue
			}
			score := m.Lambda*rel[i] - (1-m.Lambda)*maxSim[i]
			if best < 0 || score > bestScore {
				best, bestScore = i, score
			}
		}
		picked[best] = true
		out = append(out, hits[best])
		for i := range hits {
			if !picked[i] {
				s := float64(embed.Dot(hits[i].Chunk.Embedding, hits[best].Chunk.Embedding))
				if len(out) == 1 || s > maxSim[i] {
					maxSim[i] = s
				}
			}
		}
	}
	for i := range hits {
		if !picked[i] {
			out = append(out, hits[i])
		}
	}
	return out, nil
}
