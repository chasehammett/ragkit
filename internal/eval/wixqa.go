package eval

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"sort"

	"github.com/chasehammett/ragkit/internal/core"
)

// LoadWixQA reads the WixQA benchmark (Cohen et al., 2025; MIT license) as
// published at huggingface.co/datasets/Wix/WixQA:
//
//	dir/wix_kb_corpus/wix_kb_corpus.jsonl  {"id","title","contents","url","article_type"}
//	dir/<config>/test.jsonl               {"question","answer","article_ids"}
//
// Splits:
//
//	expertwritten, simulated, synthetic  one whole config
//	dev   all of simulated + a seeded half of expertwritten (100)
//	test  the other half of expertwritten (100); touch once
//
// Every cited article is relevant (grade 1). The expert answers are kept in
// Dataset.Answers as references for answer-level evaluation. Each document
// carries meta article_type (article, feature_request, known_issue).
func LoadWixQA(dir, split string) (*Dataset, error) {
	type rawDoc struct {
		ID, Title, Contents, URL string
		Type                     string `json:"article_type"`
	}
	var corpus []core.Document
	known := map[string]bool{}
	if err := eachLine(filepath.Join(dir, "wix_kb_corpus", "wix_kb_corpus.jsonl"), func(b []byte) error {
		var d rawDoc
		if err := json.Unmarshal(b, &d); err != nil {
			return err
		}
		known[d.ID] = true
		corpus = append(corpus, core.Document{ID: d.ID, Title: d.Title, Text: d.Contents,
			Meta: map[string]string{"article_type": d.Type, "url": d.URL}})
		return nil
	}); err != nil {
		return nil, fmt.Errorf("eval: wixqa corpus: %w", err)
	}

	type item struct {
		qid, config string
		Question    string   `json:"question"`
		Answer      string   `json:"answer"`
		ArticleIDs  []string `json:"article_ids"`
	}
	load := func(config, prefix string) ([]item, error) {
		var out []item
		n := 0
		err := eachLine(filepath.Join(dir, config, "test.jsonl"), func(b []byte) error {
			var it item
			if err := json.Unmarshal(b, &it); err != nil {
				return err
			}
			it.qid, it.config = fmt.Sprintf("%s-%04d", prefix, n), config
			n++
			out = append(out, it)
			return nil
		})
		return out, err
	}
	var items []item
	switch split {
	case "expertwritten", "simulated", "synthetic":
		prefix := map[string]string{"expertwritten": "ew", "simulated": "sim", "synthetic": "syn"}[split]
		var err error
		if items, err = load("wixqa_"+split, prefix); err != nil {
			return nil, fmt.Errorf("eval: wixqa %s: %w", split, err)
		}
	case "dev", "test":
		ew, err := load("wixqa_expertwritten", "ew")
		if err != nil {
			return nil, fmt.Errorf("eval: wixqa expertwritten: %w", err)
		}
		dev, test := halves(ew)
		if split == "test" {
			items = test
		} else {
			sim, err := load("wixqa_simulated", "sim")
			if err != nil {
				return nil, fmt.Errorf("eval: wixqa simulated: %w", err)
			}
			items = append(dev, sim...)
		}
	default:
		return nil, fmt.Errorf("eval: unknown wixqa split %q (want dev, test, expertwritten, simulated, synthetic)", split)
	}

	queries := map[string]string{}
	qrels := map[string]Qrels{}
	answers := map[string]string{}
	slice := map[string]string{}
	for _, it := range items {
		rel := Qrels{}
		for _, a := range it.ArticleIDs {
			if !known[a] {
				return nil, fmt.Errorf("eval: wixqa %s cites unknown article %s", it.qid, a)
			}
			rel[a] = 1
		}
		queries[it.qid], qrels[it.qid], answers[it.qid], slice[it.qid] = it.Question, rel, it.Answer, it.config
	}
	ds, err := NewDataset("wixqa-"+split, corpus, queries, qrels)
	if err != nil {
		return nil, err
	}
	ds.Answers, ds.Slice = answers, slice
	return ds, nil
}

// halves splits items 50/50 with a fixed seed, so dev and test never change.
func halves[T any](items []T) (first, second []T) {
	idx := make([]int, len(items))
	for i := range idx {
		idx[i] = i
	}
	rand.New(rand.NewPCG(2026, 5)).Shuffle(len(idx), func(i, j int) { idx[i], idx[j] = idx[j], idx[i] })
	cut := (len(idx) + 1) / 2
	a, b := append([]int(nil), idx[:cut]...), append([]int(nil), idx[cut:]...)
	sort.Ints(a)
	sort.Ints(b)
	for _, i := range a {
		first = append(first, items[i])
	}
	for _, i := range b {
		second = append(second, items[i])
	}
	return first, second
}
