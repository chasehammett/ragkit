package chunk

import (
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/core"
)

func words(n int, w string) string {
	return strings.TrimSpace(strings.Repeat(w+" ", n))
}

func TestShortDocIsOneChunk(t *testing.T) {
	cs, err := Splitter{MaxWords: 50, Overlap: 5}.Split(core.Document{ID: "d", Title: "T", Text: "hello world", Meta: map[string]string{"a": "b"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].ID != "d#0" || cs[0].Text != "hello world" || cs[0].Title != "T" || cs[0].Meta["a"] != "b" || cs[0].DocID != "d" {
		t.Fatalf("got %+v", cs)
	}
}

func TestEmptyText(t *testing.T) {
	cs, err := Splitter{}.Split(core.Document{ID: "d", Text: "   \n"})
	if err != nil || len(cs) != 0 {
		t.Fatalf("got %v %v", cs, err)
	}
}

func TestRespectsMaxAndParagraphs(t *testing.T) {
	text := words(30, "alpha") + ".\n\n" + words(30, "beta") + ".\n\n" + words(30, "gamma") + "."
	cs := Splitter{MaxWords: 40}.SplitText(text)
	if len(cs) != 3 {
		t.Fatalf("want 3 chunks, got %d: %q", len(cs), cs)
	}
	for i, want := range []string{"alpha", "beta", "gamma"} {
		if !strings.HasPrefix(cs[i], want) || strings.Count(cs[i], want) != 30 {
			t.Errorf("chunk %d = %q", i, cs[i])
		}
	}
}

func TestOverlapCarriesTrailingSentences(t *testing.T) {
	var sents []string
	for i := range 20 {
		sents = append(sents, "w"+strings.Repeat("x", i)+" a b c d.")
	}
	text := strings.Join(sents, " ")
	cs := Splitter{MaxWords: 20, Overlap: 5}.SplitText(text)
	if len(cs) < 2 {
		t.Fatalf("expected several chunks, got %d", len(cs))
	}
	for i, c := range cs {
		if n := len(strings.Fields(c)); n > 20 {
			t.Errorf("chunk %d has %d words", i, n)
		}
	}
	for i := 1; i < len(cs); i++ {
		prevLast := strings.Fields(cs[i-1])
		lastSentence := strings.Join(prevLast[len(prevLast)-5:], " ")
		if !strings.HasPrefix(cs[i], lastSentence) {
			t.Errorf("chunk %d does not start with previous sentence %q: %q", i, lastSentence, cs[i])
		}
	}
}

func TestNoOverlap(t *testing.T) {
	text := "one two three. four five six. seven eight nine."
	cs := Splitter{MaxWords: 3}.SplitText(text)
	if strings.Join(cs, " ") != text {
		t.Fatalf("lost or duplicated text: %q", cs)
	}
}

func TestHardSplitWithoutSeparators(t *testing.T) {
	cs := Splitter{MaxWords: 10}.SplitText(words(25, "x"))
	if len(cs) != 3 || len(strings.Fields(cs[2])) != 5 {
		t.Fatalf("got %q", cs)
	}
}

func TestOverlapLargerThanRoomDropsCarry(t *testing.T) {
	// A 9-word unit after an overlap carry of 2 would exceed 10, so the carry is dropped.
	text := "a b. " + words(9, "z") + "."
	cs := Splitter{MaxWords: 10, Overlap: 2}.SplitText(text)
	if len(cs) != 2 || strings.HasPrefix(cs[1], "a b.") {
		t.Fatalf("got %q", cs)
	}
}

func TestSplitTextDefaultsMax(t *testing.T) {
	if cs := (Splitter{MaxWords: -1}).SplitText(words(250, "q")); len(cs) != 2 {
		t.Fatalf("want default 200-word chunks, got %d", len(cs))
	}
}

func TestValidation(t *testing.T) {
	cases := []Splitter{{MaxWords: 10, Overlap: 10}, {MaxWords: -1}, {MaxWords: 10, Overlap: -1}}
	for _, s := range cases {
		if _, err := s.Split(core.Document{ID: "d", Text: "x"}); err == nil {
			t.Errorf("%+v: expected error", s)
		}
	}
	if _, err := (Splitter{}).Split(core.Document{Text: "x"}); err == nil {
		t.Error("expected error for empty ID")
	}
}
