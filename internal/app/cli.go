package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/eval"
	"github.com/chasehammett/ragkit/internal/ingest"
	"github.com/chasehammett/ragkit/internal/llm"
	"github.com/chasehammett/ragkit/internal/rerank"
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
  rag answers --data DIR [flags]                score generated answers against reference answers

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
		"serve": cmdServe, "eval": cmdEval, "answers": cmdAnswers,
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
	if cfg.EmbedURL == "hashing" {
		// Built-in, model-free embedder for CI and smoke tests: lexical
		// results are unaffected, dense results are meaningless.
		return embed.Hashing{Dim: 256}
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
		var skipped []string
		docs, skipped, err = ingest.LoadDirSkipped(*dir)
		for _, s := range skipped {
			fmt.Fprintf(env.Stderr, "skipped %s\n", s)
		}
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
	explicit := false
	fs.Visit(func(f *flag.Flag) { explicit = explicit || f.Name == "mode" || f.Name == "rerank" })
	emb := env.embedder(cfg)
	st, _, err := cfg.OpenStore(ctx, emb)
	if err != nil {
		return err
	}
	defer st.Close()
	var p *retrieve.Pipeline
	if cfg.PipelineFile != "" && !explicit {
		p, _, err = cfg.Serving("search", emb, st)
	} else {
		p, err = cfg.Pipeline("search", m, emb, st, *rr)
	}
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
	emb := env.embedder(cfg)
	st, _, err := cfg.OpenStore(ctx, emb)
	if err != nil {
		return err
	}
	defer st.Close()
	p, b, err := cfg.Serving("ask", emb, st)
	if err != nil {
		return err
	}
	ans, err := server.Ask(ctx, p, c, b, q, *k, nil)
	if err != nil {
		return err
	}
	fmt.Fprintln(env.Stdout, ans.Answer)
	if len(ans.InvalidCitations) > 0 {
		fmt.Fprintf(env.Stderr, "warning: answer cites sources that do not exist: %v\n", ans.InvalidCitations)
	}
	if ans.Uncited {
		fmt.Fprintln(env.Stderr, "warning: answer cites no sources")
	}
	fmt.Fprintln(env.Stdout, "\nSources:")
	for _, s := range ans.Sources {
		fmt.Fprintf(env.Stdout, "  [%d] %s %s\n", s.N, s.ChunkID, s.Title)
	}
	return nil
}

