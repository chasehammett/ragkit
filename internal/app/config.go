// Package app wires configuration into pipelines and implements the CLI.
package app

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/chasehammett/ragkit/internal/assemble"
	"github.com/chasehammett/ragkit/internal/chunk"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/lexical"
	"github.com/chasehammett/ragkit/internal/llm"
	"github.com/chasehammett/ragkit/internal/rerank"
	"github.com/chasehammett/ragkit/internal/retrieve"
	"github.com/chasehammett/ragkit/internal/store"
)

// Config is read from RAG_* environment variables. See .env.example.
type Config struct {
	EmbedURL, EmbedModel, EmbedKey string
	EmbedPrefix                    string // bge | e5 | nomic | none (overridden by explicit prefixes)
	QueryPrefix, DocPrefix         string
	EmbedBatch                     int

	RerankURL, RerankFormat, RerankModel, RerankKey string

	LLMURL, LLMModel, LLMKey string

	DatabaseURL, Table string
	IndexPath          string

	ChunkWords, ChunkOverlap int
	Mode                     string
	// Fusion and Alpha set how hybrid mode combines dense and lexical for
	// search, ask and serve. Default convex with alpha 0.6, the best
	// measured config: WixQA dev nDCG@10 0.552 vs 0.527 dense and 0.510 RRF;
	// SciFact dev 0.885 vs 0.871 dense (RRF not run there). Neither gain is
	// significant after Holm correction; RRF is never ahead of dense.
	Fusion string
	Alpha  float64
	// ContextTokens is the answer context budget (RAG_CONTEXT_TOKENS,
	// default 4000; 0 = no cap).
	ContextTokens int
	Candidates    int
	APIKey        string

	// PipelineFile is a JSON config file (the same schema as `rag eval
	// --config-file`); its first entry configures search, ask, and serve.
	// A config chosen by tuning deploys unchanged. Rerankers named in it
	// resolve through Rerankers ("name=url,...") plus "default" = RerankURL.
	PipelineFile string
	Rerankers    string
}

