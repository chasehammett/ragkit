package eval

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Markdown renders the report. failures is how many zero-score queries of
// the best config to list for error analysis (0 to skip).
func (r *Report) Markdown(w io.Writer, ds *Dataset, failures int) error {
	var b strings.Builder
	o := r.Options
	fmt.Fprintf(&b, "# Retrieval evaluation: %s\n\n", r.Dataset)
	fmt.Fprintf(&b, "%d judged queries, %d documents, %d chunks. Retrieval depth %d chunks, deduped to documents. ", r.Queries, r.Docs, r.Chunks, o.Depth)
	fmt.Fprintf(&b, "Significance: paired randomization test on %s vs `%s` (%d permutations); CI is a 95%% bootstrap.\n\n", o.Primary, o.Baseline, o.Permutations)

	metrics := []string{o.Primary}
	for _, m := range []string{"mrr", "recall", "evrecall", "judged"} {
		for _, k := range o.Ks {
			name := fmt.Sprintf("%s@%d", m, k)
			if name == o.Primary || (m == "mrr" || m == "judged") && k != 10 || (m == "recall" || m == "evrecall") && k < 5 {
				continue
			}
			if len(r.Configs) > 0 {
				if _, ok := r.Configs[0].Mean[name]; !ok {
					continue
				}
			}
			metrics = append(metrics, name)
		}
	}

	for _, name := range []string{fmt.Sprintf("served_recall@%d", o.ServeK), fmt.Sprintf("served_ansrecall@%d", o.ServeK), fmt.Sprintf("served_docs@%d", o.ServeK)} {
		if len(r.Configs) > 0 {
			if _, ok := r.Configs[0].Mean[name]; ok {
				metrics = append(metrics, name)
			}
		}
	}
	b.WriteString("| config | " + strings.Join(metrics, " | ") + " | 95% CI | Δ vs base | p | p (Holm) | W/L/T | p50 | p95 |\n")
	b.WriteString("|---" + strings.Repeat("|---:", len(metrics)+7) + "|\n")
	for _, c := range r.Configs {
		fmt.Fprintf(&b, "| %s |", cell(c.Name))
		for _, m := range metrics {
			fmt.Fprintf(&b, " %.4f |", c.Mean[m])
		}
		fmt.Fprintf(&b, " [%.4f, %.4f] |", c.CILow, c.CIHigh)
		if c.VsBaseline != nil {
			v := c.VsBaseline
			fmt.Fprintf(&b, " %+.4f | %s | %s | %d/%d/%d |", v.Delta, fmtP(v.PValue), fmtP(v.PHolm), v.Wins, v.Losses, v.Ties)
		} else {
			b.WriteString(" baseline | | | |")
		}
		fmt.Fprintf(&b, " %s | %s |\n", ms(c.P50), ms(c.P95))
	}
	if r.QueryEmbedP50 > 0 {
		fmt.Fprintf(&b, "\nLatency is per query with the query embedding already cached, so configs are timed alike. Embedding a query costs p50 %s, p95 %s on top, for every config that uses dense retrieval.\n", ms(r.QueryEmbedP50), ms(r.QueryEmbedP95))
	}
	for _, n := range r.Notes {
		fmt.Fprintf(&b, "\n> %s\n", n)
	}
	b.WriteString("\nConfigs:\n\n")
	for _, c := range r.Configs {
		fmt.Fprintf(&b, "- `%s`: %s\n", c.Name, c.Config)
	}

	if len(r.Configs) > 0 && len(r.Configs[0].BySlice) > 0 {
		var slices []string
		for s := range r.Configs[0].BySlice {
			slices = append(slices, s)
		}
		sort.Strings(slices)
		fmt.Fprintf(&b, "\n## %s by slice\n\n| config |", o.Primary)
		for _, s := range slices {
			fmt.Fprintf(&b, " %s (n=%.0f) |", s, r.Configs[0].BySlice[s]["n"])
		}
		b.WriteString("\n|---" + strings.Repeat("|---:", len(slices)) + "|\n")
		for _, c := range r.Configs {
			fmt.Fprintf(&b, "| %s |", cell(c.Name))
			for _, s := range slices {
				fmt.Fprintf(&b, " %.4f |", c.BySlice[s][o.Primary])
			}
			b.WriteString("\n")
		}
	}

	var withCtx, withAbs []ConfigResult
	for _, c := range r.Configs {
		if _, ok := c.Mean["ctx_tokens"]; ok {
			withCtx = append(withCtx, c)
		}
		if c.Abstain != nil {
			withAbs = append(withAbs, c)
		}
	}
	if len(withCtx) > 0 {
		fmt.Fprintf(&b, "\n## Assembled context (top %d chunks)\n\n", o.ContextK)
		b.WriteString("ctx_evrecall: share of annotated evidence sentences present in the text handed to the LLM.\n\n")
		b.WriteString("| config | ctx_evrecall | mean tokens | evidence per 100 tokens |\n|---|---:|---:|---:|\n")
		for _, c := range withCtx {
			fmt.Fprintf(&b, "| %s | %.4f | %.0f | %.3f |\n", cell(c.Name), c.Mean["ctx_evrecall"], c.Mean["ctx_tokens"],
				safeDiv(100*c.Mean["ctx_evrecall"], c.Mean["ctx_tokens"]))
		}
	}
	if len(withAbs) > 0 {
		fmt.Fprintf(&b, "\n## Abstention (%d unanswerable queries)\n\n", withAbs[0].Abstain.Unanswerable)
		b.WriteString("Can the top hit's score tell answerable from unanswerable queries? AUROC 0.5 = no signal, 1.0 = perfect. ")
		b.WriteString("Declined = share of unanswerable queries below the threshold that still keeps 90% of answerable ones.\n\n")
		b.WriteString("| config | AUROC | declined @ 90% kept | threshold |\n|---|---:|---:|---:|\n")
		for _, c := range withAbs {
			fmt.Fprintf(&b, "| %s | %.3f | %.3f | %.4g |\n", cell(c.Name), c.Abstain.AUROC, c.Abstain.DeclinedAtRec90, c.Abstain.Threshold90)
		}
		if f := withAbs[0].Abstain.Floor; f != nil {
			fmt.Fprintf(&b, "\nFixed floor %.4g (chosen on another split), applied unchanged here:\n\n| config | answerable kept | unanswerable declined |\n|---|---:|---:|\n", *f)
			for _, c := range withAbs {
				fmt.Fprintf(&b, "| %s | %.3f | %.3f |\n", cell(c.Name), c.Abstain.KeptAtFloor, c.Abstain.DeclinedAtFloor)
			}
		}
	}

	if failures > 0 && ds != nil && len(r.Configs) > 0 {
		best := r.Configs[0]
		for _, c := range r.Configs[1:] {
			if c.Mean[o.Primary] > best.Mean[o.Primary] {
				best = c
			}
		}
		titles := map[string]string{}
		for _, d := range ds.Corpus {
			titles[d.ID] = d.Title
		}
		var misses []QueryResult
		for _, q := range best.Queries {
			if q.Metrics[o.Primary] == 0 {
				misses = append(misses, q)
			}
		}
		sort.Slice(misses, func(i, j int) bool { return misses[i].QID < misses[j].QID })
		fmt.Fprintf(&b, "\n## Misses for best config `%s` (%d queries with %s = 0)\n\n", best.Name, len(misses), o.Primary)
		for i, q := range misses {
			if i == failures {
				fmt.Fprintf(&b, "...and %d more (see JSON report).\n", len(misses)-failures)
				break
			}
			fmt.Fprintf(&b, "- **%s** %s\n", q.QID, oneLine(ds.Queries[q.QID], 160))
			var want []string
			for d, g := range ds.Qrels[q.QID] {
				if g > 0 {
					want = append(want, fmt.Sprintf("%s (%s)", d, oneLine(titles[d], 70)))
				}
			}
			sort.Strings(want)
			fmt.Fprintf(&b, "  - expected: %s\n", strings.Join(want, "; "))
			if len(q.Ranked) > 0 {
				fmt.Fprintf(&b, "  - got #1: %s (%s)\n", q.Ranked[0], oneLine(titles[q.Ranked[0]], 70))
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func fmtP(p float64) string {
	if p < 0.001 {
		return "<0.001"
	}
	return fmt.Sprintf("%.3f", p)
}

func ms(d time.Duration) string { return fmt.Sprintf("%.0fms", float64(d)/float64(time.Millisecond)) }

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > n {
		return string([]rune(s)[:n]) + "…"
	}
	return s
}

// WriteTREC writes one TREC run file per config (<dir>/<name>.run, lines
// "qid Q0 docid rank score tag") and the qrels (<dir>/qrels.txt, lines
// "qid 0 docid grade"), so any standard scorer (trec_eval, ir_measures,
// ranx) can check the numbers independently of this package.
func (r *Report) WriteTREC(dir string, ds *Dataset) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var q strings.Builder
	for _, qid := range ds.QueryIDs {
		docs := make([]string, 0, len(ds.Qrels[qid]))
		for d := range ds.Qrels[qid] {
			docs = append(docs, d)
		}
		sort.Strings(docs)
		for _, d := range docs {
			fmt.Fprintf(&q, "%s 0 %s %d\n", qid, d, ds.Qrels[qid][d])
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "qrels.txt"), []byte(q.String()), 0o644); err != nil {
		return err
	}
	for _, c := range r.Configs {
		var b strings.Builder
		tag := runTag(c.Name)
		for _, qr := range c.Queries {
			for i, d := range qr.Ranked {
				fmt.Fprintf(&b, "%s Q0 %s %d %d %s\n", qr.QID, d, i+1, len(qr.Ranked)-i, tag)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, tag+".run"), []byte(b.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func runTag(name string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '/' || r == '\t' {
			return '_'
		}
		return r
	}, name)
}

// cell escapes a value for a markdown table cell.
func cell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }
