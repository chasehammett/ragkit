package embed

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Memo caches query embeddings in memory so that evaluating many pipeline
// configurations over the same queries embeds each query once. Document
// embeddings pass through uncached.
type Memo struct {
	Inner Embedder

	mu sync.Mutex
	m  map[string][]float32
}

// Embed implements Embedder.
func (e *Memo) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	if kind != Query {
		return e.Inner.Embed(ctx, texts, kind)
	}
	out := make([][]float32, len(texts))
	var miss []string
	var missIdx []int
	e.mu.Lock()
	if e.m == nil {
		e.m = map[string][]float32{}
	}
	for i, t := range texts {
		if v, ok := e.m[t]; ok {
			out[i] = v
		} else {
			miss = append(miss, t)
			missIdx = append(missIdx, i)
		}
	}
	e.mu.Unlock()
	if len(miss) == 0 {
		return out, nil
	}
	vecs, err := e.Inner.Embed(ctx, miss, kind)
	if err != nil {
		return nil, err
	}
	if len(vecs) != len(miss) {
		return nil, fmt.Errorf("embed: inner embedder returned %d vectors for %d texts", len(vecs), len(miss))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for j, i := range missIdx {
		out[i] = vecs[j]
		e.m[miss[j]] = vecs[j]
	}
	return out, nil
}

// Warm embeds each query text once, one at a time, and returns how long
// each took. Later Embed calls for these texts hit the cache, so every
// pipeline evaluated afterwards is timed without query embedding.
func (e *Memo) Warm(ctx context.Context, texts []string) ([]time.Duration, error) {
	out := make([]time.Duration, 0, len(texts))
	for _, t := range texts {
		start := time.Now()
		if _, err := e.Embed(ctx, []string{t}, Query); err != nil {
			return nil, err
		}
		out = append(out, time.Since(start))
	}
	return out, nil
}