// LoadConfig reads the environment through getenv (os.Getenv in production).
func LoadConfig(getenv func(string) string) (Config, error) {
	get := func(k, def string) string {
		if v := getenv(k); v != "" {
			return v
		}
		return def
	}
	var errs []string
	num := func(k string, def int) int {
		v := getenv(k)
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s=%q is not an integer", k, v))
		}
		return n
	}
	c := Config{
		EmbedURL:      get("RAG_EMBED_URL", "http://localhost:8089/v1"),
		EmbedModel:    get("RAG_EMBED_MODEL", "BAAI/bge-small-en-v1.5"),
		EmbedKey:      getenv("RAG_EMBED_API_KEY"),
		EmbedPrefix:   get("RAG_EMBED_PREFIX", "bge"),
		QueryPrefix:   getenv("RAG_EMBED_QUERY_PREFIX"),
		DocPrefix:     getenv("RAG_EMBED_DOC_PREFIX"),
		EmbedBatch:    num("RAG_EMBED_BATCH", 64),
		RerankURL:     getenv("RAG_RERANK_URL"),
		RerankFormat:  get("RAG_RERANK_FORMAT", "tei"),
		RerankModel:   getenv("RAG_RERANK_MODEL"),
		RerankKey:     getenv("RAG_RERANK_API_KEY"),
		LLMURL:        getenv("RAG_LLM_URL"),
		LLMModel:      getenv("RAG_LLM_MODEL"),
		LLMKey:        getenv("RAG_LLM_API_KEY"),
		DatabaseURL:   getenv("RAG_DATABASE_URL"),
		Table:         get("RAG_TABLE", "rag_chunks"),
		IndexPath:     get("RAG_INDEX", "ragkit.idx"),
		ChunkWords:    num("RAG_CHUNK_WORDS", 200),
		ChunkOverlap:  num("RAG_CHUNK_OVERLAP", 30),
		Mode:          get("RAG_MODE", "hybrid"),
		Fusion:        get("RAG_FUSION", "convex"),
		ContextTokens: num("RAG_CONTEXT_TOKENS", 4000),
		Candidates:    num("RAG_CANDIDATES", 50),
		APIKey:        getenv("RAG_API_KEY"),
		PipelineFile:  getenv("RAG_PIPELINE"),
		Rerankers:     getenv("RAG_RERANKERS"),
	}
	if _, ok := embed.Prefixes[c.EmbedPrefix]; !ok {
		errs = append(errs, fmt.Sprintf("RAG_EMBED_PREFIX=%q must be one of bge, e5, nomic, none", c.EmbedPrefix))
	}
	if _, err := retrieve.ParseMode(c.Mode); err != nil {
		errs = append(errs, err.Error())
	}
	switch retrieve.Fusion(c.Fusion) {
	case retrieve.FusionRRF, retrieve.FusionConvex:
	default:
		errs = append(errs, fmt.Sprintf("RAG_FUSION=%q must be rrf or convex", c.Fusion))
	}
	c.Alpha = 0.6
	if v := getenv("RAG_ALPHA"); v != "" {
		a, err := strconv.ParseFloat(v, 64)
		if err != nil || a <= 0 || a >= 1 {
			errs = append(errs, fmt.Sprintf("RAG_ALPHA=%q must be a number between 0 and 1", v))
		} else {
			c.Alpha = a
		}
	}
	switch rerank.Format(c.RerankFormat) {
	case rerank.FormatTEI, rerank.FormatCohere:
	default:
		errs = append(errs, fmt.Sprintf("RAG_RERANK_FORMAT=%q must be tei or cohere", c.RerankFormat))
	}
	if _, err := c.Splitter().Split(dummyDoc); err != nil {
		errs = append(errs, err.Error())
	}
	if len(errs) > 0 {
		return c, fmt.Errorf("config: %s", strings.Join(errs, "; "))
	}
	return c, nil
}

// Splitter returns the configured chunker.
func (c Config) Splitter() chunk.Splitter {
	return chunk.Splitter{MaxWords: c.ChunkWords, Overlap: c.ChunkOverlap}
}

// Embedder returns the configured embeddings client.
func (c Config) Embedder() *embed.Client {
	p := embed.Prefixes[c.EmbedPrefix]
	qp, dp := p[0], p[1]
	if c.QueryPrefix != "" {
		qp = c.QueryPrefix
	}
	if c.DocPrefix != "" {
		dp = c.DocPrefix
	}
	return &embed.Client{BaseURL: c.EmbedURL, Model: c.EmbedModel, APIKey: c.EmbedKey,
		QueryPrefix: qp, DocPrefix: dp, BatchSize: c.EmbedBatch}
}

// Reranker returns the configured reranker, or nil if RAG_RERANK_URL is unset.
func (c Config) Reranker() rerank.Reranker {
	if c.RerankURL == "" {
		return nil
	}
	return &rerank.Client{BaseURL: c.RerankURL, Format: rerank.Format(c.RerankFormat), Model: c.RerankModel, APIKey: c.RerankKey}
}

// LLM returns the configured chat client, or nil if RAG_LLM_URL is unset.
func (c Config) LLM() llm.Completer {
	if c.LLMURL == "" {
		return nil
	}
	return &llm.Client{BaseURL: c.LLMURL, Model: c.LLMModel, APIKey: c.LLMKey}
}

// Fingerprint identifies everything that changes stored embeddings.
func (c Config) Fingerprint() string {
	e := c.Embedder()
	model := c.EmbedModel
	if c.EmbedURL == "hashing" {
		// The built-in hashing embedder ignores RAG_EMBED_MODEL; an index
		// built with it must never be reused with a real model.
		model = "builtin-hashing-256"
	}
	return fmt.Sprintf("model=%s|dp=%q|words=%d|overlap=%d", model, e.DocPrefix, c.ChunkWords, c.ChunkOverlap)
}

