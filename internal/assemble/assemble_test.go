package assemble

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/core"
)

func hit(id, text string, score float64) core.Hit {
	return core.Hit{Chunk: core.Chunk{ID: id, DocID: "d" + id, Title: "T" + id, Text: text}, Score: score}
}

type kw struct {
	word string
	err  error
	n    int
}

// Scores 1 for sentences containing the keyword, -1 otherwise.
func (k kw) Rerank(_ context.Context, _ string, docs []string) ([]float64, error) {
	if k.err != nil {
		return nil, k.err
	}
	out := make([]float64, len(docs)+k.n)
	for i, d := range docs {
		out[i] = -1
		if strings.Contains(d, k.word) {
			out[i] = 1
		}
	}
	return out, nil
}

func TestSentences(t *testing.T) {
	got := Sentences(` First one. Second? "Third!" Fourth (end.) tail`)
	want := []string{"First one.", "Second?", `"Third!"`, "Fourth (end.)", "tail"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	if Sentences("  ") != nil {
		t.Fatal("empty")
	}
}

func TestBuildRankBudgetAndText(t *testing.T) {
	hits := []core.Hit{hit("1", "one two three", 3), hit("2", strings.Repeat("w ", 30), 2), hit("3", "five six", 1)}
	c, err := Builder{MaxTokens: 20}.Build(context.Background(), "q", hits)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Passages) != 2 || c.Passages[1].ChunkID != "3" || c.Dropped != 1 || c.Passages[1].N != 2 {
		t.Fatalf("%+v", c)
	}
	if c.Tokens != EstimateTokens("T1 one two three")+EstimateTokens("T3 five six") {
		t.Fatal(c.Tokens)
	}
	if c.Text() != "[1] T1\none two three\n\n[2] T3\nfive six" {
		t.Fatalf("%q", c.Text())
	}
	if EstimateTokens("a b c") != 4 {
		t.Fatal("estimate")
	}
}

func TestEdgesOrder(t *testing.T) {
	for n, want := range map[int][]string{
		1: {"1"}, 2: {"1", "2"}, 5: {"1", "3", "5", "4", "2"}, 6: {"1", "3", "5", "6", "4", "2"},
	} {
		var hits []core.Hit
		for i := 1; i <= n; i++ {
			hits = append(hits, hit(string(rune('0'+i)), "x", float64(10-i)))
		}
		c, _ := Builder{Order: Edges}.Build(context.Background(), "q", hits)
		var got []string
		for i, p := range c.Passages {
			got = append(got, p.ChunkID)
			if p.N != i+1 {
				t.Fatal("renumbered")
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("n=%d got %v want %v", n, got, want)
		}
	}
}

func TestCompression(t *testing.T) {
	hits := []core.Hit{
		hit("1", "Statins lower LDL. The weather was nice. Statins are safe.", 2),
		hit("2", "Nothing relevant here. Still nothing.", 1),
		hit("3", "", 0.5),
	}
	b := Builder{Compress: &Compressor{Reranker: kw{word: "Statins"}, Min: 0}}
	c, err := b.Build(context.Background(), "statins", hits)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Passages) != 1 || c.Passages[0].Text != "Statins lower LDL. Statins are safe." || c.Dropped != 2 {
		t.Fatalf("%+v", c)
	}
	if _, err := (Builder{Compress: &Compressor{Reranker: kw{err: errors.New("down")}}}).Build(context.Background(), "q", hits); err == nil {
		t.Fatal("reranker error")
	}
	if _, err := (Builder{Compress: &Compressor{Reranker: kw{n: 1}}}).Build(context.Background(), "q", hits); err == nil {
		t.Fatal("score count mismatch")
	}
	none, _ := Builder{Compress: &Compressor{Reranker: kw{}}}.Build(context.Background(), "q", []core.Hit{hit("x", " ", 1)})
	if len(none.Passages) != 0 {
		t.Fatal("whitespace-only passage")
	}
	empty, _ := Builder{Compress: &Compressor{Reranker: kw{}}}.Build(context.Background(), "q", nil)
	if len(empty.Passages) != 0 {
		t.Fatal("no hits")
	}
}
