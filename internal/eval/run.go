package eval

import (
	"context"
	"fmt"
	"maps"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chasehammett/ragkit/internal/assemble"
	"github.com/chasehammett/ragkit/internal/core"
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
	// Contexts optionally assigns a context builder to a config (by name).
	// Its output is scored as ctx_evrecall (evidence sentences present in
	// the assembled context) and ctx_tokens, using the top ContextK chunks.
	Contexts map[string]*assemble.Builder
	ContextK int // default 10
	// ServeK is how many chunks the answer endpoint sends to the LLM by
	// default (server and CLI `ask` use 6). served_recall@ServeK scores
	// those chunks as they are, without the dedupe-to-documents step, so
	// it measures what actually reaches the model.
	ServeK int
	// AbstainFloor, if set, is a fixed top-score threshold to evaluate
	// (calibrated on train, applied unchanged to dev).
	AbstainFloor *float64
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
	if o.ContextK <= 0 {
		o.ContextK = 10
	}
	if o.ServeK <= 0 {
		o.ServeK = 6
	}
	return o
}

// QueryResult is one query's outcome under one config.
type QueryResult struct {
	QID     string             `json:"qid"`
	Ranked  []string           `json:"ranked"` // top max(Ks) doc IDs
	Metrics map[string]float64 `json:"metrics"`
	// TopScore is the final score of the top hit (NaN-free; 0 if no hits).
	TopScore float64       `json:"top_score"`
	Latency  time.Duration `json:"latency_ns"`
	Rerank   time.Duration `json:"rerank_ns"`
}

// Comparison is a config's primary-metric delta against the baseline.
type Comparison struct {
	Baseline string  `json:"baseline"`
	Delta    float64 `json:"delta"`
	PValue   float64 `json:"p_value"`
	PHolm    float64 `json:"p_holm"`
	Wins     int     `json:"wins"`
	Losses   int     `json:"losses"`
	Ties     int     `json:"ties"`
}

// ConfigResult aggregates one config over the dataset.
type ConfigResult struct {
	Name       string             `json:"name"`
	Config     string             `json:"config"`
	Mean       map[string]float64 `json:"mean"`
	CILow      float64            `json:"ci_low"`
	CIHigh     float64            `json:"ci_high"`
	P50        time.Duration      `json:"p50_ns"`
	P95        time.Duration      `json:"p95_ns"`
	VsBaseline *Comparison        `json:"vs_baseline,omitempty"`
	// BySlice holds per-slice metric means when the dataset defines slices.
	BySlice map[string]map[string]float64 `json:"by_slice,omitempty"`
	// Abstain is set when the dataset has unanswerable queries.
	Abstain *Abstention   `json:"abstain,omitempty"`
	Queries []QueryResult `json:"queries"`
}

// Report is the full output of Run.
type Report struct {
	Dataset string         `json:"dataset"`
	Queries int            `json:"queries"`
	Docs    int            `json:"docs"`
	Chunks  int            `json:"chunks"`
	Options Options        `json:"options"`
	Configs []ConfigResult `json:"configs"`
	// QueryEmbedP50/P95 are the cost of embedding one query, measured once
	// per query before any config runs (see app eval). Per-config latency
	// excludes it, because the embedding cache is warm for every config.
	QueryEmbedP50 time.Duration `json:"query_embed_p50_ns,omitempty"`
	QueryEmbedP95 time.Duration `json:"query_embed_p95_ns,omitempty"`
	// Notes are caveats printed under the results table.
	Notes []string `json:"notes,omitempty"`
}

// Run evaluates each pipeline on every judged query in ds.
func Run(ctx context.Context, ds *Dataset, pipes []*retrieve.Pipeline, opt Options) (*Report, error) {
	opt = opt.withDefaults()
	if len(pipes) == 0 {
		return nil, fmt.Errorf("eval: no pipelines")
	}
	if !primaryComputable(opt.Primary, opt.Ks) {
		return nil, fmt.Errorf("eval: primary metric %q is not computed at cutoffs %v", opt.Primary, opt.Ks)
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
		cr := ConfigResult{Name: p.Name, Config: p.Describe(), Queries: make([]QueryResult, len(ds.QueryIDs))}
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
					metrics := Score(docs, ds.Qrels[qid], opt.Ks)
					maps.Copy(metrics, Served(ids, ds.Qrels[qid], opt.ServeK))
					if ref := ds.Answers[qid]; ref != "" {
						served := res.Hits[:min(opt.ServeK, len(res.Hits))]
						texts := make([]string, len(served))
						for j, h := range served {
							texts[j] = h.Chunk.Text
						}
						metrics[fmt.Sprintf("served_ansrecall@%d", opt.ServeK)] = AnswerRecall(texts, ref)
					}
					if ev := ds.Evidence[qid]; len(ev) > 0 {
						texts := make([]string, len(res.Hits))
						for j, h := range res.Hits {
							texts[j] = h.Chunk.Text
						}
						maps.Copy(metrics, EvidenceRecall(texts, ev, opt.Ks))
					}
					if b := opt.Contexts[p.Name]; b != nil {
						head := res.Hits[:min(opt.ContextK, len(res.Hits))]
						c, err := b.Build(ctx, ds.Queries[qid], head)
						if err != nil {
							errs <- fmt.Errorf("eval: config %q query %s: context: %w", p.Name, qid, err)
							return
						}
						metrics["ctx_tokens"] = float64(c.Tokens)
						if ev := ds.Evidence[qid]; len(ev) > 0 {
							texts := make([]string, len(c.Passages))
							for j, ps := range c.Passages {
								texts[j] = ps.Text
							}
							metrics["ctx_evrecall"] = EvidenceRecall(texts, ev, []int{len(texts)})[fmt.Sprintf("evrecall@%d", len(texts))]
						}
					}
					cr.Queries[i] = QueryResult{
						QID: qid, Ranked: docs, Metrics: metrics, TopScore: topScore(res.Hits),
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
		if len(ds.Unanswerable) > 0 {
			ab, err := abstention(ctx, p, ds, cr.Queries, opt.AbstainFloor)
			if err != nil {
				return nil, err
			}
			cr.Abstain = ab
		}
		if ds.Slice != nil {
			cr.BySlice = sliceMeans(cr.Queries, ds.Slice)
		}
		rep.Configs = append(rep.Configs, cr)
	}

	var base *ConfigResult
	for i := range rep.Configs {
		if rep.Configs[i].Name == opt.Baseline {
			base = &rep.Configs[i]
		}
	}
	b := column(base.Queries, opt.Primary)
	var cmps []*Comparison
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
		cmps = append(cmps, cmp)
	}
	ps := make([]float64, len(cmps))
	for i, c := range cmps {
		ps[i] = c.PValue
	}
	for i, adj := range Holm(ps) {
		cmps[i].PHolm = adj
	}
	return rep, nil
}

