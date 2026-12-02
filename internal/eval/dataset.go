package eval

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/ingest"
)

// Dataset is a corpus, queries, and relevance judgments in BEIR layout:
//
//	dir/corpus.jsonl        {"_id" or "id", "title", "text"}
//	dir/queries.jsonl       {"_id" or "id", "text"}
//	dir/qrels/<split>.tsv   query-id <TAB> corpus-id <TAB> score   (header row optional)
type Dataset struct {
	Name     string
	Corpus   []core.Document
	Queries  map[string]string
	Qrels    map[string]Qrels
	QueryIDs []string // judged queries with at least one relevant doc, sorted

	// Evidence, if set, holds each query's gold evidence passages (e.g. the
	// rationale sentences annotators marked). It enables evrecall@k: the
	// share of those passages contained in the top-k retrieved chunks,
	// which is what an LLM would actually be given.
	Evidence map[string][]string
	// Slice, if set, assigns each query to a named group (e.g. SUPPORT vs
	// CONTRADICT) so the report can break results down by it.
	Slice map[string]string
	// Unanswerable, if set, holds queries (id -> text) the corpus is believed
	// not to answer. They get no ranking metrics; they are used to measure
	// abstention: can the pipeline's top score tell them apart from
	// answerable queries?
	Unanswerable map[string]string
	// Answers, if set, holds reference answers (query id -> text) for
	// answer-level evaluation.
	Answers map[string]string
}

// Sample keeps n queries chosen uniformly at random with a fixed seed
// (all of them if n <= 0 or n >= the number available).
func (ds *Dataset) Sample(n int, seed uint64) {
	if n <= 0 || n >= len(ds.QueryIDs) {
		return
	}
	ids := append([]string(nil), ds.QueryIDs...)
	r := rand.New(rand.NewPCG(seed, 11))
	r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	ids = ids[:n]
	sort.Strings(ids)
	ds.QueryIDs = ids
}

// LoadBEIR reads a BEIR-format directory.
func LoadBEIR(dir, split string) (*Dataset, error) {
	corpus, err := ingest.LoadJSONL(filepath.Join(dir, "corpus.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("eval: corpus: %w", err)
	}
	qdocs, err := ingest.LoadJSONL(filepath.Join(dir, "queries.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("eval: queries: %w", err)
	}
	queries := make(map[string]string, len(qdocs))
	for _, q := range qdocs {
		queries[q.ID] = q.Text
	}
	qrels, err := LoadQrels(filepath.Join(dir, "qrels", split+".tsv"))
	if err != nil {
		return nil, err
	}
	return NewDataset(filepath.Base(filepath.Clean(dir)), corpus, queries, qrels)
}

// NewDataset validates inputs and selects the evaluable queries: those with
// text and at least one relevant judgment.
func NewDataset(name string, corpus []core.Document, queries map[string]string, qrels map[string]Qrels) (*Dataset, error) {
	ds := &Dataset{Name: name, Corpus: corpus, Queries: queries, Qrels: qrels}
	for qid, rel := range qrels {
		if _, ok := queries[qid]; !ok {
			continue
		}
		for _, g := range rel {
			if g > 0 {
				ds.QueryIDs = append(ds.QueryIDs, qid)
				break
			}
		}
	}
	sort.Strings(ds.QueryIDs)
	if len(ds.QueryIDs) == 0 {
		return nil, fmt.Errorf("eval: dataset %q has no queries with relevant judgments", name)
	}
	return ds, nil
}

// LoadQrels reads a TREC-style TSV of query-id, corpus-id, score.
func LoadQrels(path string) (map[string]Qrels, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("eval: qrels: %w", err)
	}
	defer f.Close()
	out := map[string]Qrels{}
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		fields := strings.Split(strings.TrimSpace(sc.Text()), "\t")
		if len(fields) == 1 && fields[0] == "" {
			continue
		}
		if len(fields) != 3 {
			return nil, fmt.Errorf("eval: qrels line %d: want 3 tab-separated fields, got %d", line, len(fields))
		}
		g, err := strconv.Atoi(fields[2])
		if err != nil {
			if line == 1 {
				continue // header
			}
			return nil, fmt.Errorf("eval: qrels line %d: bad score %q", line, fields[2])
		}
		if out[fields[0]] == nil {
			out[fields[0]] = Qrels{}
		}
		out[fields[0]][fields[1]] = g
	}
	return out, sc.Err()
}

// WriteBEIR writes queries and qrels (and optionally the corpus) in BEIR layout.
func WriteBEIR(dir, split string, corpus []core.Document, queries map[string]string, qrels map[string]Qrels) error {
	if err := os.MkdirAll(filepath.Join(dir, "qrels"), 0o755); err != nil {
		return err
	}
	if corpus != nil {
		if err := writeJSONL(filepath.Join(dir, "corpus.jsonl"), len(corpus), func(i int) any {
			d := corpus[i]
			return map[string]any{"_id": d.ID, "title": d.Title, "text": d.Text, "meta": d.Meta}
		}); err != nil {
			return err
		}
	}
	qids := make([]string, 0, len(queries))
	for id := range queries {
		qids = append(qids, id)
	}
	sort.Strings(qids)
	if err := writeJSONL(filepath.Join(dir, "queries.jsonl"), len(qids), func(i int) any {
		return map[string]string{"_id": qids[i], "text": queries[qids[i]]}
	}); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("query-id\tcorpus-id\tscore\n")
	for _, qid := range qids {
		docs := make([]string, 0, len(qrels[qid]))
		for d := range qrels[qid] {
			docs = append(docs, d)
		}
		sort.Strings(docs)
		for _, d := range docs {
			fmt.Fprintf(&b, "%s\t%s\t%d\n", qid, d, qrels[qid][d])
		}
	}
	return os.WriteFile(filepath.Join(dir, "qrels", split+".tsv"), []byte(b.String()), 0o644)
}

func writeJSONL(path string, n int, rec func(int) any) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	enc := json.NewEncoder(w)
	for i := range n {
		if err := enc.Encode(rec(i)); err != nil {
			f.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
