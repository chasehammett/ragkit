package server

import (
	"context"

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

// Answer is a grounded response with the context it was given.
type Answer struct {
	Answer  string             `json:"answer"`
	Sources []assemble.Passage `json:"sources"`
	Timing  retrieve.Timing    `json:"timing"`
	Tokens  int                `json:"context_tokens"`
}

// Ask retrieves k chunks, assembles them into a context with b (nil = all
// hits in rank order, no budget), and asks the LLM to answer from it with
// citations. If nothing survives retrieval and assembly, it returns
// NotFound without an LLM call.
func Ask(ctx context.Context, p *retrieve.Pipeline, c llm.Completer, b *assemble.Builder, question string, k int, f core.Filter) (Answer, error) {
	res, err := p.Search(ctx, question, k, f)
	if err != nil {
		return Answer{}, err
	}
	if b == nil {
		b = &assemble.Builder{}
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
	return out, nil
}