func sliceMeans(qs []QueryResult, slice map[string]string) map[string]map[string]float64 {
	groups := map[string][]QueryResult{}
	for _, q := range qs {
		if s, ok := slice[q.QID]; ok {
			groups[s] = append(groups[s], q)
		}
	}
	out := map[string]map[string]float64{}
	for s, g := range groups {
		out[s] = map[string]float64{"n": float64(len(g))}
		for m := range g[0].Metrics {
			out[s][m] = Mean(column(g, m))
		}
	}
	return out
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

func primaryComputable(primary string, ks []int) bool {
	name, kStr, ok := strings.Cut(primary, "@")
	if !ok {
		return false
	}
	switch name {
	case "ndcg", "recall", "precision", "map", "mrr", "hit", "judged", "evrecall":
	default:
		return false
	}
	for _, k := range ks {
		if strconv.Itoa(k) == kStr {
			return true
		}
	}
	return false
}

func topScore(hits []core.Hit) float64 {
	if len(hits) == 0 {
		return math.Inf(-1)
	}
	return hits[0].Score
}

// Abstention measures whether a pipeline's top score separates answerable
// from unanswerable queries, which is what a "no relevant results"
// threshold relies on.
type Abstention struct {
	Unanswerable int `json:"unanswerable"`
	// AUROC is the probability that a random answerable query's top score
	// exceeds a random unanswerable one's (0.5 = no signal, 1 = perfect).
	AUROC float64 `json:"auroc"`
	// At the threshold that keeps 90% of answerable queries, the share of
	// unanswerable queries that would be correctly declined.
	Threshold90     float64 `json:"threshold_at_90_recall"`
	DeclinedAtRec90 float64 `json:"declined_at_90_recall"`
	// When Options.AbstainFloor is set (a threshold chosen on another
	// split), the share of answerable queries it keeps and of unanswerable
	// queries it declines on this split.
	Floor           *float64 `json:"floor,omitempty"`
	KeptAtFloor     float64  `json:"kept_at_floor,omitempty"`
	DeclinedAtFloor float64  `json:"declined_at_floor,omitempty"`
}

func abstention(ctx context.Context, p *retrieve.Pipeline, ds *Dataset, answered []QueryResult, floor *float64) (*Abstention, error) {
	ids := make([]string, 0, len(ds.Unanswerable))
	for id := range ds.Unanswerable {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var neg []float64
	for _, id := range ids {
		res, err := p.Search(ctx, ds.Unanswerable[id], 1, nil)
		if err != nil {
			return nil, fmt.Errorf("eval: config %q unanswerable %s: %w", p.Name, id, err)
		}
		neg = append(neg, topScore(res.Hits))
	}
	pos := make([]float64, len(answered))
	for i, q := range answered {
		pos[i] = q.TopScore
	}
	ab := &Abstention{Unanswerable: len(neg), AUROC: AUROC(pos, neg)}
	sorted := append([]float64(nil), pos...)
	sort.Float64s(sorted)
	if len(sorted) > 0 {
		ab.Threshold90 = sorted[int(math.Floor(0.1*float64(len(sorted))))]
		declined := 0
		for _, s := range neg {
			if s < ab.Threshold90 {
				declined++
			}
		}
		ab.DeclinedAtRec90 = safeDiv(float64(declined), float64(len(neg)))
	}
	if floor != nil {
		f := *floor
		kept, declined := 0, 0
		for _, s := range pos {
			if s >= f {
				kept++
			}
		}
		for _, s := range neg {
			if s < f {
				declined++
			}
		}
		ab.Floor = &f
		ab.KeptAtFloor = safeDiv(float64(kept), float64(len(pos)))
		ab.DeclinedAtFloor = safeDiv(float64(declined), float64(len(neg)))
	}
	return ab, nil
}

// AUROC is the Mann-Whitney estimate of P(pos > neg), counting ties as 1/2.
func AUROC(pos, neg []float64) float64 {
	if len(pos) == 0 || len(neg) == 0 {
		return 0.5
	}
	var wins float64
	for _, a := range pos {
		for _, b := range neg {
			switch {
			case a > b:
				wins++
			case a == b:
				wins += 0.5
			}
		}
	}
	return wins / float64(len(pos)*len(neg))
}
