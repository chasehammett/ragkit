package eval

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/chasehammett/ragkit/internal/chunk"
	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/lexical"
)

func lexicalParams() lexical.Params { return lexical.Params{} }

type fakeLLM struct {
	mu    sync.Mutex
	calls int
	reply func(user string) (string, error)
}

func (f *fakeLLM) Complete(_ context.Context, system, user string) (string, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	return f.reply(user)
}

func longDoc(id, word string) core.Document {
	return core.Document{ID: id, Title: strings.ToUpper(id), Text: strings.Repeat(word+" ", 60)}
}

func TestSynthesize(t *testing.T) {
	corpus := []core.Document{longDoc("a", "alpha"), longDoc("b", "beta"), {ID: "tiny", Text: "too short"}}
	llm := &fakeLLM{reply: func(user string) (string, error) {
		if strings.Contains(user, "alpha") {
			return "Question: \"what is alpha?\"\nextra line", nil
		}
		return "  ", nil // blank answers are dropped
	}}
	qs, qrels, err := Synthesize(context.Background(), llm, corpus, SynthOptions{N: 10, Splitter: chunk.Splitter{MaxWords: 200}})
	if err != nil {
		t.Fatal(err)
	}
	if llm.calls != 2 || len(qs) != 1 {
		t.Fatalf("calls=%d queries=%v", llm.calls, qs)
	}
	for id, q := range qs {
		if q != "what is alpha?" || qrels[id]["a"] != 1 || !strings.HasPrefix(id, "syn-") {
			t.Fatalf("%s %q %v", id, q, qrels[id])
		}
	}
}

func TestSynthesizeErrors(t *testing.T) {
	ctx := context.Background()
	ok := &fakeLLM{reply: func(string) (string, error) { return "q?", nil }}
	if _, _, err := Synthesize(ctx, ok, nil, SynthOptions{}); err == nil {
		t.Fatal("N=0")
	}
	if _, _, err := Synthesize(ctx, ok, []core.Document{{ID: "x", Text: "short"}}, SynthOptions{N: 1}); err == nil {
		t.Fatal("no passages")
	}
	if _, _, err := Synthesize(ctx, ok, []core.Document{{Text: "no id"}}, SynthOptions{N: 1}); err == nil {
		t.Fatal("bad doc")
	}
	var docs []core.Document
	for i := range 40 {
		docs = append(docs, longDoc(string(rune('a'+i)), "w"))
	}
	bad := &fakeLLM{reply: func(string) (string, error) { return "", errors.New("rate limited") }}
	if _, _, err := Synthesize(ctx, bad, docs, SynthOptions{N: 40, Workers: 1}); err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Fatal(err)
	}
	if bad.calls >= 40 {
		t.Fatalf("should stop early after an error, made %d calls", bad.calls)
	}
}
