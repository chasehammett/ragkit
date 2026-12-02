package eval

import (
	"fmt"
	"io"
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
	for _, m := range []string{"mrr", "recall"} {
		for _, k := range o.Ks {
			name := fmt.Sprintf("%s@%d", m, k)
			if name == o.Primary || (m == "mrr" && k != 10) || (m == "recall" && k < 5) {
				continue
			}
			metrics = append(metrics, name)
		}
	}

	b.WriteString("| config | " + strings.Join(metrics, " | ") + " | 95% CI | Δ vs base | p | W/L/T | p50 | p95 |\n")
	b.WriteString("|---" + strings.Repeat("|---:", len(metrics)+6) + "|\n")
	for _, c := range r.Configs {
		fmt.Fprintf(&b, "| %s |", c.Name)
		for _, m := range metrics {
			fmt.Fprintf(&b, " %.4f |", c.Mean[m])
		}
		fmt.Fprintf(&b, " [%.4f, %.4f] |", c.CILow, c.CIHigh)
		if c.VsBaseline != nil {
			v := c.VsBaseline
			fmt.Fprintf(&b, " %+.4f | %s | %d/%d/%d |", v.Delta, fmtP(v.PValue), v.Wins, v.Losses, v.Ties)
		} else {
			b.WriteString(" baseline | | |")
		}
		fmt.Fprintf(&b, " %s | %s |\n", ms(c.P50), ms(c.P95))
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
