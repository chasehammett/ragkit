package retrieve

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/lexical"
	"github.com/chasehammett/ragkit/internal/llm"
	"github.com/chasehammett/ragkit/internal/store"
)

// Query is one search request after pre-retrieval. The two legs can differ:
// HyDE embeds a generated passage but keeps the user's words for keyword
// search; RM3 expands only the keyword leg.
type Query struct {
	Lexical   string     `json:"lexical"`
	Dense     string     `json:"dense"`
	DenseKind embed.Kind `json:"-"` // Query normally; Document when Dense is passage-like (HyDE)
	Origin    string     `json:"origin"`
}

// QueryTransform rewrites or expands a query. It may return several queries
// (multi-query); returning the input unchanged is valid.
type QueryTransform interface {
	Transform(ctx context.Context, q Query) ([]Query, error)
	String() string
}

// ApplyTransforms runs transforms in order over the raw query. Each
// transform applies to every query the previous ones produced. Duplicates
// are removed.
func ApplyTransforms(ctx context.Context, ts []QueryTransform, raw string) ([]Query, error) {
	qs := []Query{{Lexical: raw, Dense: raw, DenseKind: embed.Query, Origin: "original"}}
	for _, t := range ts {
		var next []Query
		for _, q := range qs {
			out, err := t.Transform(ctx, q)
			if err != nil {
				return nil, fmt.Errorf("retrieve: %s: %w", t, err)
			}
			next = append(next, out...)
		}
		qs = dedupeQueries(next)
		if len(qs) == 0 {
			return nil, fmt.Errorf("retrieve: %s produced no queries", t)
		}
	}
	return qs, nil
}

func dedupeQueries(qs []Query) []Query {
	seen := map[string]bool{}
	var out []Query
	for _, q := range qs {
		key := fmt.Sprintf("%d\x00%s\x00%s", q.DenseKind, q.Lexical, q.Dense)
		if !seen[key] {
			seen[key] = true
			out = append(out, q)
		}
	}
	return out
}

// RM3 is pseudo-relevance feedback (Lavrenko and Croft 2001; Abdul-Jaleel et
// al. 2004): assume the top keyword hits are relevant, find the terms that
// characterize them, and add those terms to the keyword query. A term's
// weight is sum over feedback docs of P(term|doc) * P(doc|query), with
// P(doc|query) from normalized retrieval scores, as in Anserini's RM3.
// Stopwords are already removed by the tokenizer. It needs no model and no
// labels, works with any store, and only changes the lexical leg.
type RM3 struct {
	Store        store.Store
	FeedbackDocs int     // top hits treated as relevant; default 10
	Terms        int     // expansion terms added; default 10
	OrigWeight   float64 // weight of the original query vs expansion, 0..1; default 0.5
}

func (r RM3) String() string {
	return fmt.Sprintf("rm3(fb=%d,terms=%d,w=%.2f)", r.fb(), r.terms(), r.w())
}

func (r RM3) fb() int {
	if r.FeedbackDocs <= 0 {
		return 10
	}
	return r.FeedbackDocs
}

func (r RM3) terms() int {
	if r.Terms <= 0 {
		return 10
	}
	return r.Terms
}

func (r RM3) w() float64 {
	if r.OrigWeight <= 0 || r.OrigWeight > 1 {
		return 0.5
	}
	return r.OrigWeight
}

// Transform implements QueryTransform. The expanded keyword query encodes
// weights by repetition, which BM25 reads as query-term frequency.
func (r RM3) Transform(ctx context.Context, q Query) ([]Query, error) {
	fb, err := r.Store.LexicalSearch(ctx, q.Lexical, r.fb(), nil)
	if err != nil {
		return nil, err
	}
	if len(fb) == 0 {
		return []Query{q}, nil
	}
	// Document weights: retrieval scores normalized to sum to 1.
	var total float64
	for _, h := range fb {
		total += h.Score
	}
	orig := map[string]bool{}
	for _, t := range lexical.Tokenize(q.Lexical) {
		orig[t] = true
	}
	weights := map[string]float64{}
	for _, h := range fb {
		toks := lexical.Tokenize(h.Chunk.EmbedText())
		if len(toks) == 0 || total == 0 {
			continue
		}
		pd := h.Score / total
		tf := map[string]int{}
		for _, t := range toks {
			tf[t]++
		}
		for t, c := range tf {
			if orig[t] || len(t) < 3 {
				continue
			}
			weights[t] += pd * float64(c) / float64(len(toks))
		}
	}
	type tw struct {
		t string
		w float64
	}
	var cand []tw
	for t, w := range weights {
		cand = append(cand, tw{t, w})
	}
	sort.Slice(cand, func(i, j int) bool {
		if cand[i].w != cand[j].w {
			return cand[i].w > cand[j].w
		}
		return cand[i].t < cand[j].t
	})
	if len(cand) > r.terms() {
		cand = cand[:r.terms()]
	}
	// Repeat the original query so it carries OrigWeight of the total
	// query-term mass against the expansion terms (one occurrence each).
	reps := 1
	if len(cand) > 0 {
		origN := max(len(orig), 1)
		reps = max(1, int(math.Round(r.w()/(1-r.w()+1e-9)*float64(len(cand))/float64(origN))))
	}
	var b strings.Builder
	for range reps {
		b.WriteString(q.Lexical)
		b.WriteString(" ")
	}
	for _, c := range cand {
		b.WriteString(c.t)
		b.WriteString(" ")
	}
	out := q
	out.Lexical = strings.TrimSpace(b.String())
	out.Origin = q.Origin + "+rm3"
	return []Query{out}, nil
}

