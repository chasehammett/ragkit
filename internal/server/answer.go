package server

import (
	"context"
	"strings"

	"github.com/chasehammett/ragkit/internal/assemble"
	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/llm"
	"github.com/chasehammett/ragkit/internal/retrieve"
)

const answerSystem = `Answer the question using only the numbered sources.
Cite every claim with the source number in brackets, like [2].
If the sources do not contain the answer, say you could not find it in the provided documents. Do not guess.`

// NotFound is returned, without calling the LLM, when retrieval leaves no
// passages (for example because a post-rerank MinScore filtered them all).
const NotFound = "I could not find this in the provided documents."

// DefaultContextTokens is the context budget Ask uses when given no
// builder. Without one, k up to 100 could send about 27k tokens unchecked.
const DefaultContextTokens = 4000

// Answer is a grounded response with the context it was given.
type Answer struct {
	Answer  string             `json:"answer"`
	Sources []assemble.Passage `json:"sources"`
	Timing  retrieve.Timing    `json:"timing"`
	Tokens  int                `json:"context_tokens"`
	// Citations are the source numbers the answer cites that exist.
	Citations []int `json:"citations"`
	// InvalidCitations are cited numbers with no such source.
	InvalidCitations []int `json:"invalid_citations,omitempty"`
	// Uncited is true when the answer cites nothing and is not a refusal.
	Uncited bool `json:"uncited,omitempty"`
}

// Ask retrieves k chunks, assembles them into a context with b (nil =
// rank order with a DefaultContextTokens budget), and asks the LLM to
// answer from it with citations. If nothing survives retrieval and
// assembly, it returns NotFound without an LLM call. The answer's
// citations are checked against the sources it was given.
func Ask(ctx context.Context, p *retrieve.Pipeline, c llm.Completer, b *assemble.Builder, question string, k int, f core.Filter) (Answer, error) {
	res, err := p.Search(ctx, question, k, f)
	if err != nil {
		return Answer{}, err
	}
	if b == nil {
		b = &assemble.Builder{MaxTokens: DefaultContextTokens}
	}
	cx, err := b.Build(ctx, question, res.Hits)
	if err != nil {
		return Answer{}, err
	}
	out := Answer{Sources: cx.Passages, Timing: res.Timing, Tokens: cx.Tokens}
	if len(cx.Passages) == 0 {
		out.Answer = NotFound
		return out, nil
	}
	text, err := c.Complete(ctx, answerSystem, cx.Text()+"\n\nQuestion: "+question)
	if err != nil {
		return Answer{}, err
	}
	out.Answer = text
	out.Citations, out.InvalidCitations = assemble.Citations(text, len(cx.Passages))
	out.Uncited = len(out.Citations) == 0 && !IsRefusal(text)
	return out, nil
}

// IsRefusal reports whether an answer says the documents do not contain it.
func IsRefusal(answer string) bool {
	a := strings.ToLower(answer)
	for _, p := range []string{"could not find", "couldn't find", "cannot find", "can't find", "not in the provided", "do not contain", "don't contain", "does not contain"} {
		if strings.Contains(a, p) {
			return true
		}
	}
	return false
}
