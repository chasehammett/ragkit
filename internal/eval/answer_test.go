package eval

import (
	"bytes"
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/core"
)

func TestTokenF1(t *testing.T) {
	if f := TokenF1("The cat sat.", "a cat sat"); f != 1 {
		t.Fatalf("normalized match: %v", f)
	}
	if f := TokenF1("cat", "cat sat"); math.Abs(f-2.0/3) > 1e-9 {
		t.Fatalf("partial: %v", f)
	}
	if TokenF1("dog", "cat") != 0 || TokenF1("", "cat") != 0 || TokenF1("", "") != 1 {
		t.Fatal("edge cases")
	}
}

func TestAnswerRecall(t *testing.T) {
	ref := "Open Settings, then click Domains and connect the domain."
	if r := AnswerRecall([]string{"Open Settings > Domains. Connect a domain there; click Save."}, ref); r != 1 {
		t.Fatalf("all terms present: %v", r)
	}
	if r := AnswerRecall([]string{"Settings page"}, ref); r <= 0 || r >= 1 {
		t.Fatalf("partial: %v", r)
	}
	if AnswerRecall(nil, ref) != 0 || AnswerRecall([]string{"x"}, "the and of") != 0 {
		t.Fatal("empty")
	}
}

func TestCohenKappa(t *testing.T) {
	if k, n := CohenKappa([]string{"a", "b", "a", "b"}, []string{"a", "b", "a", "b"}); k != 1 || n != 4 {
		t.Fatalf("perfect: %v %d", k, n)
	}
	// Agreement no better than chance.
	if k, _ := CohenKappa([]string{"a", "a", "b", "b"}, []string{"a", "b", "a", "b"}); math.Abs(k) > 1e-9 {
		t.Fatalf("chance: %v", k)
	}
	// Unlabeled items are skipped.
	if _, n := CohenKappa([]string{"a", "", "b"}, []string{"a", "b", ""}); n != 1 {
		t.Fatalf("n = %d", n)
	}
	if k, n := CohenKappa(nil, nil); !math.IsNaN(k) || n != 0 {
		t.Fatal("empty")
	}
}

func TestParseJudgment(t *testing.T) {
	c, f := parseJudgment("Sure.\n{\"correctness\": \"Partial\", \"faithful\": false}\n")
	if c != "partial" || f == nil || *f {
		t.Fatalf("%q %v", c, f)
	}
	if c, f := parseJudgment("no json here"); c != "" || f != nil {
		t.Fatal("garbage should be unjudged")
	}
	if c, _ := parseJudgment(`{"correctness":"great"}`); c != "" {
		t.Fatal("unknown label should be unjudged")
	}
}

type judgeFake struct{ out string }

func (j judgeFake) Complete(context.Context, string, string) (string, error) { return j.out, nil }

func TestRunAnswers(t *testing.T) {
	ds, err := NewDataset("t", []core.Document{{ID: "kb1"}, {ID: "kb2"}},
		map[string]string{"q1": "how do I connect a domain", "q2": "refund policy", "q3": "no reference"},
		map[string]Qrels{"q1": {"kb1": 1}, "q2": {"kb2": 1}, "q3": {"kb1": 1}})
	if err != nil {
		t.Fatal(err)
	}
	ds.Answers = map[string]string{"q1": "Open Settings and click Domains.", "q2": "Refunds within 14 days."}
	ask := func(_ context.Context, q string) (GeneratedAnswer, error) {
		if strings.HasPrefix(q, "how") {
			return GeneratedAnswer{
				Answer:    "Open Settings, click Domains [1]. See also [3].",
				Sources:   []AnswerSource{{DocID: "kb1", Text: "Open Settings > Domains, click Connect"}, {DocID: "kb2", Text: "other"}},
				Citations: []int{1}, Invalid: []int{3},
			}, nil
		}
		return GeneratedAnswer{Answer: "I could not find this.", Refused: true}, nil
	}
	rep, err := RunAnswers(context.Background(), ds, ask, judgeFake{`{"correctness":"correct","faithful":true}`}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Items) != 2 {
		t.Fatalf("questions without a reference must be skipped: %d", len(rep.Items))
	}
	byID := map[string]AnswerItem{}
	for _, it := range rep.Items {
		byID[it.QID] = it
	}
	q1, q2 := byID["q1"], byID["q2"]
	if q1.Metrics["cite_valid"] != 0 || q1.Metrics["cited"] != 1 || q1.Metrics["cite_relevant"] != 1 || q1.Metrics["ans_ctx_recall"] != 1 || q1.JudgeCorrect != "correct" {
		t.Fatalf("q1 %+v", q1)
	}
	if q2.Metrics["refused"] != 1 || q2.Metrics["cited"] != 1 || q2.JudgeCorrect != "" {
		t.Fatalf("q2 %+v (refusals are not judged)", q2)
	}
	if _, ok := q2.Metrics["ans_f1"]; ok {
		t.Fatal("F1 is not computed for refusals")
	}
	if rep.Mean["refused"] != 0.5 || rep.JudgeShares["correct"] != 1 || rep.JudgeShares["faithful"] != 1 {
		t.Fatalf("mean %v shares %v", rep.Mean, rep.JudgeShares)
	}

	// Review file round trip, then agreement with a human who disagrees once.
	var buf bytes.Buffer
	if err := rep.WriteReview(&buf); err != nil {
		t.Fatal(err)
	}
	items, err := ReadReview(&buf)
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	for i := range items {
		items[i].HumanCorrect = "correct"
	}
	if kc, nc, _, nf := JudgeAgreement(items); nc != 1 || kc != 1 || nf != 0 {
		t.Fatalf("kappa %v n %d nf %d", kc, nc, nf)
	}
	var md bytes.Buffer
	rep.Markdown(&md)
	for _, want := range []string{"ans_ctx_recall", "cite_valid", "| correct | 1.000 |", "not trusted until compared with human labels"} {
		if !strings.Contains(md.String(), want) {
			t.Errorf("report missing %q:\n%s", want, md.String())
		}
	}

	failing := func(context.Context, string) (GeneratedAnswer, error) {
		return GeneratedAnswer{}, errors.New("llm down")
	}
	if _, err := RunAnswers(context.Background(), ds, failing, nil, 1); err == nil {
		t.Fatal("expected error")
	}
	if _, err := RunAnswers(context.Background(), &Dataset{Name: "x"}, ask, nil, 1); err == nil {
		t.Fatal("expected no-answers error")
	}
}
