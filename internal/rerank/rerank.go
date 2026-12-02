// Package rerank rescores retrieval candidates with a cross-encoder.
//
// A bi-encoder (the embedder) scores query and passage independently, which
// is fast but lossy. A cross-encoder reads them together and is far more
// precise, but too slow to run over the whole corpus, so it only rescores
// the top candidates from first-stage retrieval.
package rerank

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/chasehammett/ragkit/internal/httpx"
)

// Reranker returns one relevance score per document, aligned with docs.
// Higher is more relevant. Scores are only comparable within one call.
type Reranker interface {
	Rerank(ctx context.Context, query string, docs []string) ([]float64, error)
}

// Format selects the wire protocol.
type Format string

const (
	// FormatTEI is Hugging Face text-embeddings-inference: POST {base}/rerank
	// {"query","texts"} -> [{"index","score"}].
	FormatTEI Format = "tei"
	// FormatCohere is the Cohere/Jina shape that vLLM also serves:
	// POST {base}/rerank {"model","query","documents"} -> {"results":[{"index","relevance_score"}]}.
	FormatCohere Format = "cohere"
)

// Client calls a self-hosted or hosted rerank endpoint.
type Client struct {
	BaseURL    string // TEI: http://host:8080 ; vLLM: http://host:8000/v1
	Format     Format
	Model      string
	APIKey     string
	BatchSize  int // max documents per request; default 64
	MaxRetries int
	Backoff    time.Duration
	HTTP       *http.Client
}

// Rerank implements Reranker.
func (c *Client) Rerank(ctx context.Context, query string, docs []string) ([]float64, error) {
	if len(docs) == 0 {
		return nil, nil
	}
	bs := c.BatchSize
	if bs <= 0 {
		bs = 64
	}
	scores := make([]float64, 0, len(docs))
	for start := 0; start < len(docs); start += bs {
		end := min(start+bs, len(docs))
		s, err := c.batch(ctx, query, docs[start:end])
		if err != nil {
			return nil, err
		}
		scores = append(scores, s...)
	}
	return scores, nil
}

type indexedScore struct {
	Index int     `json:"index"`
	Score float64 `json:"score"`
	Rel   float64 `json:"relevance_score"`
}

func (c *Client) batch(ctx context.Context, query string, docs []string) ([]float64, error) {
	var body any
	switch c.Format {
	case FormatTEI, "":
		// raw_scores: TEI applies a sigmoid by default; asking for raw
		// logits keeps one score scale across TEI and other servers, which
		// matters once thresholds (MinScore, compression) are tuned on it.
		body = map[string]any{"query": query, "texts": docs, "truncate": true, "raw_scores": true}
	case FormatCohere:
		body = map[string]any{"model": c.Model, "query": query, "documents": docs, "top_n": len(docs)}
	default:
		return nil, fmt.Errorf("rerank: unknown format %q", c.Format)
	}
	b, _ := json.Marshal(body)
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 120 * time.Second}
	}
	retries := c.MaxRetries
	if retries == 0 {
		retries = 3
	}
	backoff := c.Backoff
	if backoff == 0 {
		backoff = 500 * time.Millisecond
	}
	url := strings.TrimRight(c.BaseURL, "/") + "/rerank"
	resp, err := httpx.PostJSON(ctx, hc, url, c.APIKey, b, max(retries, 0), backoff)
	if err != nil {
		return nil, fmt.Errorf("rerank: %w", err)
	}
	var items []indexedScore
	if c.Format == FormatCohere {
		var r struct {
			Results []indexedScore `json:"results"`
		}
		err = json.Unmarshal(resp, &r)
		items = r.Results
		for i := range items {
			items[i].Score = items[i].Rel
		}
	} else {
		err = json.Unmarshal(resp, &items)
	}
	if err != nil {
		return nil, fmt.Errorf("rerank: decode response: %w", err)
	}
	if len(items) != len(docs) {
		return nil, fmt.Errorf("rerank: got %d scores for %d documents", len(items), len(docs))
	}
	out := make([]float64, len(docs))
	seen := make([]bool, len(docs))
	for _, it := range items {
		if it.Index < 0 || it.Index >= len(docs) || seen[it.Index] {
			return nil, fmt.Errorf("rerank: bad or duplicate index %d in response", it.Index)
		}
		seen[it.Index] = true
		out[it.Index] = it.Score
	}
	return out, nil
}
