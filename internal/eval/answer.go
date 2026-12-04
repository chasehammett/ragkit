package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/chasehammett/ragkit/internal/lexical"
	"github.com/chasehammett/ragkit/internal/llm"
)

// Answer-level evaluation.
//
// Retrieval metrics say whether the right article was found. These say
// whether the answer built from it is any good, against the reference
// answers written by the dataset's experts (WixQA). Deterministic metrics
// need no model and run on every config:
//
//	ans_ctx_recall  share of the reference answer's content terms present
//	                in the context the model was given (can it be answered?)
//	ans_f1          token F1 between generated and reference answer
//	                (SQuAD normalization; what the WixQA paper reports)
//	cite_valid      the answer cites only sources that exist
//	cited           the answer cites at least one source, or refuses
//	cite_relevant   share of cited sources from a labeled-relevant document
//	refused         the answer says the documents do not contain it
//
// An optional LLM judge adds correctness (correct / partial / incorrect
// against the reference) and faithfulness (every claim supported by the
// cited sources). A judge is only trusted after its agreement with human
// labels is measured (CohenKappa over the exported review file).

// GeneratedAnswer is what the system under test produced for one question.
type GeneratedAnswer struct {
	Answer  string
	Refused bool
	// Sources are the passages given to the model, in prompt order
	// (source [n] is Sources[n-1]).
	Sources []AnswerSource
	// Citations are the valid source numbers cited; Invalid the others.
	Citations []int
	Invalid   []int
	Tokens    int
}

// AnswerSource is one numbered passage in the prompt.
type AnswerSource struct {
	DocID string `json:"doc_id"`
	Text  string `json:"text"`
}

// AskFunc produces an answer for a question.
type AskFunc func(ctx context.Context, question string) (GeneratedAnswer, error)

// AnswerItem is one question's answer-level result.
type AnswerItem struct {
	QID          string   `json:"qid"`
	Question     string   `json:"question"`
	Reference    string   `json:"reference"`
	Answer       string   `json:"answer"`
	Cited        []int    `json:"cited"`
	InvalidCites []int    `json:"invalid_cites,omitempty"`
	CitedDocs    []string `json:"cited_docs,omitempty"`
	Refused      bool     `json:"refused"`
	CtxTokens    int      `json:"ctx_tokens"`
	// Metrics holds ans_ctx_recall, ans_f1, cite_valid, cited, refused and
	// (when anything was cited) cite_relevant.
	Metrics map[string]float64 `json:"metrics"`
	// Judge fields are set when a judge model ran.
	JudgeCorrect  string `json:"judge_correct,omitempty"` // correct, partial, incorrect
	JudgeFaithful *bool  `json:"judge_faithful,omitempty"`
	JudgeRaw      string `json:"judge_raw,omitempty"`
	// Human fields are left blank for a reviewer to fill in, then read back
	// with ReadHumanLabels to measure judge agreement.
	HumanCorrect  string `json:"human_correct"`
	HumanFaithful *bool  `json:"human_faithful"`
}

// AnswerReport aggregates answer-level results.
type AnswerReport struct {
	Dataset string             `json:"dataset"`
	Config  string             `json:"config"`
	Model   string             `json:"model"`
	Judge   string             `json:"judge,omitempty"`
	Mean    map[string]float64 `json:"mean"`
	// JudgeShares holds the share of correct/partial/incorrect and faithful.
	JudgeShares map[string]float64 `json:"judge_shares,omitempty"`
	Items       []AnswerItem       `json:"items"`
}

