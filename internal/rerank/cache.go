package rerank

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

// Cache wraps a Reranker with a persistent, content-addressed score cache.
// The key is sha256(model, query, document), so a cached score is reused
// only for exactly the same text under the same model. Cross-encoder scores
// are pointwise (each pair is scored independently), which is what makes
// caching exact rather than approximate.
//
// This lets a tuning sweep run the live pipeline over many configurations
// while paying for each (query, passage) pair once, and lets a long run
// resume after interruption.
type Cache struct {
	Inner Reranker
	Model string // identifies the scoring model; part of every key

	mu     sync.Mutex
	scores map[string]float64
	f      *os.File
	w      *bufio.Writer
	Hits   int
	Misses int
}

type cacheLine struct {
	K string  `json:"k"`
	S float64 `json:"s"`
}

// OpenCache loads (or creates) the JSONL cache at path.
func OpenCache(inner Reranker, model, path string) (*Cache, error) {
	c := &Cache{Inner: inner, Model: model, scores: map[string]float64{}}
	if b, err := os.Open(path); err == nil {
		sc := bufio.NewScanner(b)
		sc.Buffer(make([]byte, 1<<16), 1<<20)
		line := 0
		for sc.Scan() {
			line++
			var l cacheLine
			if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
				b.Close()
				return nil, fmt.Errorf("rerank: cache %s line %d: %w", path, line, err)
			}
			c.scores[l.K] = l.S
		}
		b.Close()
		if err := sc.Err(); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	c.f, c.w = f, bufio.NewWriter(f)
	return c, nil
}

// Len is the number of cached scores.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.scores)
}

func (c *Cache) key(query, doc string) string {
	h := sha256.New()
	for _, s := range []string{c.Model, query, doc} {
		fmt.Fprintf(h, "%d:%s", len(s), s)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Rerank implements Reranker, scoring only documents not already cached.
func (c *Cache) Rerank(ctx context.Context, query string, docs []string) ([]float64, error) {
	out := make([]float64, len(docs))
	keys := make([]string, len(docs))
	var missIdx []int
	var missDocs []string
	c.mu.Lock()
	for i, d := range docs {
		keys[i] = c.key(query, d)
		if s, ok := c.scores[keys[i]]; ok {
			out[i] = s
			c.Hits++
		} else {
			missIdx = append(missIdx, i)
			missDocs = append(missDocs, d)
		}
	}
	c.mu.Unlock()
	if len(missDocs) == 0 {
		return out, nil
	}
	scores, err := c.Inner.Rerank(ctx, query, missDocs)
	if err != nil {
		return nil, err
	}
	if len(scores) != len(missDocs) {
		return nil, fmt.Errorf("rerank: inner reranker returned %d scores for %d documents", len(scores), len(missDocs))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for j, i := range missIdx {
		out[i] = scores[j]
		c.scores[keys[i]] = scores[j]
		c.Misses++
		b, _ := json.Marshal(cacheLine{K: keys[i], S: scores[j]})
		c.w.Write(b)
		c.w.WriteByte('\n')
	}
	return out, c.w.Flush()
}

// Close flushes and closes the cache file.
func (c *Cache) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.w.Flush(); err != nil {
		c.f.Close()
		return err
	}
	return c.f.Close()
}
