package eval

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"

	"github.com/chasehammett/ragkit/internal/chunk"
	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/llm"
)

// SynthOptions control synthetic test-set generation.
type SynthOptions struct {
	N        int // queries to generate
	Seed     uint64
	Workers  int
	Splitter chunk.Splitter
	MinWords int // skip passages shorter than this; default 40
}

const synthSystem = `You write search queries for evaluating a retrieval system.
Given a passage, write ONE question a real user might type that this passage answers.
Rules:
- The question must be answerable from the passage alone.
- Paraphrase. Do not copy distinctive phrases, names of sections, or long spans from the passage.
- Do not mention "the passage", "the text", or "the document".
- Output only the question, no preamble or quotes.`

// Synthesize builds queries and qrels from a corpus with no labels by asking
// an LLM to write a question for randomly sampled passages. Each query's
// single relevant document is its source document.
//
// Caveats, so the numbers are read correctly: there is exactly one judged
// positive per query, so other documents that also answer it count as
// misses (scores are a lower bound); and LLM questions skew toward the
// passage's vocabulary, which flatters lexical retrieval. Use it to compare
// configurations on your own data, and spot-check a sample of questions.
func Synthesize(ctx context.Context, c llm.Completer, corpus []core.Document, opt SynthOptions) (map[string]string, map[string]Qrels, error) {
	if opt.N <= 0 {
		return nil, nil, fmt.Errorf("eval: synth N must be > 0")
	}
	if opt.Workers <= 0 {
		opt.Workers = 4
	}
	if opt.MinWords <= 0 {
		opt.MinWords = 40
	}
	if opt.Seed == 0 {
		opt.Seed = 42
	}
	var pool []core.Chunk
	for _, d := range corpus {
		cs, err := opt.Splitter.Split(d)
		if err != nil {
			return nil, nil, err
		}
		for _, ch := range cs {
			if len(strings.Fields(ch.Text)) >= opt.MinWords {
				pool = append(pool, ch)
			}
		}
	}
	if len(pool) == 0 {
		return nil, nil, fmt.Errorf("eval: no passages with at least %d words", opt.MinWords)
	}
	r := rand.New(rand.NewPCG(opt.Seed, 7))
	r.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	n := min(opt.N, len(pool))

	queries := make(map[string]string, n)
	qrels := make(map[string]Qrels, n)
	var mu sync.Mutex
	var firstErr error
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range opt.Workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				ch := pool[i]
				user := "Passage"
				if ch.Title != "" {
					user += " (from \"" + ch.Title + "\")"
				}
				user += ":\n\n" + ch.Text
				q, err := c.Complete(ctx, synthSystem, user)
				mu.Lock()
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
				} else if q = cleanQuestion(q); q != "" {
					qid := fmt.Sprintf("syn-%05d", i)
					queries[qid] = q
					qrels[qid] = Qrels{ch.DocID: 1}
				}
				mu.Unlock()
			}
		}()
	}
	for i := range n {
		mu.Lock()
		stop := firstErr != nil
		mu.Unlock()
		if stop {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return nil, nil, firstErr
	}
	return queries, qrels, nil
}

func cleanQuestion(q string) string {
	q = strings.TrimSpace(q)
	if i := strings.IndexByte(q, '\n'); i >= 0 {
		q = q[:i]
	}
	for _, p := range []string{"Question:", "Q:"} {
		q = strings.TrimSpace(strings.TrimPrefix(q, p))
	}
	return strings.Trim(q, "\"'` ")
}