func cmdServe(ctx context.Context, cfg Config, args []string, env Env) error {
	fs := newFlags("serve", env)
	addr := fs.String("addr", ":8080", "listen address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	emb := env.embedder(cfg)
	st, save, err := cfg.OpenStore(ctx, emb)
	if err != nil {
		return err
	}
	defer st.Close()
	p, b, err := cfg.Serving("serve", emb, st)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(env.Stderr, nil))
	srv := &server.Server{
		Pipeline: p, Context: b, LLM: cfg.LLM(), Persist: save, APIKey: cfg.APIKey, Log: log,
		Indexer: &ingest.Indexer{Splitter: cfg.Splitter(), Embedder: emb, Store: st},
	}
	if cfg.APIKey == "" {
		log.Warn("RAG_API_KEY is not set; the API is unauthenticated")
	}
	log.Info("listening", "addr", *addr, "pipeline", p.Describe(), "ask", srv.LLM != nil)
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
	data := fs.String("data", "", "dataset directory")
	format := fs.String("format", "beir", "dataset format: beir (corpus.jsonl, queries.jsonl, qrels/), scifact (original AllenAI release, evidence-based relevance), or wixqa")
	split := fs.String("split", "test", "split: qrels/<split>.tsv for beir, claims_<split>.jsonl for scifact")
	configs := fs.String("configs", "dense,lexical,hybrid,dense+rerank,hybrid+rerank", "comma-separated configs: <dense|lexical|hybrid>[+rerank]")
	configFile := fs.String("config-file", "", "JSON array of pipeline specs (overrides --configs)")
	rerankers := fs.String("rerankers", "", "named rerankers for config files: name=url,name=url (RAG_RERANK_URL is \"default\")")
	cacheDir := fs.String("rerank-cache", "", "directory for persistent reranker score caches (one file per reranker name)")
	llmCache := fs.String("llm-cache", "", "file for a persistent cache of LLM outputs used by query transforms")
	baseline := fs.String("baseline", "", "config to compare against (default: first)")
	index := fs.String("index", "", "memory index cache path (default: <data>/ragkit-eval.idx)")
	out := fs.String("out", "", "write report.md, report.json, and TREC runs (runs/) to this directory")
	storeKind := fs.String("store", "memory", "memory (exact search, the default) or postgres (RAG_DATABASE_URL; pgvector HNSW + ts_rank_cd, the deployed path)")
	expect := fs.String("expect", "", `JSON {"config": min primary metric}: exit 1 if any listed config scores lower (a regression gate)`)
	expectTol := fs.Float64("expect-tol", 0.002, "tolerance for --expect")
	limit := fs.Int("limit", 0, "evaluate only the first N queries (0 = all)")
	sample := fs.Int("sample", 0, "evaluate a seeded random sample of N queries (0 = all)")
	seed := fs.Uint64("seed", 42, "seed for --sample")
	selectOut := fs.String("select", "", "write the best config (by the primary metric) as a one-element config file to this path")
	workers := fs.Int("workers", 4, "concurrent queries")
	depth := fs.Int("depth", 0, "chunks requested per query (default 50)")
	failures := fs.Int("failures", 15, "misses to list in the report")
	abstainFloor := fs.Float64("abstain-floor", math.NaN(), "evaluate this fixed top-score floor for abstention (calibrate on train, apply to dev)")
	abstain := fs.Bool("abstain", true, "also search the dataset's unanswerable queries to measure abstention (scifact)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *data == "" {
		return errors.New("eval: --data is required")
	}
	var ds *eval.Dataset
	var err error
	switch *format {
	case "beir":
		ds, err = eval.LoadBEIR(*data, *split)
	case "scifact":
		ds, err = eval.LoadSciFact(*data, *split)
	case "wixqa":
		ds, err = eval.LoadWixQA(*data, *split)
	default:
		err = fmt.Errorf("eval: unknown --format %q", *format)
	}
	if err != nil {
		return err
	}
	ds.Sample(*sample, *seed)
	if !*abstain {
		ds.Unanswerable = nil
	}
	if *limit > 0 && *limit < len(ds.QueryIDs) {
		ds.QueryIDs = ds.QueryIDs[:*limit]
	}

	var specs []Spec
	if *configFile != "" {
		if specs, err = LoadSpecs(*configFile); err != nil {
			return err
		}
	} else if specs, err = simpleSpecs(*configs); err != nil {
		return err
	}
	urls, err := ParseRerankers(*rerankers)
	if err != nil {
		return err
	}
	if cfg.RerankURL != "" {
		if _, ok := urls["default"]; !ok {
			urls["default"] = cfg.RerankURL
		}
	}
	rs := &rerankerSet{urls: urls, format: rerank.Format(cfg.RerankFormat), cacheDir: *cacheDir}
	defer rs.Close()

	// Query embeddings are memoized so N configs embed each query once.
	emb := &embed.Memo{Inner: env.embedder(cfg)}

	if *storeKind == "postgres" {
		if cfg.DatabaseURL == "" {
			return errors.New("eval: --store postgres needs RAG_DATABASE_URL")
		}
		// One table per dataset and split, so runs never mix corpora.
		cfg.Table = "eval_" + strings.NewReplacer("-", "_", ".", "_").Replace(ds.Name)
	} else if *storeKind != "memory" {
		return fmt.Errorf("eval: --store must be memory or postgres, not %q", *storeKind)
	}
	st, err := evalStore(ctx, cfg, env, ds, *data, *index, emb, *storeKind == "postgres")
	if err != nil {
		return err
	}
	defer st.Close()

	lm := cfg.LLM()
	if lm != nil && *llmCache != "" {
		c, err := llm.OpenCache(lm, cfg.LLMModel, *llmCache)
		if err != nil {
			return err
		}
		defer c.Close()
		lm = c
	}
	pipes, ctxs, err := pipelines(specs, emb, st, rs, lm)
	if err != nil {
		return err
	}
	// Embed every query once before any config runs. Otherwise the first
	// config that embeds pays for it and later ones hit the cache, which
	// made dense look ~10x slower than hybrid in earlier reports.
	var embedP50, embedP95 time.Duration
	if usesDense(specs) {
		texts := make([]string, len(ds.QueryIDs))
		for i, q := range ds.QueryIDs {
			texts[i] = ds.Queries[q]
		}
		d, err := emb.Warm(ctx, texts)
		if err != nil {
			return err
		}
		f := make([]float64, len(d))
		for i, x := range d {
			f[i] = float64(x)
		}
		embedP50, embedP95 = time.Duration(eval.Percentile(f, 0.50)), time.Duration(eval.Percentile(f, 0.95))
	}
	fmt.Fprintf(env.Stderr, "evaluating %d configs on %d queries\n", len(pipes), len(ds.QueryIDs))
	opts := eval.Options{Baseline: *baseline, Workers: *workers, Depth: *depth, Contexts: ctxs}
	if !math.IsNaN(*abstainFloor) {
		opts.AbstainFloor = abstainFloor
	}
	rep, err := eval.Run(ctx, ds, pipes, opts)
	if err != nil {
		return err
	}
	rep.QueryEmbedP50, rep.QueryEmbedP95 = embedP50, embedP95
	if h := rs.cacheHits(); h > 0 {
		rep.Notes = append(rep.Notes, fmt.Sprintf("%d rerank scores came from the cache, so latency for reranked configs is understated. Delete the cache (or omit --rerank-cache) to time reranking.", h))
	}
	if st := rs.stats(); st != "" {
		fmt.Fprintf(env.Stderr, "rerank cache: %s\n", st)
	}
	if err := rep.Markdown(env.Stdout, ds, *failures); err != nil {
		return err
	}
	if *selectOut != "" {
		best := selectBest(rep, specs)
		b, _ := json.MarshalIndent([]Spec{best}, "", "  ")
		if err := os.WriteFile(*selectOut, append(b, '\n'), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(env.Stderr, "selected %q -> %s\n", best.Name, *selectOut)
	}
	if *out != "" {
		if err := writeReports(*out, rep, ds, *failures); err != nil {
			return err
		}
		fmt.Fprintf(env.Stderr, "wrote %s/report.md, report.json, runs/\n", *out)
	}
	if *expect != "" {
		return checkExpect(*expect, *expectTol, rep, env)
	}
	return nil
}

// checkExpect compares each listed config's primary metric with its
// committed baseline and fails on a drop larger than tol.
func checkExpect(path string, tol float64, rep *eval.Report, env Env) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var want map[string]float64
	if err := json.Unmarshal(b, &want); err != nil {
		return fmt.Errorf("eval: --expect %s: %w", path, err)
	}
	got := map[string]float64{}
	for _, c := range rep.Configs {
		got[c.Name] = c.Mean[rep.Options.Primary]
	}
	var fails []string
	for name, w := range want {
		g, ok := got[name]
		switch {
		case !ok:
			fails = append(fails, fmt.Sprintf("%s: not evaluated", name))
		case g < w-tol:
			fails = append(fails, fmt.Sprintf("%s: %s %.4f < expected %.4f", name, rep.Options.Primary, g, w))
		default:
			fmt.Fprintf(env.Stderr, "expect ok: %s %s %.4f (expected %.4f)\n", name, rep.Options.Primary, g, w)
		}
	}
	if len(fails) > 0 {
		sort.Strings(fails)
		return fmt.Errorf("eval: regression: %s", strings.Join(fails, "; "))
	}
	return nil
}