// OpenStore opens Postgres if RAG_DATABASE_URL is set, else the Memory
// store at IndexPath (empty if the file does not exist). save persists a
// Memory store and is a no-op for Postgres.
func (c Config) OpenStore(ctx context.Context, emb embed.Embedder) (s store.Store, save func() error, err error) {
	if c.DatabaseURL != "" {
		vecs, err := emb.Embed(ctx, []string{"dimension probe"}, embed.Document)
		if err != nil {
			return nil, nil, fmt.Errorf("probe embedding dimension: %w", err)
		}
		pg, err := store.OpenPostgres(ctx, c.DatabaseURL, c.Table, len(vecs[0]))
		if err != nil {
			return nil, nil, err
		}
		return pg, func() error { return nil }, nil
	}
	m, err := store.LoadMemory(c.IndexPath, lexical.Params{})
	switch {
	case os.IsNotExist(err):
		m = store.NewMemory(lexical.Params{})
		m.Fingerprint = c.Fingerprint()
	case err != nil:
		return nil, nil, err
	case m.Fingerprint != c.Fingerprint():
		return nil, nil, fmt.Errorf("index %s was built with %s but config is %s; delete it or set RAG_INDEX to a new path",
			c.IndexPath, m.Fingerprint, c.Fingerprint())
	}
	return m, func() error { return m.Save(c.IndexPath) }, nil
}

// Pipeline builds a retrieval pipeline. Reranking is enabled when withRerank
// is true and a reranker is configured.
func (c Config) Pipeline(name string, mode retrieve.Mode, emb embed.Embedder, s store.Store, withRerank bool) (*retrieve.Pipeline, error) {
	p := &retrieve.Pipeline{Name: name, Embedder: emb, Store: s, Mode: mode, Candidates: c.Candidates}
	if withRerank {
		r := c.Reranker()
		if r == nil {
			return nil, fmt.Errorf("config %q needs a reranker: set RAG_RERANK_URL", name)
		}
		p.Reranker = r
	}
	return p, nil
}

// Serving builds the pipeline (and context builder, possibly nil) used by
// search, ask, and serve: from PipelineFile when set, else from RAG_MODE and
// RAG_RERANK_URL.
func (c Config) Serving(name string, emb embed.Embedder, st store.Store) (*retrieve.Pipeline, *assemble.Builder, error) {
	if c.PipelineFile == "" {
		m, _ := retrieve.ParseMode(c.Mode)
		p, _ := c.Pipeline(name, m, emb, st, false)
		p.Fusion, p.Alpha = retrieve.Fusion(c.Fusion), c.Alpha
		p.Reranker = c.Reranker()
		return p, &assemble.Builder{MaxTokens: c.ContextTokens}, nil
	}
	specs, err := LoadSpecs(c.PipelineFile)
	if err != nil {
		return nil, nil, err
	}
	urls, err := ParseRerankers(c.Rerankers)
	if err != nil {
		return nil, nil, err
	}
	if c.RerankURL != "" {
		if _, ok := urls["default"]; !ok {
			urls["default"] = c.RerankURL
		}
	}
	rs := &rerankerSet{urls: urls, format: rerank.Format(c.RerankFormat)}
	pipes, ctxs, err := pipelines(specs[:1], emb, st, rs, c.LLM())
	if err != nil {
		return nil, nil, err
	}
	pipes[0].Name = name
	if pipes[0].Candidates == 0 {
		pipes[0].Candidates = c.Candidates
	}
	b := ctxs[specs[0].Name]
	if b == nil {
		b = &assemble.Builder{MaxTokens: c.ContextTokens}
	} else if b.MaxTokens == 0 {
		b.MaxTokens = c.ContextTokens
	}
	return pipes[0], b, nil
}
