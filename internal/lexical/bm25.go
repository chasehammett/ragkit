// Package lexical is an in-memory Okapi BM25 index.
//
// Dense retrieval misses exact identifiers, acronyms, part numbers, and rare
// terms; BM25 catches them. Hybrid retrieval fuses both.
package lexical

import (
	"math"
	"strings"
	"unicode"

	"github.com/chasehammett/ragkit/internal/topk"
)

// Params are the BM25 free parameters. Zero values mean k1=0.9, b=0.4
// (the Anserini/Pyserini defaults tuned on MS MARCO).
type Params struct {
	K1 float64
	B  float64
}

type posting struct {
	doc int
	tf  int
}

// Index is an append-only BM25 index over integer document slots.
// It is not safe for concurrent writes; concurrent Search calls are safe
// once building is done.
type Index struct {
	p        Params
	postings map[string][]posting
	docLen   []int
	totalLen int
}

// New returns an empty index.
func New(p Params) *Index {
	if p.K1 == 0 {
		p.K1 = 0.9
	}
	if p.B == 0 {
		p.B = 0.4
	}
	return &Index{p: p, postings: map[string][]posting{}}
}

// Add indexes text and returns its slot number (0, 1, 2, ...).
func (ix *Index) Add(text string) int {
	slot := len(ix.docLen)
	tf := map[string]int{}
	toks := Tokenize(text)
	for _, t := range toks {
		tf[t]++
	}
	for t, n := range tf {
		ix.postings[t] = append(ix.postings[t], posting{doc: slot, tf: n})
	}
	ix.docLen = append(ix.docLen, len(toks))
	ix.totalLen += len(toks)
	return slot
}

// IDF is the BM25 inverse document frequency of an already-tokenized term
// (0 for terms not in the index).
func (ix *Index) IDF(term string) float64 {
	df := float64(len(ix.postings[term]))
	if df == 0 {
		return 0
	}
	n := float64(len(ix.docLen))
	return math.Log(1 + (n-df+0.5)/(df+0.5))
}

// Len is the number of indexed slots.
func (ix *Index) Len() int { return len(ix.docLen) }

// Result is a scored slot.
type Result struct {
	Slot  int
	Score float64
}

// Search returns up to k slots by descending BM25 score. If allow is non-nil,
// only slots for which allow(slot) is true are considered.
func (ix *Index) Search(query string, k int, allow func(int) bool) []Result {
	n := len(ix.docLen)
	if n == 0 || k <= 0 {
		return nil
	}
	avgdl := float64(ix.totalLen) / float64(n)
	if avgdl == 0 {
		return nil
	}
	scores := map[int]float64{}
	// Query-term frequency: a term repeated in the query counts that many
	// times (as in Lucene, which scores each occurrence as its own clause).
	// Query expansion (RM3) relies on this to weight terms.
	qtf := map[string]int{}
	var order []string
	for _, t := range Tokenize(query) {
		if qtf[t] == 0 {
			order = append(order, t)
		}
		qtf[t]++
	}
	for _, t := range order {
		pl := ix.postings[t]
		if len(pl) == 0 {
			continue
		}
		df := float64(len(pl))
		idf := math.Log(1 + (float64(n)-df+0.5)/(df+0.5))
		for _, p := range pl {
			if allow != nil && !allow(p.doc) {
				continue
			}
			tf := float64(p.tf)
			norm := ix.p.K1 * (1 - ix.p.B + ix.p.B*float64(ix.docLen[p.doc])/avgdl)
			scores[p.doc] += float64(qtf[t]) * idf * tf * (ix.p.K1 + 1) / (tf + norm)
		}
	}
	c := topk.Collector{K: k}
	for slot, sc := range scores {
		c.Push(slot, sc)
	}
	items := c.Results()
	out := make([]Result, len(items))
	for i, it := range items {
		out[i] = Result{Slot: it.Slot, Score: it.Score}
	}
	return out
}

// Tokenize lowercases, splits on non-alphanumerics, drops English stopwords,
// and applies the Harman S-stemmer (plural folding).
func Tokenize(s string) []string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := words[:0]
	for _, w := range words {
		if stopwords[w] {
			continue
		}
		out = append(out, sStem(w))
	}
	return out
}

// sStem is the Harman (1991) S-stemmer.
func sStem(w string) string {
	n := len(w)
	switch {
	case n > 3 && strings.HasSuffix(w, "ies") && !strings.HasSuffix(w, "eies") && !strings.HasSuffix(w, "aies"):
		return w[:n-3] + "y"
	case n > 2 && strings.HasSuffix(w, "es") && !strings.HasSuffix(w, "aes") && !strings.HasSuffix(w, "ees") && !strings.HasSuffix(w, "oes"):
		return w[:n-1]
	case n > 1 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "us") && !strings.HasSuffix(w, "ss"):
		return w[:n-1]
	}
	return w
}

// Lucene's English stopword set.
var stopwords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be but by for if in into is it no not of on or such
		that the their then there these they this to was will with`) {
		stopwords[w] = true
	}
}
