package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/llm"
	"github.com/chasehammett/ragkit/internal/retrieve"
)

const answerSystem = `Answer the question using only the numbered sources.
Cite every claim with the source number in brackets, like [2].
If the sources do not contain the answer, say you could not find it in the provided documents. Do not guess.`

// Answer is a grounded response with the sources it was given.
type Answer struct {
	Answer  string          `json:"answer"`
	Sources []core.Hit      `json:"sources"`
	Timing  retrieve.Timing `json:"timing"`
}

// Ask retrieves k chunks and asks the LLM to answer from them with citations.
func Ask(ctx context.Context, p *retrieve.Pipeline, c llm.Completer, question string, k int, f core.Filter) (Answer, error) {
	res, err := p.Search(ctx, question, k, f)
	if err != nil {
		return Answer{}, err
	}
	var b strings.Builder
	for i, h := range res.Hits {
		fmt.Fprintf(&b, "[%d] %s\n%s\n\n", i+1, h.Chunk.Title, h.Chunk.Text)
	}
	fmt.Fprintf(&b, "Question: %s", question)
	text, err := c.Complete(ctx, answerSystem, b.String())
	if err != nil {
		return Answer{}, err
	}
	return Answer{Answer: text, Sources: res.Hits, Timing: res.Timing}, nil
}
