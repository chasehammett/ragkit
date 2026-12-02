// Package assemble turns ranked chunks into the context an LLM is given:
// optional sentence-level compression, a token budget, and an ordering that
// suits how LLMs read long inputs.
package assemble

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/rerank"
)

// Order selects passage order in the assembled context.
type Order string

const (
	// ByRank keeps the retrieval order: best first.
	ByRank Order = "rank"
	// Edges puts the strongest passages at the start and end and the weakest
	// in the middle. LLMs use information at the edges of a long context
	// more reliably than in the middle (Liu et al. 2023, "Lost in the
	// Middle: How Language Models Use Long Contexts").
	Edges Order = "edges"
)

// Builder assembles context.
type Builder struct {
	// MaxTokens caps the context size (estimated as words x 4/3). 0 = no cap.
	MaxTokens int
	Order     Order
	// Compress, if set, keeps only the sentences of each passage that the
	// compressor scores as relevant.
	Compress *Compressor
}

// Compressor scores every sentence of every passage against the query with
// a cross-encoder in one call and keeps the sentences scoring at least Min,
// in their original order. A passage left with no sentences is dropped.
type Compressor struct {
	Reranker rerank.Reranker
	Min      float64
}

// Passage is one numbered source in the context.
type Passage struct {
	N       int     `json:"n"`
	ChunkID string  `json:"chunk_id"`
	DocID   string  `json:"doc_id"`
	Title   string  `json:"title"`
	Text    string  `json:"text"`
	Score   float64 `json:"score"`
	Tokens  int     `json:"tokens"`
}

// Context is the assembled result.
type Context struct {
	Passages []Passage `json:"passages"`
	Tokens   int       `json:"tokens"`
	Dropped  int       `json:"dropped"` // passages removed by compression or the budget
}

// Text renders the context as numbered sources for a prompt.
func (c Context) Text() string {
	var b strings.Builder
	for _, p := range c.Passages {
		fmt.Fprintf(&b, "[%d] %s\n%s\n\n", p.N, p.Title, p.Text)
	}
	return strings.TrimSpace(b.String())
}

// EstimateTokens approximates BPE tokens for English text (about 0.75 words per token).
func EstimateTokens(s string) int {
	return int(math.Ceil(float64(len(strings.Fields(s))) * 4 / 3))
}

var sentenceEnd = regexp.MustCompile(`[.!?]["')\]]?\s+`)

// Sentences splits text into sentences on terminal punctuation followed by
// whitespace. It is deliberately simple; abbreviations like "e.g. " will
// split, which errs toward smaller units.
func Sentences(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var out []string
	last := 0
	for _, loc := range sentenceEnd.FindAllStringIndex(text, -1) {
		if s := strings.TrimSpace(text[last:loc[1]]); s != "" {
			out = append(out, s)
		}
		last = loc[1]
	}
	if s := strings.TrimSpace(text[last:]); s != "" {
		out = append(out, s)
	}
	return out
}

// Build assembles hits (already ranked) into a context.
func (b Builder) Build(ctx context.Context, query string, hits []core.Hit) (Context, error) {
	texts := make([]string, len(hits))
	for i, h := range hits {
		texts[i] = h.Chunk.Text
	}
	if b.Compress != nil && len(hits) > 0 {
		var err error
		if texts, err = b.Compress.compress(ctx, query, texts); err != nil {
			return Context{}, err
		}
	}
	var c Context
	var kept []Passage
	for i, h := range hits {
		if strings.TrimSpace(texts[i]) == "" {
			c.Dropped++
			continue
		}
		p := Passage{ChunkID: h.Chunk.ID, DocID: h.Chunk.DocID, Title: h.Chunk.Title, Text: texts[i], Score: h.Score}
		p.Tokens = EstimateTokens(p.Title + " " + p.Text)
		if b.MaxTokens > 0 && c.Tokens+p.Tokens > b.MaxTokens {
			c.Dropped++
			continue
		}
		c.Tokens += p.Tokens
		kept = append(kept, p)
	}
	if b.Order == Edges {
		kept = edges(kept)
	}
	for i := range kept {
		kept[i].N = i + 1
	}
	c.Passages = kept
	return c, nil
}

func (c *Compressor) compress(ctx context.Context, query string, texts []string) ([]string, error) {
	var all []string
	owner := []int{}
	for i, t := range texts {
		for _, s := range Sentences(t) {
			all = append(all, s)
			owner = append(owner, i)
		}
	}
	if len(all) == 0 {
		return texts, nil
	}
	scores, err := c.Reranker.Rerank(ctx, query, all)
	if err != nil {
		return nil, fmt.Errorf("assemble: compress: %w", err)
	}
	if len(scores) != len(all) {
		return nil, fmt.Errorf("assemble: compress: got %d scores for %d sentences", len(scores), len(all))
	}
	kept := make([][]string, len(texts))
	for j, s := range all {
		if scores[j] >= c.Min {
			kept[owner[j]] = append(kept[owner[j]], s)
		}
	}
	out := make([]string, len(texts))
	for i := range texts {
		out[i] = strings.Join(kept[i], " ")
	}
	return out, nil
}

// edges reorders ranked passages 1..n as 1, 3, 5, ..., 6, 4, 2.
func edges(ps []Passage) []Passage {
	out := make([]Passage, 0, len(ps))
	for i := 0; i < len(ps); i += 2 {
		out = append(out, ps[i])
	}
	start := len(ps) - 1
	if start%2 == 0 {
		start--
	}
	for i := start; i >= 1; i -= 2 {
		out = append(out, ps[i])
	}
	return out
}
