package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/chasehammett/ragkit/internal/assemble"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/eval"
	"github.com/chasehammett/ragkit/internal/llm"
	"github.com/chasehammett/ragkit/internal/rerank"
	"github.com/chasehammett/ragkit/internal/retrieve"
	"github.com/chasehammett/ragkit/internal/store"
)

// Spec is one pipeline configuration in a config file (a JSON array of
// these). Zero values take the pipeline defaults.
type Spec struct {
	Name          string  `json:"name"`
	Mode          string  `json:"mode"`
	Candidates    int     `json:"candidates,omitempty"`
	Fusion        string  `json:"fusion,omitempty"`
	RRFK          float64 `json:"rrf_k,omitempty"`
	DenseWeight   float64 `json:"dense_weight,omitempty"`
	LexicalWeight float64 `json:"lexical_weight,omitempty"`
	Alpha         float64 `json:"alpha,omitempty"`
	Reranker      string  `json:"reranker,omitempty"` // name from --rerankers, or "default" for RAG_RERANK_URL
	RerankDepth   int     `json:"rerank_depth,omitempty"`

	// Pre-retrieval transforms, applied in order.
	Transforms []StageSpec `json:"transforms,omitempty"`
	// Post-retrieval filters before reranking, and after.
	PreRerank  []StageSpec `json:"pre_rerank,omitempty"`
	PostRerank []StageSpec `json:"post_rerank,omitempty"`
	// Context assembly (evaluated as ctx_evrecall and ctx_tokens).
	Context *ContextSpec `json:"context,omitempty"`
}

// StageSpec configures one transform or filter. Type is one of:
//
//	transforms: rm3 {feedback_docs, terms, orig_weight}, rewrite, multi_query {n}, hyde
//	filters:    min_score {min}, per_doc {max}, mmr {lambda, k}
type StageSpec struct {
	Type         string  `json:"type"`
	FeedbackDocs int     `json:"feedback_docs,omitempty"`
	Terms        int     `json:"terms,omitempty"`
	OrigWeight   float64 `json:"orig_weight,omitempty"`
	N            int     `json:"n,omitempty"`
	Min          float64 `json:"min,omitempty"`
	Max          int     `json:"max,omitempty"`
	Lambda       float64 `json:"lambda,omitempty"`
	K            int     `json:"k,omitempty"`
}

// ContextSpec configures context assembly.
type ContextSpec struct {
	MaxTokens int    `json:"max_tokens,omitempty"`
	Order     string `json:"order,omitempty"` // rank (default) or edges
	// Compress keeps sentences whose cross-encoder score is >= CompressMin,
	// scored by the named reranker. Empty = no compression.
	CompressWith string  `json:"compress_with,omitempty"`
	CompressMin  float64 `json:"compress_min,omitempty"`
}

func transforms(specs []StageSpec, st store.Store, lm llm.Completer) ([]retrieve.QueryTransform, error) {
	var out []retrieve.QueryTransform
	for _, s := range specs {
		needLLM := s.Type == "rewrite" || s.Type == "multi_query" || s.Type == "hyde"
		if needLLM && lm == nil {
			return nil, fmt.Errorf("transform %q needs an LLM: set RAG_LLM_URL", s.Type)
		}
		switch s.Type {
		case "rm3":
			out = append(out, retrieve.RM3{Store: st, FeedbackDocs: s.FeedbackDocs, Terms: s.Terms, OrigWeight: s.OrigWeight})
		case "rewrite":
			out = append(out, retrieve.Rewrite{LLM: lm})
		case "multi_query":
			out = append(out, retrieve.MultiQuery{LLM: lm, N: s.N})
		case "hyde":
			out = append(out, retrieve.HyDE{LLM: lm})
		default:
			return nil, fmt.Errorf("unknown transform %q (want rm3, rewrite, multi_query, hyde)", s.Type)
		}
	}
	return out, nil
}

func filters(specs []StageSpec) ([]retrieve.Filter, error) {
	var out []retrieve.Filter
	for _, s := range specs {
		switch s.Type {
		case "min_score":
			out = append(out, retrieve.MinScore{Min: s.Min})
		case "per_doc":
			out = append(out, retrieve.PerDoc{Max: s.Max})
		case "mmr":
			out = append(out, retrieve.MMR{Lambda: s.Lambda, K: s.K})
		default:
			return nil, fmt.Errorf("unknown filter %q (want min_score, per_doc, mmr)", s.Type)
		}
	}
	return out, nil
}

func contextBuilder(c *ContextSpec, rs *rerankerSet) (*assemble.Builder, error) {
	if c == nil {
		return nil, nil
	}
	b := &assemble.Builder{MaxTokens: c.MaxTokens, Order: assemble.Order(c.Order)}
	switch b.Order {
	case "", assemble.ByRank, assemble.Edges:
	default:
		return nil, fmt.Errorf("unknown context order %q (want rank or edges)", c.Order)
	}
	if c.CompressWith != "" {
		r, err := rs.get(c.CompressWith)
		if err != nil {
			return nil, err
		}
		b.Compress = &assemble.Compressor{Reranker: r, Min: c.CompressMin}
	}
	return b, nil
}

