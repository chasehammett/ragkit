package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/eval"
	"github.com/chasehammett/ragkit/internal/ingest"
	"github.com/chasehammett/ragkit/internal/retrieve"
	"github.com/chasehammett/ragkit/internal/server"
	"github.com/chasehammett/ragkit/internal/store"
)

var dummyDoc = core.Document{ID: "x", Text: "x"}

const usage = `ragkit: retrieval-augmented generation with hybrid search, reranking, and evaluation

Usage:
  rag ingest  (--dir DIR | --jsonl FILE)        chunk, embed, and store documents
  rag search  [--k 10] [--mode M] [--rerank] QUERY
  rag ask     [--k 6] QUESTION                  answer with citations (needs RAG_LLM_URL)
  rag serve   [--addr :8080]                    HTTP API
  rag eval    --data DIR [flags]                compare retrieval configs on a BEIR-format set
  rag synth   --corpus FILE --n N --out DIR     generate a labeled test set with an LLM

Configuration is via RAG_* environment variables; see .env.example.
`

// Env is the process environment the CLI runs in; tests substitute fakes.
type Env struct {
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	// Embedder overrides the configured client (tests).
	Embedder embed.Embedder
	// Listen overrides http.ListenAndServe-style serving (tests).
	Serve func(ctx context.Context, addr string, h http.Handler) error
}

// Main runs the CLI and returns a process exit code.
func Main(ctx context.Context, args []string, env Env) int {
	if len(args) < 1 {
		fmt.Fprint(env.Stderr, usage)
		return 2
	}
	cmds := map[string]func(context.Context, Config, []string, Env) error{
		"ingest": cmdIngest, "search": cmdSearch, "ask": cmdAsk,
		"serve": cmdServe, "eval": cmdEval, "synth": cmdSynth,
	}
	cmd, ok := cmds[args[0]]
	if !ok {
		if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
			fmt.Fprint(env.Stdout, usage)
			return 0
		}
		fmt.Fprintf(env.Stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	cfg, err := LoadConfig(env.Getenv)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return 2
	}
	if err := cmd(ctx, cfg, args[1:], env); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(env.Stderr, "error:", err)
		return 1
	}
	return 0
}

func (e Env) embedder(cfg Config) embed.Embedder {
	if e.Embedder != nil {
		return e.Embedder
	}
	return cfg.Embedder()
}

func newFlags(name string, env Env) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	return fs
}

func cmdIngest(ctx context.Context, cfg Config, args []string, env Env) error {
	fs := newFlags("ingest", env)
	dir := fs.String("dir", "", "directory of .md/.txt files")
	jsonl := fs.String("jsonl", "", "JSONL file of {id,title,text,meta}")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var docs []core.Document
	var err error
	switch {
	case *dir != "" && *jsonl == "":
		docs, err = ingest.LoadDir(*dir)
	case *jsonl != "" && *dir == "":
		docs, err = ingest.LoadJSONL(*jsonl)
	default:
		return errors.New("ingest: pass exactly one of --dir or --jsonl")
	}
	if err != nil {
		return err
	}
	emb := env.embedder(cfg)
	st, save, err := cfg.OpenStore(ctx, emb)
	if err != nil {
		return err
	}
	defer st.Close()
	ix := &ingest.Indexer{Splitter: cfg.Splitter(), Embedder: emb, Store: st, Progress: progress(env.Stderr)}
	start := time.Now()
	n, err := ix.Index(ctx, docs)
	if err != nil {
		return err
	}
	if err := save(); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "indexed %d documents as %d chunks in %s\n", len(docs), n, time.Since(start).Round(time.Millisecond))
	return nil
}

func progress(w io.Writer) func(done, total int) {
	last := time.Time{}
	return func(done, total int) {
		if time.Since(last) > 2*time.Second || done == total {
			fmt.Fprintf(w, "  embedded %d/%d chunks\n", done, total)
			last = time.Now()
		}
	}
}

