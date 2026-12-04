// Package eval measures retrieval quality against labeled relevance
// judgments (qrels) and compares pipeline configurations with paired
// significance tests.
//
// Metric definitions follow trec_eval / pytrec_eval as used by BEIR, so
// numbers are comparable with published leaderboards:
//
//	ndcg@k     linear gain (grade), log2 discount, ideal from all judged-relevant docs
//	recall@k   |relevant in top k| / |relevant|
//	precision@k |relevant in top k| / k
//	mrr@k      1 / rank of the first relevant doc within k, else 0
//	map@k      sum of precision at each relevant rank within k, / |relevant|
//	hit@k      1 if any relevant doc is in the top k
//	judged@k   share of the top k that has any judgment (relevant or not);
//	           low values mean scores rest on unjudged documents
//	evrecall@k share of gold evidence passages contained in the top k
//	           retrieved chunks (only when the dataset carries evidence)
package eval

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Qrels maps document ID to graded relevance. Grades <= 0 are non-relevant.
type Qrels map[string]int

// Score computes every metric at every cutoff for one ranked list of doc IDs.
func Score(ranked []string, rel Qrels, ks []int) map[string]float64 {
	out := map[string]float64{}
	nRel := 0
	var grades []int
	for _, g := range rel {
		if g > 0 {
			nRel++
			grades = append(grades, g)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(grades)))
	for _, k := range ks {
		var dcg, idcg, apSum float64
		hits, judged := 0, 0
		firstRank := 0
		for i := 0; i < k && i < len(ranked); i++ {
			g, ok := rel[ranked[i]]
			if ok {
				judged++
			}
			if g <= 0 {
				continue
			}
			hits++
			if firstRank == 0 {
				firstRank = i + 1
			}
			dcg += float64(g) / math.Log2(float64(i+2))
			apSum += float64(hits) / float64(i+1)
		}
		for i := 0; i < k && i < len(grades); i++ {
			idcg += float64(grades[i]) / math.Log2(float64(i+2))
		}
		name := func(m string) string { return fmt.Sprintf("%s@%d", m, k) }
		out[name("ndcg")] = safeDiv(dcg, idcg)
		out[name("recall")] = safeDiv(float64(hits), float64(nRel))
		out[name("precision")] = float64(hits) / float64(k)
		out[name("judged")] = float64(judged) / float64(k)
		out[name("map")] = safeDiv(apSum, float64(nRel))
		if firstRank > 0 {
			out[name("mrr")] = 1 / float64(firstRank)
			out[name("hit")] = 1
		} else {
			out[name("mrr")] = 0
			out[name("hit")] = 0
		}
	}
	return out
}

func safeDiv(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	return a / b
}

// DedupeDocs maps a ranked chunk list to a ranked document list, keeping each
// document at the rank of its best chunk.
func DedupeDocs(chunkDocIDs []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(chunkDocIDs))
	for _, d := range chunkDocIDs {
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

// EvidenceRecall returns, for each k, the share of evidence passages that
// appear (whitespace-normalized substring match) in at least one of the top
// k chunk texts. Matching on text rather than chunk IDs keeps it independent
// of how the chunker split the document.
func EvidenceRecall(chunkTexts, evidence []string, ks []int) map[string]float64 {
	out := map[string]float64{}
	norm := make([]string, len(chunkTexts))
	for i, t := range chunkTexts {
		norm[i] = normalizeSpace(t)
	}
	firstHit := make([]int, len(evidence)) // rank of first containing chunk, or -1
	for j, e := range evidence {
		firstHit[j] = -1
		ne := normalizeSpace(e)
		for i, t := range norm {
			if strings.Contains(t, ne) {
				firstHit[j] = i
				break
			}
		}
	}
	for _, k := range ks {
		found := 0
		for _, r := range firstHit {
			if r >= 0 && r < k {
				found++
			}
		}
		out[fmt.Sprintf("evrecall@%d", k)] = safeDiv(float64(found), float64(len(evidence)))
	}
	return out
}

func normalizeSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// Served scores the first k chunk doc IDs exactly as an answer endpoint
// would send them (duplicates included). served_recall@k is the share of
// relevant documents with at least one chunk in those k; served_docs@k is
// how many distinct documents the k chunks come from.
func Served(chunkDocs []string, rel Qrels, k int) map[string]float64 {
	if len(chunkDocs) > k {
		chunkDocs = chunkDocs[:k]
	}
	seen := map[string]bool{}
	nrel, found := 0, 0
	for _, d := range chunkDocs {
		if seen[d] {
			continue
		}
		seen[d] = true
		if rel[d] > 0 {
			found++
		}
	}
	for _, g := range rel {
		if g > 0 {
			nrel++
		}
	}
	out := map[string]float64{fmt.Sprintf("served_docs@%d", k): float64(len(seen))}
	if nrel > 0 {
		out[fmt.Sprintf("served_recall@%d", k)] = float64(found) / float64(nrel)
	}
	return out
}