// RunAnswers asks every question in ds that has a reference answer and
// scores the answers. judge may be nil.
func RunAnswers(ctx context.Context, ds *Dataset, ask AskFunc, judge llm.Completer, workers int) (*AnswerReport, error) {
	if len(ds.Answers) == 0 {
		return nil, fmt.Errorf("eval: dataset %s has no reference answers", ds.Name)
	}
	if workers <= 0 {
		workers = 1
	}
	var qids []string
	for _, q := range ds.QueryIDs {
		if ds.Answers[q] != "" {
			qids = append(qids, q)
		}
	}
	items := make([]AnswerItem, len(qids))
	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				it, err := scoreOne(ctx, ds, qids[i], ask, judge)
				mu.Lock()
				if err != nil && firstErr == nil {
					firstErr = err
				}
				items[i] = it
				mu.Unlock()
			}
		}()
	}
	for i := range qids {
		mu.Lock()
		stop := firstErr != nil
		mu.Unlock()
		if stop {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	rep := &AnswerReport{Dataset: ds.Name, Items: items, Mean: map[string]float64{}}
	counts := map[string]int{}
	for _, it := range items {
		for k, v := range it.Metrics {
			rep.Mean[k] += v
			counts[k]++
		}
	}
	for k := range rep.Mean {
		rep.Mean[k] /= float64(counts[k])
	}
	if judge != nil {
		rep.JudgeShares = map[string]float64{}
		n, nf := 0, 0
		for _, it := range items {
			if it.JudgeCorrect != "" {
				rep.JudgeShares[it.JudgeCorrect]++
				n++
			}
			if it.JudgeFaithful != nil {
				nf++
				if *it.JudgeFaithful {
					rep.JudgeShares["faithful"]++
				}
			}
		}
		for _, k := range []string{"correct", "partial", "incorrect"} {
			if n > 0 {
				rep.JudgeShares[k] /= float64(n)
			}
		}
		if nf > 0 {
			rep.JudgeShares["faithful"] /= float64(nf)
		}
	}
	return rep, nil
}

func scoreOne(ctx context.Context, ds *Dataset, qid string, ask AskFunc, judge llm.Completer) (AnswerItem, error) {
	q, ref := ds.Queries[qid], ds.Answers[qid]
	g, err := ask(ctx, q)
	if err != nil {
		return AnswerItem{}, fmt.Errorf("eval: answer %s: %w", qid, err)
	}
	it := AnswerItem{QID: qid, Question: q, Reference: ref, Answer: g.Answer, Cited: g.Citations,
		InvalidCites: g.Invalid, Refused: g.Refused, CtxTokens: g.Tokens, Metrics: map[string]float64{}}
	texts := make([]string, len(g.Sources))
	for i, s := range g.Sources {
		texts[i] = s.Text
	}
	it.Metrics["ans_ctx_recall"] = AnswerRecall(texts, ref)
	it.Metrics["refused"] = b2f(g.Refused)
	it.Metrics["cite_valid"] = b2f(len(g.Invalid) == 0)
	it.Metrics["cited"] = b2f(len(g.Citations) > 0 || g.Refused)
	if !g.Refused {
		it.Metrics["ans_f1"] = TokenF1(g.Answer, ref)
	}
	if len(g.Citations) > 0 {
		rel := 0
		for _, n := range g.Citations {
			d := g.Sources[n-1].DocID
			it.CitedDocs = append(it.CitedDocs, d)
			if ds.Qrels[qid][d] > 0 {
				rel++
			}
		}
		it.Metrics["cite_relevant"] = float64(rel) / float64(len(g.Citations))
	}
	if judge != nil && !g.Refused {
		raw, err := judge.Complete(ctx, judgeSystem, judgePrompt(q, ref, g))
		if err != nil {
			return AnswerItem{}, fmt.Errorf("eval: judge %s: %w", qid, err)
		}
		it.JudgeRaw = raw
		it.JudgeCorrect, it.JudgeFaithful = parseJudgment(raw)
	}
	return it, nil
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

const judgeSystem = `You grade answers from a documentation assistant. Be strict and literal.
Reply with one JSON object and nothing else:
{"correctness": "correct" | "partial" | "incorrect", "faithful": true | false}
correctness compares the ANSWER to the REFERENCE written by a support expert:
correct = it gives the reference's key steps or facts and nothing that contradicts it;
partial = some key facts are right but important ones are missing;
incorrect = wrong, contradicts the reference, or does not answer.
faithful = every factual claim in the ANSWER is supported by the SOURCES it was given.`

func judgePrompt(q, ref string, g GeneratedAnswer) string {
	var b strings.Builder
	fmt.Fprintf(&b, "QUESTION:\n%s\n\nREFERENCE:\n%s\n\nSOURCES:\n", q, ref)
	for i, s := range g.Sources {
		fmt.Fprintf(&b, "[%d] %s\n\n", i+1, s.Text)
	}
	fmt.Fprintf(&b, "ANSWER:\n%s\n", g.Answer)
	return b.String()
}

var jsonObj = regexp.MustCompile(`(?s)\{.*\}`)

// parseJudgment reads the judge's JSON, tolerating surrounding text.
// Unparseable output yields empty fields, which count as "not judged".
func parseJudgment(raw string) (string, *bool) {
	var v struct {
		Correctness string `json:"correctness"`
		Faithful    *bool  `json:"faithful"`
	}
	m := jsonObj.FindString(raw)
	if m == "" || json.Unmarshal([]byte(m), &v) != nil {
		return "", nil
	}
	c := strings.ToLower(strings.TrimSpace(v.Correctness))
	switch c {
	case "correct", "partial", "incorrect":
	default:
		c = ""
	}
	return c, v.Faithful
}

// AnswerRecall is the share of the reference's distinct content terms
// (lexical.Tokenize: lowercased, stopwords dropped, S-stemmed) that appear
// anywhere in texts. 1 means every term the expert used is available.
func AnswerRecall(texts []string, ref string) float64 {
	want := map[string]bool{}
	for _, t := range lexical.Tokenize(ref) {
		want[t] = true
	}
	if len(want) == 0 {
		return 0
	}
	have := map[string]bool{}
	for _, s := range texts {
		for _, t := range lexical.Tokenize(s) {
			if want[t] {
				have[t] = true
			}
		}
	}
	return float64(len(have)) / float64(len(want))
}

// TokenF1 is SQuAD-style token F1: lowercase, strip punctuation and the
// articles a/an/the, then F1 over the bag of tokens.
func TokenF1(pred, ref string) float64 {
	p, r := squadTokens(pred), squadTokens(ref)
	if len(p) == 0 || len(r) == 0 {
		if len(p) == len(r) {
			return 1
		}
		return 0
	}
	count := map[string]int{}
	for _, t := range r {
		count[t]++
	}
	same := 0
	for _, t := range p {
		if count[t] > 0 {
			same++
			count[t]--
		}
	}
	if same == 0 {
		return 0
	}
	prec, rec := float64(same)/float64(len(p)), float64(same)/float64(len(r))
	return 2 * prec * rec / (prec + rec)
}

func squadTokens(s string) []string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return ' '
		}
		return unicode.ToLower(r)
	}, s)
	var out []string
	for _, w := range strings.Fields(s) {
		if w != "a" && w != "an" && w != "the" {
			out = append(out, w)
		}
	}
	return out
}

