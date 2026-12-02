package eval

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/chasehammett/ragkit/internal/retrieve"
)

// Options control an evaluation run.
type Options struct {
	Ks []int // cutoffs; default 1,3,5,10,20
	// Depth is chunks requested per query before dedupe to documents.
	// Default 50, matching retrieve.Pipeline's default Candidates, so the
	// reranker sees the same candidate count in eval as in production.
	// Raise it (and Candidates) together if documents have many chunks.
	Depth        int
	Workers      int    // concurrent queries per config; default 4
	Primary      string // metric used for CIs and significance; default ndcg@10
	Baseline     string // config name others are compared against; default first config
	Permutations int    // randomization-test permutations; default 10000
	Resamples    int    // bootstrap resamples; default 2000
	Seed         uint64
}

func (o Options) withDefaults() Options {
	if len(o.Ks) == 0 {
		o.Ks = []int{1, 3, 5, 10, 20}
	}
	sort.Ints(o.Ks)
	if o.Depth <= 0 {
		o.Depth = 50
	}
	if o.Workers <= 0 {
		o.Workers = 4
	}
	if o.Primary == "" {
		o.Primary = "ndcg@10"
	}
	if o.Permutations <= 0 {
		o.Permutations = 10000
	}
	if o.Resamples <= 0 {
		o.Resamples = 2000
	}
	if o.Seed == 0 {
		o.Seed = 42
	}
	return o
}

// QueryResult is one query's outcome under one config.
type QueryResult struct {
	QID     string             `json:"qid"`
	Ranked  []string           `json:"ranked"` // top max(Ks) doc IDs
	Metrics map[string]float64 `json:"metrics"`
	Latency time.Duration      `json:"latency_ns"`
	Rerank  time.Duration      `json:"rerank_ns"`
}

// Comparison is a config's primary-metric delta against the baseline.
type Comparison struct {
	Baseline string  `json:"baseline"`
	Delta    float64 `json:"delta"`
	PValue   float64 `json:"p_value"`
	Wins     int     `json:"wins"`
	Losses   int     `json:"losses"`
	Ties     int     `json:"ties"`
}

// ConfigResult aggregates one config over the dataset.
type ConfigResult struct {
	Name       string             `json:"name"`
	Mean       map[string]float64 `json:"mean"`
	CILow      float64            `json:"ci_low"`
	CIHigh     float64            `json:"ci_high"`
	P50        time.Duration      `json:"p50_ns"`
	P95        time.Duration      `json:"p95_ns"`
	VsBaseline *Comparison        `json:"vs_baseline,omitempty"`
	Queries    []QueryResult      `json:"queries"`
}

// Report is the full output of Run.
type Report struct {
	Dataset string         `json:"dataset"`
	Queries int            `json:"queries"`
	Docs    int            `json:"docs"`
	Chunks  int            `json:"chunks"`
	Options Options        `json:"options"`
	Configs []ConfigResult `json:"configs"`
}

// Run evaluates each pipeline on every judged query in ds.
func Run(ctx context.Context, ds *Dataset, pipes []*retrieve.Pipeline, opt Options) (*Report, error) {
	opt = opt.withDefaults()
	if len(pipes) == 0 {
		return nil, fmt.Errorf("eval: no pipelines")
	}
	names := map[string]bool{}
	for _, p := range pipes {
		if names[p.Name] {
			return nil, fmt.Errorf("eval: duplicate config name %q", p.Name)
		}
		names[p.Name] = true
	}
	if opt.Baseline == "" {
		opt.Baseline = pipes[0].Name
	}
	if !names[opt.Baseline] {
		return nil, fmt.Errorf("eval: baseline %q is not one of the configs", opt.Baseline)
	}
	maxK := opt.Ks[len(opt.Ks)-1]
	rep := &Report{Dataset: ds.Name, Queries: len(ds.QueryIDs), Docs: len(ds.Corpus), Options: opt}
	if len(pipes) > 0 && pipes[0].Store != nil {
		rep.Chunks, _ = pipes[0].Store.Count(ctx)
	}

	for _, p := range pipes {
		cr := ConfigResult{Name: p.Name, Queries: make([]QueryResult, len(ds.QueryIDs))}
		jobs := make(chan int)
		errs := make(chan error, opt.Workers)
		var wg sync.WaitGroup
		for range opt.Workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					qid := ds.QueryIDs[i]
					res, err := p.Search(ctx, ds.Queries[qid], opt.Depth, nil)
					if err != nil {
						errs <- fmt.Errorf("eval: config %q query %s: %w", p.Name, qid, err)
						return
					}
					ids := make([]string, len(res.Hits))
					for j, h := range res.Hits {
						ids[j] = h.Chunk.DocID
					}
					docs := DedupeDocs(ids)
					if len(docs) > maxK {
						docs = docs[:maxK]
					}
					cr.Queries[i] = QueryResult{
						QID: qid, Ranked: docs, Metrics: Score(docs, ds.Qrels[qid], opt.Ks),
						Latency: res.Timing.Total, Rerank: res.Timing.Rerank,
					}
				}
			}()
		}
		var sendErr error
	send:
		for i := range ds.QueryIDs {
			select {
			case jobs <- i:
			case err := <-errs:
				sendErr = err
				break send
			case <-ctx.Done():
				sendErr = ctx.Err()
				break send
			}
		}
		close(jobs)
		wg.Wait()
		close(errs)
		if sendErr == nil {
			sendErr = <-errs
		}
		if sendErr != nil {
			return nil, sendErr
		}
		aggregate(&cr, opt)
		rep.Configs = append(rep.Configs, cr)
	}

	var base *ConfigResult
	for i := range rep.Configs {
		if rep.Configs[i].Name == opt.Baseline {
			base = &rep.Configs[i]
		}
	}
	b := column(base.Queries, opt.Primary)
	for i := range rep.Configs {
		c := &rep.Configs[i]
		if c == base {
			continue
		}
		a := column(c.Queries, opt.Primary)
		diff, p := PairedRandomization(a, b, opt.Permutations, opt.Seed)
		cmp := &Comparison{Baseline: base.Name, Delta: diff, PValue: p}
		for j := range a {
			switch {
			case a[j] > b[j]+1e-12:
				cmp.Wins++
			case a[j] < b[j]-1e-12:
				cmp.Losses++
			default:
				cmp.Ties++
			}
		}
		c.VsBaseline = cmp
	}
	return rep, nil
}

func column(qs []QueryResult, metric string) []float64 {
	out := make([]float64, len(qs))
	for i, q := range qs {
		out[i] = q.Metrics[metric]
	}
	return out
}

func aggregate(cr *ConfigResult, opt Options) {
	cr.Mean = map[string]float64{}
	if len(cr.Queries) == 0 {
		return
	}
	for m := range cr.Queries[0].Metrics {
		cr.Mean[m] = Mean(column(cr.Queries, m))
	}
	cr.CILow, cr.CIHigh = BootstrapCI(column(cr.Queries, opt.Primary), 0.95, opt.Resamples, opt.Seed)
	lat := make([]float64, len(cr.Queries))
	for i, q := range cr.Queries {
		lat[i] = float64(q.Latency)
	}
	cr.P50 = time.Duration(Percentile(lat, 0.50))
	cr.P95 = time.Duration(Percentile(lat, 0.95))
}