// Rewrite asks an LLM to turn the user's question into a search query
// (dropping chit-chat, resolving vague wording). Both legs use the rewrite.
type Rewrite struct{ LLM llm.Completer }

func (Rewrite) String() string { return "llm-rewrite" }

const rewritePrompt = `Rewrite the user's text as a concise search query for a scientific literature search engine.
Keep every technical term, name, and number. Do not answer it. Output only the query.`

// Transform implements QueryTransform.
func (r Rewrite) Transform(ctx context.Context, q Query) ([]Query, error) {
	out, err := r.LLM.Complete(ctx, rewritePrompt, q.Lexical)
	if err != nil {
		return nil, err
	}
	out = firstLine(out)
	if out == "" {
		return []Query{q}, nil
	}
	return []Query{{Lexical: out, Dense: out, DenseKind: embed.Query, Origin: q.Origin + "+rewrite"}}, nil
}

// MultiQuery asks an LLM for N alternative phrasings and searches all of
// them plus the original; results are fused with RRF. It targets vocabulary
// mismatch: documents that use different words for the same idea.
type MultiQuery struct {
	LLM llm.Completer
	N   int // paraphrases; default 3
}

func (m MultiQuery) String() string { return fmt.Sprintf("multi-query(n=%d)", m.n()) }

func (m MultiQuery) n() int {
	if m.N <= 0 {
		return 3
	}
	return m.N
}

// Transform implements QueryTransform.
func (m MultiQuery) Transform(ctx context.Context, q Query) ([]Query, error) {
	prompt := fmt.Sprintf(`Write %d different search queries that would find documents relevant to the user's text.
Use different wording and synonyms in each. Output one query per line, no numbering.`, m.n())
	out, err := m.LLM.Complete(ctx, prompt, q.Lexical)
	if err != nil {
		return nil, err
	}
	qs := []Query{q}
	seen := map[string]bool{strings.ToLower(q.Lexical): true}
	for _, line := range strings.Split(out, "\n") {
		line = cleanLine(line)
		if line == "" || seen[strings.ToLower(line)] {
			continue
		}
		seen[strings.ToLower(line)] = true
		qs = append(qs, Query{Lexical: line, Dense: line, DenseKind: embed.Query, Origin: q.Origin + "+paraphrase"})
		if len(qs) == m.n()+1 {
			break
		}
	}
	return qs, nil
}

// HyDE (Gao et al. 2022, "Precise Zero-Shot Dense Retrieval without
// Relevance Labels") asks an LLM to write a passage that would answer the
// query, then embeds that passage instead of the question. Answers look more
// like documents than questions do, so they land closer in embedding space.
// The passage may contain invented facts; it is only used to search, never
// shown. The keyword leg keeps the original query.
type HyDE struct{ LLM llm.Completer }

func (HyDE) String() string { return "hyde" }

const hydePrompt = `Write a short passage from a scientific abstract that directly addresses the user's text.
2-3 sentences. No preamble.`

// Transform implements QueryTransform.
func (h HyDE) Transform(ctx context.Context, q Query) ([]Query, error) {
	out, err := h.LLM.Complete(ctx, hydePrompt, q.Lexical)
	if err != nil {
		return nil, err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return []Query{q}, nil
	}
	return []Query{{Lexical: q.Lexical, Dense: out, DenseKind: embed.Document, Origin: q.Origin + "+hyde"}}, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return cleanLine(s)
}

var listMarker = regexp.MustCompile(`^\s*(?:[-*•]|\d{1,2}[.)])\s+`)

// cleanLine strips list markers ("1. ", "- ") and quotes models like to add,
// without touching a leading number that is part of the query ("5% of ...").
func cleanLine(s string) string {
	s = listMarker.ReplaceAllString(strings.TrimSpace(s), "")
	return strings.Trim(strings.TrimSpace(s), "\"'`")
}