// LoadSpecs reads a JSON array of Specs.
func LoadSpecs(path string) ([]Spec, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var specs []Spec
	if err := json.Unmarshal(b, &specs); err != nil {
		return nil, fmt.Errorf("config file %s: %w", path, err)
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("config file %s: no configs", path)
	}
	return specs, nil
}

// ParseRerankers reads "name=url,name=url". Names key the score cache, so
// each name must identify exactly one model.
func ParseRerankers(s string) (map[string]string, error) {
	out := map[string]string{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, url, ok := strings.Cut(part, "=")
		if !ok || name == "" || url == "" {
			return nil, fmt.Errorf("--rerankers: %q is not name=url", part)
		}
		out[name] = url
	}
	return out, nil
}

// rerankerSet builds named rerankers, each optionally wrapped in a
// persistent score cache under cacheDir.
type rerankerSet struct {
	urls     map[string]string
	format   rerank.Format
	cacheDir string
	built    map[string]rerank.Reranker
	caches   []*rerank.Cache
}

func (rs *rerankerSet) get(name string) (rerank.Reranker, error) {
	if r, ok := rs.built[name]; ok {
		return r, nil
	}
	url, ok := rs.urls[name]
	if !ok {
		return nil, fmt.Errorf("reranker %q is not defined (use --rerankers %s=URL or RAG_RERANK_URL for \"default\")", name, name)
	}
	var r rerank.Reranker = &rerank.Client{BaseURL: url, Format: rs.format}
	if rs.cacheDir != "" {
		if err := os.MkdirAll(rs.cacheDir, 0o755); err != nil {
			return nil, err
		}
		c, err := rerank.OpenCache(r, name, filepath.Join(rs.cacheDir, name+".jsonl"))
		if err != nil {
			return nil, err
		}
		rs.caches = append(rs.caches, c)
		r = c
	}
	if rs.built == nil {
		rs.built = map[string]rerank.Reranker{}
	}
	rs.built[name] = r
	return r, nil
}

func (rs *rerankerSet) Close() error {
	var first error
	for _, c := range rs.caches {
		if err := c.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (rs *rerankerSet) stats() string {
	var parts []string
	for _, c := range rs.caches {
		parts = append(parts, fmt.Sprintf("%s: %d cached, %d hits, %d new", c.Model, c.Len(), c.Hits, c.Misses))
	}
	return strings.Join(parts, "; ")
}

// cacheHits is the number of rerank scores served from the persistent cache.
func (rs *rerankerSet) cacheHits() int {
	n := 0
	for _, c := range rs.caches {
		n += c.Hits
	}
	return n
}

// pipelines builds one pipeline per spec over a shared embedder and store,
// plus the context builders of specs that define one.
func pipelines(specs []Spec, emb embed.Embedder, st store.Store, rs *rerankerSet, lm llm.Completer) ([]*retrieve.Pipeline, map[string]*assemble.Builder, error) {
	var out []*retrieve.Pipeline
	ctxs := map[string]*assemble.Builder{}
	for _, s := range specs {
		if s.Name == "" {
			return nil, nil, fmt.Errorf("config with mode %q has no name", s.Mode)
		}
		m, err := retrieve.ParseMode(s.Mode)
		if err != nil {
			return nil, nil, fmt.Errorf("config %q: %w", s.Name, err)
		}
		p := &retrieve.Pipeline{
			Name: s.Name, Embedder: emb, Store: st, Mode: m, Candidates: s.Candidates,
			Fusion: retrieve.Fusion(s.Fusion), RRFK: s.RRFK, DenseWeight: s.DenseWeight,
			LexicalWeight: s.LexicalWeight, Alpha: s.Alpha, RerankDepth: s.RerankDepth,
		}
		if s.Reranker != "" {
			r, err := rs.get(s.Reranker)
			if err != nil {
				return nil, nil, fmt.Errorf("config %q: %w", s.Name, err)
			}
			p.Reranker, p.RerankerName = r, s.Reranker
		}
		if p.Transforms, err = transforms(s.Transforms, st, lm); err != nil {
			return nil, nil, fmt.Errorf("config %q: %w", s.Name, err)
		}
		if p.PreRerank, err = filters(s.PreRerank); err != nil {
			return nil, nil, fmt.Errorf("config %q: %w", s.Name, err)
		}
		if p.PostRerank, err = filters(s.PostRerank); err != nil {
			return nil, nil, fmt.Errorf("config %q: %w", s.Name, err)
		}
		b, err := contextBuilder(s.Context, rs)
		if err != nil {
			return nil, nil, fmt.Errorf("config %q: %w", s.Name, err)
		}
		if b != nil {
			ctxs[s.Name] = b
		}
		out = append(out, p)
	}
	return out, ctxs, nil
}

// selectBest returns the spec whose config has the highest mean primary
// metric; ties go to the earlier spec (list cheaper configs first).
func selectBest(rep *eval.Report, specs []Spec) Spec {
	best := 0
	for i, c := range rep.Configs {
		if c.Mean[rep.Options.Primary] > rep.Configs[best].Mean[rep.Options.Primary] {
			best = i
		}
	}
	return specs[best]
}