func cmdSearch(ctx context.Context, cfg Config, args []string, env Env) error {
	fs := newFlags("search", env)
	k := fs.Int("k", 10, "results")
	mode := fs.String("mode", cfg.Mode, "dense | lexical | hybrid")
	rr := fs.Bool("rerank", cfg.RerankURL != "", "rerank with RAG_RERANK_URL")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	query := strings.Join(fs.Args(), " ")
	if query == "" {
		return errors.New("search: query is required")
	}
	m, err := retrieve.ParseMode(*mode)
	if err != nil {
		return err
	}
	emb := env.embedder(cfg)
	st, _, err := cfg.OpenStore(ctx, emb)
	if err != nil {
		return err
	}
	defer st.Close()
	p, err := cfg.Pipeline("search", m, emb, st, *rr)
	if err != nil {
		return err
	}
	res, err := p.Search(ctx, query, *k, nil)
	if err != nil {
		return err
	}
	if *asJSON {
		return json.NewEncoder(env.Stdout).Encode(res)
	}
	for i, h := range res.Hits {
		fmt.Fprintf(env.Stdout, "%2d. [%.4f] %s  %s\n    %s\n", i+1, h.Score, h.Chunk.ID, h.Chunk.Title, snippet(h.Chunk.Text, 200))
	}
	fmt.Fprintf(env.Stdout, "(%s total: embed %s, retrieve %s, rerank %s)\n", ms(res.Timing.Total), ms(res.Timing.Embed), ms(res.Timing.Retrieve), ms(res.Timing.Rerank))
	return nil
}

func ms(d time.Duration) string { return fmt.Sprintf("%.0fms", float64(d)/float64(time.Millisecond)) }

func snippet(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func cmdAsk(ctx context.Context, cfg Config, args []string, env Env) error {
	fs := newFlags("ask", env)
	k := fs.Int("k", 6, "sources to retrieve")
	if err := fs.Parse(args); err != nil {
		return err
	}
	q := strings.Join(fs.Args(), " ")
	if q == "" {
		return errors.New("ask: question is required")
	}
	c := cfg.LLM()
	if c == nil {
		return errors.New("ask: set RAG_LLM_URL and RAG_LLM_MODEL")
	}
	m, _ := retrieve.ParseMode(cfg.Mode)
	emb := env.embedder(cfg)
	st, _, err := cfg.OpenStore(ctx, emb)
	if err != nil {
		return err
	}
	defer st.Close()
	p, _ := cfg.Pipeline("ask", m, emb, st, false)
	p.Reranker = cfg.Reranker()
	ans, err := server.Ask(ctx, p, c, q, *k, nil)
	if err != nil {
		return err
	}
	fmt.Fprintln(env.Stdout, ans.Answer)
	fmt.Fprintln(env.Stdout, "\nSources:")
	for i, h := range ans.Sources {
		fmt.Fprintf(env.Stdout, "  [%d] %s %s\n", i+1, h.Chunk.ID, h.Chunk.Title)
	}
	return nil
}

func cmdServe(ctx context.Context, cfg Config, args []string, env Env) error {
	fs := newFlags("serve", env)
	addr := fs.String("addr", ":8080", "listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	m, _ := retrieve.ParseMode(cfg.Mode)
	emb := env.embedder(cfg)
	st, save, err := cfg.OpenStore(ctx, emb)
	if err != nil {
		return err
	}
	defer st.Close()
	p, _ := cfg.Pipeline("serve", m, emb, st, false)
	p.Reranker = cfg.Reranker()
	log := slog.New(slog.NewJSONHandler(env.Stderr, nil))
	srv := &server.Server{
		Pipeline: p, LLM: cfg.LLM(), Persist: save, APIKey: cfg.APIKey, Log: log,
		Indexer: &ingest.Indexer{Splitter: cfg.Splitter(), Embedder: emb, Store: st},
	}
	if cfg.APIKey == "" {
		log.Warn("RAG_API_KEY is not set; the API is unauthenticated")
	}
	log.Info("listening", "addr", *addr, "mode", m, "rerank", p.Reranker != nil, "ask", srv.LLM != nil)
	serve := env.Serve
	if serve == nil {
		serve = listenAndServe
	}
	return serve(ctx, *addr, srv.Handler())
}

func listenAndServe(ctx context.Context, addr string, h http.Handler) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	hs := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServe() }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return hs.Shutdown(sctx)
	}
}

