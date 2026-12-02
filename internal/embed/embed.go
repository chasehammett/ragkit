// Package embed turns text into normalized vectors.
//
// The production client speaks the OpenAI /v1/embeddings wire format, which
// vLLM, Hugging Face TEI, Ollama, and OpenAI all serve. Point BaseURL at a
// self-hosted server to keep data in-house.
package embed

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/chasehammett/ragkit/internal/httpx"
)

// Kind tells the embedder whether text is a query or a document. Many
// retrieval models (bge, e5, nomic, gte) are trained with asymmetric
// prefixes and lose several points of recall without them.
type Kind int

const (
	Document Kind = iota
	Query
)

// Embedder produces one L2-normalized vector per input text.
type Embedder interface {
	Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error)
}

// Prefixes for common model families. Pass to Client.QueryPrefix/DocPrefix.
var Prefixes = map[string][2]string{
	"bge":   {"Represent this sentence for searching relevant passages: ", ""},
	"e5":    {"query: ", "passage: "},
	"nomic": {"search_query: ", "search_document: "},
	"none":  {"", ""},
}

// Client calls an OpenAI-compatible embeddings endpoint.
type Client struct {
	BaseURL     string // e.g. http://localhost:8000/v1 (vLLM), http://localhost:11434/v1 (Ollama)
	Model       string
	APIKey      string
	QueryPrefix string
	DocPrefix   string
	BatchSize   int           // default 64
	MaxRetries  int           // default 4; retries 429 and 5xx with exponential backoff
	Backoff     time.Duration // initial backoff; default 500ms
	HTTP        *http.Client
}

type embedRequest struct {
	Model string   `json:"model,omitempty"`
	Input []string `json:"input"`
}

type embedResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

// Embed implements Embedder.
func (c *Client) Embed(ctx context.Context, texts []string, kind Kind) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	prefix := c.DocPrefix
	if kind == Query {
		prefix = c.QueryPrefix
	}
	bs := c.BatchSize
	if bs <= 0 {
		bs = 64
	}
	out := make([][]float32, 0, len(texts))
	dim := 0
	for start := 0; start < len(texts); start += bs {
		end := min(start+bs, len(texts))
		batch := make([]string, end-start)
		for i, t := range texts[start:end] {
			batch[i] = prefix + t
		}
		vecs, err := c.embedBatch(ctx, batch)
		if err != nil {
			return nil, err
		}
		for _, v := range vecs {
			if dim == 0 {
				dim = len(v)
			}
			if len(v) != dim || dim == 0 {
				return nil, fmt.Errorf("embed: inconsistent dimension %d (expected %d)", len(v), dim)
			}
			out = append(out, Normalize(v))
		}
	}
	return out, nil
}

func (c *Client) embedBatch(ctx context.Context, batch []string) ([][]float32, error) {
	body, _ := json.Marshal(embedRequest{Model: c.Model, Input: batch})
	url := strings.TrimRight(c.BaseURL, "/") + "/embeddings"
	respBody, err := httpx.PostJSON(ctx, c.httpClient(), url, c.APIKey, body, c.retries(), c.backoff())
	if err != nil {
		return nil, fmt.Errorf("embed: %w", err)
	}
	var r embedResponse
	if err := json.Unmarshal(respBody, &r); err != nil {
		return nil, fmt.Errorf("embed: decode response: %w", err)
	}
	if len(r.Data) != len(batch) {
		return nil, fmt.Errorf("embed: got %d embeddings for %d inputs", len(r.Data), len(batch))
	}
	vecs := make([][]float32, len(batch))
	for _, d := range r.Data {
		if d.Index < 0 || d.Index >= len(batch) || vecs[d.Index] != nil {
			return nil, fmt.Errorf("embed: bad or duplicate index %d in response", d.Index)
		}
		vecs[d.Index] = d.Embedding
	}
	return vecs, nil
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 120 * time.Second}
}

func (c *Client) retries() int {
	if c.MaxRetries == 0 {
		return 4
	}
	return max(c.MaxRetries, 0)
}

func (c *Client) backoff() time.Duration {
	if c.Backoff == 0 {
		return 500 * time.Millisecond
	}
	return c.Backoff
}

// Normalize returns v scaled to unit length (cosine similarity becomes a dot product).
func Normalize(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return v
	}
	inv := float32(1 / math.Sqrt(sum))
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = x * inv
	}
	return out
}

// Dot is the inner product of two equal-length vectors.
func Dot(a, b []float32) float32 {
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
