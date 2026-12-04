package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/eval"
	"github.com/chasehammett/ragkit/internal/llm"
	"github.com/chasehammett/ragkit/internal/server"
)

// cmdAnswers runs answer-level evaluation: it answers every question that
// has a reference answer with the serving pipeline and RAG_LLM_*, scores
// the answers, and (with RAG_JUDGE_URL) asks a judge model for
// correctness and faithfulness. With --agreement it instead reads a review
// file whose human_* fields were filled in and reports judge/human kappa.
func cmdAnswers(ctx context.Context, cfg Config, args []string, env Env) error {
	fs := newFlags("answers", env)
	data := fs.String("data", "", "dataset directory (a format with reference answers: wixqa)")
	split := fs.String("split", "dev", "split")
	k := fs.Int("k", 6, "sources retrieved per question, as for ask")
	sample := fs.Int("sample", 0, "answer a seeded random sample of N questions (0 = all)")
	seed := fs.Uint64("seed", 42, "seed for --sample")
	index := fs.String("index", "", "memory index cache path (default: <data>/ragkit-eval.idx)")
	workers := fs.Int("workers", 1, "concurrent questions")
	out := fs.String("out", "", "write report.md, report.json and review.jsonl here")
	agreement := fs.String("agreement", "", "review.jsonl with human_correct / human_faithful filled in: report judge agreement and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *agreement != "" {
		return judgeAgreement(*agreement, env)
	}
	if *data == "" {
		return errors.New("answers: --data is required")
	}
	lm := cfg.LLM()
	if lm == nil {
		return errors.New("answers: set RAG_LLM_URL and RAG_LLM_MODEL (the model that writes answers)")
	}
	ds, err := eval.LoadWixQA(*data, *split)
	if err != nil {
		return err
	}
	ds.Sample(*sample, *seed)
	emb := &embed.Memo{Inner: env.embedder(cfg)}
	st, err := evalStore(ctx, cfg, env, ds, *data, *index, emb, false)
	if err != nil {
		return err
	}
	p, b, err := cfg.Serving("answers", emb, st)
	if err != nil {
		return err
	}
	ask := func(ctx context.Context, q string) (eval.GeneratedAnswer, error) {
		a, err := server.Ask(ctx, p, lm, b, q, *k, nil)
		if err != nil {
			return eval.GeneratedAnswer{}, err
		}
		g := eval.GeneratedAnswer{Answer: a.Answer, Citations: a.Citations, Invalid: a.InvalidCitations, Tokens: a.Tokens,
			Refused: a.Answer == server.NotFound || server.IsRefusal(a.Answer)}
		for _, s := range a.Sources {
			g.Sources = append(g.Sources, eval.AnswerSource{DocID: s.DocID, Text: s.Text})
		}
		return g, nil
	}
	var judge llm.Completer
	judgeModel := env.Getenv("RAG_JUDGE_MODEL")
	if u := env.Getenv("RAG_JUDGE_URL"); u != "" {
		judge = &llm.Client{BaseURL: u, Model: judgeModel, APIKey: env.Getenv("RAG_JUDGE_API_KEY"), MaxTokens: 200}
	}
	fmt.Fprintf(env.Stderr, "answering %d questions with %s\n", len(ds.QueryIDs), cfg.LLMModel)
	rep, err := eval.RunAnswers(ctx, ds, ask, judge, *workers)
	if err != nil {
		return err
	}
	rep.Config, rep.Model, rep.Judge = p.Describe(), cfg.LLMModel, judgeModel
	if err := rep.Markdown(env.Stdout); err != nil {
		return err
	}
	if *out == "" {
		return nil
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(*out, "report.md"))
	if err != nil {
		return err
	}
	rep.Markdown(f) //nolint:errcheck // checked on Close
	if err := f.Close(); err != nil {
		return err
	}
	j, _ := json.MarshalIndent(rep, "", "  ")
	if err := os.WriteFile(filepath.Join(*out, "report.json"), j, 0o644); err != nil {
		return err
	}
	rf, err := os.Create(filepath.Join(*out, "review.jsonl"))
	if err != nil {
		return err
	}
	if err := rep.WriteReview(rf); err != nil {
		rf.Close()
		return err
	}
	fmt.Fprintf(env.Stderr, "wrote %s (fill human_correct / human_faithful in review.jsonl, then: rag answers --agreement %s)\n",
		*out, filepath.Join(*out, "review.jsonl"))
	return rf.Close()
}

func judgeAgreement(path string, env Env) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	items, err := eval.ReadReview(f)
	if err != nil {
		return err
	}
	kc, nc, kf, nf := eval.JudgeAgreement(items)
	if nc == 0 && nf == 0 {
		return errors.New("answers: no item has both a judge label and a human label")
	}
	fmt.Fprintf(env.Stdout, "judge vs human agreement (Cohen's kappa)\n")
	fmt.Fprintf(env.Stdout, "  correctness: %.3f over %d items\n", kc, nc)
	fmt.Fprintf(env.Stdout, "  faithfulness: %.3f over %d items\n", kf, nf)
	fmt.Fprintf(env.Stdout, "Rule of thumb (Landis & Koch 1977): above 0.6 is substantial agreement; below 0.4, do not trust the judge.\n")
	return nil
}
