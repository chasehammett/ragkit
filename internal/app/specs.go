package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/eval"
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

// pipelines builds one pipeline per spec over a shared embedder and store.
func pipelines(specs []Spec, emb embed.Embedder, st store.Store, rs *rerankerSet) ([]*retrieve.Pipeline, error) {
	var out []*retrieve.Pipeline
	for _, s := range specs {
		if s.Name == "" {
			return nil, fmt.Errorf("config with mode %q has no name", s.Mode)
		}
		m, err := retrieve.ParseMode(s.Mode)
		if err != nil {
			return nil, fmt.Errorf("config %q: %w", s.Name, err)
		}
		p := &retrieve.Pipeline{
			Name: s.Name, Embedder: emb, Store: st, Mode: m, Candidates: s.Candidates,
			Fusion: retrieve.Fusion(s.Fusion), RRFK: s.RRFK, DenseWeight: s.DenseWeight,
			LexicalWeight: s.LexicalWeight, Alpha: s.Alpha, RerankDepth: s.RerankDepth,
		}
		if s.Reranker != "" {
			r, err := rs.get(s.Reranker)
			if err != nil {
				return nil, fmt.Errorf("config %q: %w", s.Name, err)
			}
			p.Reranker, p.RerankerName = r, s.Reranker
		}
		out = append(out, p)
	}
	return out, nil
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
