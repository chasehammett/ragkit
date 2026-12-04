package server

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/chunk"
	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/ingest"
	"github.com/chasehammett/ragkit/internal/lexical"
	"github.com/chasehammett/ragkit/internal/retrieve"
	"github.com/chasehammett/ragkit/internal/store"
)

type fixedLLM struct {
	answer string
	prompt *string
}

func (f fixedLLM) Complete(_ context.Context, _, user string) (string, error) {
	if f.prompt != nil {
		*f.prompt = user
	}
	return f.answer, nil
}

func askIndex(t *testing.T, docs int) *retrieve.Pipeline {
	t.Helper()
	m := store.NewMemory(lexical.Params{})
	var ds []core.Document
	for i := range docs {
		ds = append(ds, core.Document{ID: fmt.Sprintf("d%d", i), Text: "vault keys rotation " + strings.Repeat("filler ", 290)})
	}
	ix := &ingest.Indexer{Splitter: chunk.Splitter{MaxWords: 300}, Embedder: embed.Hashing{Dim: 32}, Store: m}
	if _, err := ix.Index(context.Background(), ds); err != nil {
		t.Fatal(err)
	}
	return &retrieve.Pipeline{Store: m, Mode: retrieve.Lexical}
}

// With no builder, Ask caps the context. Before, k=100 sent everything.
func TestAskAppliesDefaultBudget(t *testing.T) {
	p := askIndex(t, 100)
	var prompt string
	ans, err := Ask(context.Background(), p, fixedLLM{answer: "Rotate them [1].", prompt: &prompt}, nil, "vault keys rotation", 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Tokens > DefaultContextTokens || len(ans.Sources) >= 100 || len(ans.Sources) == 0 {
		t.Fatalf("tokens %d sources %d: budget not applied", ans.Tokens, len(ans.Sources))
	}
	if strings.Count(prompt, "\n[") >= 100 {
		t.Fatal("prompt carries every source")
	}
}

func TestAskChecksCitations(t *testing.T) {
	p := askIndex(t, 3)
	cases := []struct {
		answer  string
		valid   []int
		invalid []int
		uncited bool
	}{
		{"Rotate every 90 days [2] using the CLI [1].", []int{2, 1}, nil, false},
		{"See [9].", nil, []int{9}, true},
		{"Rotate every 90 days.", nil, nil, true},
		{"I could not find this in the provided documents.", nil, nil, false},
	}
	for _, c := range cases {
		ans, err := Ask(context.Background(), p, fixedLLM{answer: c.answer}, nil, "vault keys rotation", 3, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ans.Citations, c.valid) || !slices.Equal(ans.InvalidCitations, c.invalid) || ans.Uncited != c.uncited {
			t.Errorf("%q: citations %v invalid %v uncited %v", c.answer, ans.Citations, ans.InvalidCitations, ans.Uncited)
		}
	}
}