func writeReports(dir string, rep *eval.Report, ds *eval.Dataset, failures int) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.Create(dir + "/report.md")
	if err != nil {
		return err
	}
	if err := rep.Markdown(f, ds, failures); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(rep, "", "  ")
	if err := os.WriteFile(dir+"/report.json", b, 0o644); err != nil {
		return err
	}
	return rep.WriteTREC(dir+"/runs", ds)
}

// evalStore opens (building on first use) the exact in-memory index that
// eval and answers run on, cached at index (default <data>/ragkit-eval.idx).
// Evaluation always uses the in-memory store so the numbers measure the
// model and pipeline, not ANN approximation.
func evalStore(ctx context.Context, cfg Config, env Env, ds *eval.Dataset, data, index string, emb embed.Embedder, postgres bool) (store.Store, error) {
	path := index
	if path == "" {
		path = strings.TrimRight(data, "/") + "/ragkit-eval.idx"
	}
	ecfg := cfg
	if !postgres {
		ecfg.DatabaseURL = ""
	}
	ecfg.IndexPath = path
	st, save, err := ecfg.OpenStore(ctx, emb)
	if err != nil {
		return nil, err
	}
	if n, _ := st.Count(ctx); n == 0 {
		where := path
		if postgres {
			where = "Postgres table " + ecfg.Table
		}
		fmt.Fprintf(env.Stderr, "building eval index for %d documents at %s\n", len(ds.Corpus), where)
		ix := &ingest.Indexer{Splitter: cfg.Splitter(), Embedder: emb, Store: st, Progress: progress(env.Stderr)}
		if _, err := ix.Index(ctx, ds.Corpus); err != nil {
			return nil, err
		}
		if err := save(); err != nil {
			return nil, err
		}
	}
	return st, nil
}

// usesDense reports whether any spec embeds queries.
func usesDense(specs []Spec) bool {
	for _, s := range specs {
		if s.Mode != "lexical" {
			return true
		}
	}
	return false
}

// simpleSpecs turns "dense,hybrid+rerank" into specs using the default reranker.
func simpleSpecs(list string) ([]Spec, error) {
	var specs []Spec
	for _, name := range strings.Split(list, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		mode, rr := strings.CutSuffix(name, "+rerank")
		s := Spec{Name: name, Mode: mode}
		if rr {
			s.Reranker = "default"
		}
		specs = append(specs, s)
	}
	if len(specs) == 0 {
		return nil, errors.New("eval: no configs")
	}
	return specs, nil
}