func cmdEval(ctx context.Context, cfg Config, args []string, env Env) error {
	fs := newFlags("eval", env)
	data := fs.String("data", "", "BEIR-format directory (corpus.jsonl, queries.jsonl, qrels/)")
	split := fs.String("split", "test", "qrels split")
	configs := fs.String("configs", "dense,lexical,hybrid,dense+rerank,hybrid+rerank", "comma-separated configs: <dense|lexical|hybrid>[+rerank]")
	baseline := fs.String("baseline", "", "config to compare against (default: first)")
	index := fs.String("index", "", "memory index cache path (default: <data>/ragkit-eval.idx)")
	out := fs.String("out", "", "write report.md and report.json to this directory")
	limit := fs.Int("limit", 0, "evaluate only the first N queries (0 = all)")
	workers := fs.Int("workers", 4, "concurrent queries")
	depth := fs.Int("depth", 0, "chunks requested per query (default 50; the reranker sees max(depth, RAG_CANDIDATES))")
	failures := fs.Int("failures", 15, "misses to list in the report")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *data == "" {
		return errors.New("eval: --data is required")
	}
	ds, err := eval.LoadBEIR(*data, *split)
	if err != nil {
		return err
	}
	if *limit > 0 && *limit < len(ds.QueryIDs) {
		ds.QueryIDs = ds.QueryIDs[:*limit]
	}
	emb := env.embedder(cfg)

	// Evaluation always runs on the exact in-memory store so the numbers
	// measure the model and pipeline, not ANN approximation.
	path := *index
	if path == "" {
		path = strings.TrimRight(*data, "/") + "/ragkit-eval.idx"
	}
	ecfg := cfg
	ecfg.DatabaseURL = ""
	ecfg.IndexPath = path
	st, save, err := ecfg.OpenStore(ctx, emb)
	if err != nil {
		return err
	}
	if n, _ := st.Count(ctx); n == 0 {
		fmt.Fprintf(env.Stderr, "building eval index for %d documents at %s\n", len(ds.Corpus), path)
		ix := &ingest.Indexer{Splitter: cfg.Splitter(), Embedder: emb, Store: st, Progress: progress(env.Stderr)}
		if _, err := ix.Index(ctx, ds.Corpus); err != nil {
			return err
		}
		if err := save(); err != nil {
			return err
		}
	}

	pipes, err := buildPipelines(cfg, *configs, emb, st)
	if err != nil {
		return err
	}
	fmt.Fprintf(env.Stderr, "evaluating %d configs on %d queries\n", len(pipes), len(ds.QueryIDs))
	rep, err := eval.Run(ctx, ds, pipes, eval.Options{Baseline: *baseline, Workers: *workers, Depth: *depth})
	if err != nil {
		return err
	}
	if err := rep.Markdown(env.Stdout, ds, *failures); err != nil {
		return err
	}
	if *out != "" {
		if err := os.MkdirAll(*out, 0o755); err != nil {
			return err
		}
		f, err := os.Create(*out + "/report.md")
		if err != nil {
			return err
		}
		if err := rep.Markdown(f, ds, *failures); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		b, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(*out+"/report.json", b, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(env.Stderr, "wrote %s/report.md and report.json\n", *out)
	}
	return nil
}

func buildPipelines(cfg Config, spec string, emb embed.Embedder, st store.Store) ([]*retrieve.Pipeline, error) {
	var pipes []*retrieve.Pipeline
	for _, name := range strings.Split(spec, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		modeStr, rr := strings.CutSuffix(name, "+rerank")
		m, err := retrieve.ParseMode(modeStr)
		if err != nil {
			return nil, fmt.Errorf("config %q: %w", name, err)
		}
		p, err := cfg.Pipeline(name, m, emb, st, rr)
		if err != nil {
			return nil, err
		}
		pipes = append(pipes, p)
	}
	if len(pipes) == 0 {
		return nil, errors.New("eval: no configs")
	}
	return pipes, nil
}

func cmdSynth(ctx context.Context, cfg Config, args []string, env Env) error {
	fs := newFlags("synth", env)
	corpus := fs.String("corpus", "", "JSONL corpus")
	n := fs.Int("n", 200, "queries to generate")
	out := fs.String("out", "", "output directory (BEIR format)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *corpus == "" || *out == "" {
		return errors.New("synth: --corpus and --out are required")
	}
	c := cfg.LLM()
	if c == nil {
		return errors.New("synth: set RAG_LLM_URL and RAG_LLM_MODEL")
	}
	docs, err := ingest.LoadJSONL(*corpus)
	if err != nil {
		return err
	}
	queries, qrels, err := eval.Synthesize(ctx, c, docs, eval.SynthOptions{N: *n, Splitter: cfg.Splitter()})
	if err != nil {
		return err
	}
	if err := eval.WriteBEIR(*out, "test", docs, queries, qrels); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "wrote %d queries to %s; spot-check queries.jsonl before trusting scores\n", len(queries), *out)
	return nil
}