// CohenKappa measures agreement between two raters on the same items,
// corrected for chance: 1 = perfect, 0 = chance level. Items where either
// label is empty are skipped; n is how many were compared.
func CohenKappa(a, b []string) (kappa float64, n int) {
	pa, pb := map[string]float64{}, map[string]float64{}
	agree := 0.0
	for i := range min(len(a), len(b)) {
		if a[i] == "" || b[i] == "" {
			continue
		}
		n++
		pa[a[i]]++
		pb[b[i]]++
		if a[i] == b[i] {
			agree++
		}
	}
	if n == 0 {
		return math.NaN(), 0
	}
	po := agree / float64(n)
	pe := 0.0
	for k, v := range pa {
		pe += (v / float64(n)) * (pb[k] / float64(n))
	}
	if pe == 1 {
		return 1, n
	}
	return (po - pe) / (1 - pe), n
}

// JudgeAgreement compares judge labels with the human labels filled into
// the review file. It returns kappa and n for correctness and faithfulness.
func JudgeAgreement(items []AnswerItem) (kc float64, nc int, kf float64, nf int) {
	var jc, hc, jf, hf []string
	for _, it := range items {
		jc, hc = append(jc, it.JudgeCorrect), append(hc, it.HumanCorrect)
		jf, hf = append(jf, boolLabel(it.JudgeFaithful)), append(hf, boolLabel(it.HumanFaithful))
	}
	kc, nc = CohenKappa(jc, hc)
	kf, nf = CohenKappa(jf, hf)
	return
}

func boolLabel(b *bool) string {
	if b == nil {
		return ""
	}
	return fmt.Sprint(*b)
}

// WriteReview writes one JSON object per item, for a human to fill in
// human_correct and human_faithful.
func (r *AnswerReport) WriteReview(w io.Writer) error {
	enc := json.NewEncoder(w)
	for _, it := range r.Items {
		if err := enc.Encode(it); err != nil {
			return err
		}
	}
	return nil
}

// ReadReview reads a review file written by WriteReview (with human labels
// filled in).
func ReadReview(r io.Reader) ([]AnswerItem, error) {
	var out []AnswerItem
	dec := json.NewDecoder(r)
	for dec.More() {
		var it AnswerItem
		if err := dec.Decode(&it); err != nil {
			return nil, fmt.Errorf("eval: review file: %w", err)
		}
		out = append(out, it)
	}
	return out, nil
}

// Markdown renders the answer report.
func (r *AnswerReport) Markdown(w io.Writer) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Answer evaluation: %s\n\n", r.Dataset)
	fmt.Fprintf(&b, "%d questions with reference answers. Config `%s`, generator `%s`", len(r.Items), cell(r.Config), cell(r.Model))
	if r.Judge != "" {
		fmt.Fprintf(&b, ", judge `%s`", cell(r.Judge))
	}
	b.WriteString(".\n\n| metric | mean | what it measures |\n|---|---:|---|\n")
	desc := map[string]string{
		"ans_ctx_recall": "reference answer terms present in the context given to the model",
		"ans_f1":         "token F1 vs the expert answer (non-refusals only)",
		"cite_valid":     "answers citing only sources that exist",
		"cited":          "answers citing at least one source, or refusing",
		"cite_relevant":  "cited sources from a labeled-relevant article",
		"refused":        "answers saying the documents do not contain it",
	}
	keys := make([]string, 0, len(r.Mean))
	for k := range r.Mean {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "| %s | %.3f | %s |\n", k, r.Mean[k], desc[k])
	}
	if r.JudgeShares != nil {
		b.WriteString("\n| judge label | share |\n|---|---:|\n")
		for _, k := range []string{"correct", "partial", "incorrect", "faithful"} {
			fmt.Fprintf(&b, "| %s | %.3f |\n", k, r.JudgeShares[k])
		}
		b.WriteString("\nJudge labels are not trusted until compared with human labels (`rag answers --agreement review.jsonl`).\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}
