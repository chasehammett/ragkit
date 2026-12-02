package eval

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/chasehammett/ragkit/internal/core"
)

// LoadSciFact reads the original AllenAI SciFact release (Wadden et al.,
// EMNLP 2020), not the BEIR conversion:
//
//	dir/corpus.jsonl        {"doc_id", "title", "abstract": [sentences...]}
//	dir/claims_<split>.jsonl {"id", "claim", "evidence": {doc_id: [{"sentences": [i...], "label"}]}, "cited_doc_ids"}
//
// BEIR marks every cited abstract relevant. Here relevance comes from the
// expert annotations instead: an abstract is relevant (grade 1) only if
// annotators marked rationale sentences in it; cited abstracts without
// evidence are judged non-relevant (grade 0). Claims with no evidence at
// all are dropped, since nothing in the corpus is known to answer them.
//
// The dataset also carries each claim's rationale sentences (for
// evrecall@k) and a slice label: SUPPORT, CONTRADICT, or MIXED.
func LoadSciFact(dir, split string) (*Dataset, error) {
	type rawDoc struct {
		DocID    int      `json:"doc_id"`
		Title    string   `json:"title"`
		Abstract []string `json:"abstract"`
	}
	sentences := map[string][]string{}
	var corpus []core.Document
	if err := eachLine(filepath.Join(dir, "corpus.jsonl"), func(b []byte) error {
		var d rawDoc
		if err := json.Unmarshal(b, &d); err != nil {
			return err
		}
		id := strconv.Itoa(d.DocID)
		sents := make([]string, len(d.Abstract))
		for i, s := range d.Abstract {
			sents[i] = strings.TrimSpace(s)
		}
		sentences[id] = sents
		corpus = append(corpus, core.Document{ID: id, Title: d.Title, Text: strings.Join(sents, " ")})
		return nil
	}); err != nil {
		return nil, fmt.Errorf("eval: scifact corpus: %w", err)
	}

	type evSet struct {
		Sentences []int  `json:"sentences"`
		Label     string `json:"label"`
	}
	type claim struct {
		ID       int                `json:"id"`
		Claim    string             `json:"claim"`
		Evidence map[string][]evSet `json:"evidence"`
		Cited    []int              `json:"cited_doc_ids"`
	}
	queries := map[string]string{}
	qrels := map[string]Qrels{}
	evidence := map[string][]string{}
	slice := map[string]string{}
	if err := eachLine(filepath.Join(dir, "claims_"+split+".jsonl"), func(b []byte) error {
		var c claim
		if err := json.Unmarshal(b, &c); err != nil {
			return err
		}
		qid := strconv.Itoa(c.ID)
		queries[qid] = c.Claim
		rel := Qrels{}
		for _, d := range c.Cited {
			rel[strconv.Itoa(d)] = 0
		}
		labels := map[string]bool{}
		for doc, sets := range c.Evidence {
			sents, ok := sentences[doc]
			if !ok {
				return fmt.Errorf("claim %d cites unknown document %s", c.ID, doc)
			}
			rel[doc] = 1
			for _, set := range sets {
				labels[set.Label] = true
				for _, i := range set.Sentences {
					if i < 0 || i >= len(sents) {
						return fmt.Errorf("claim %d: sentence %d out of range for document %s", c.ID, i, doc)
					}
					evidence[qid] = append(evidence[qid], sents[i])
				}
			}
		}
		qrels[qid] = rel
		switch {
		case len(labels) > 1:
			slice[qid] = "MIXED"
		case len(labels) == 1:
			for l := range labels {
				slice[qid] = l
			}
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("eval: scifact claims: %w", err)
	}
	for qid, ev := range evidence {
		seen := map[string]bool{}
		uniq := ev[:0]
		for _, s := range ev {
			if !seen[s] {
				seen[s] = true
				uniq = append(uniq, s)
			}
		}
		evidence[qid] = uniq
	}
	ds, err := NewDataset("scifact-"+split, corpus, queries, qrels)
	if err != nil {
		return nil, err
	}
	ds.Evidence, ds.Slice = evidence, slice
	ds.Unanswerable = map[string]string{}
	for qid, text := range queries {
		if len(evidence[qid]) == 0 {
			ds.Unanswerable[qid] = text
		}
	}
	return ds, nil
}

func eachLine(path string, fn func([]byte) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	n := 0
	for sc.Scan() {
		n++
		if len(strings.TrimSpace(sc.Text())) == 0 {
			continue
		}
		if err := fn(sc.Bytes()); err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
	}
	return sc.Err()
}
