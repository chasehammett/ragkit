package lexical

import (
	"math"
	"reflect"
	"testing"
)

func TestTokenize(t *testing.T) {
	got := Tokenize("The Cats and the QUERIES, flies; glasses bus status 42-B goes toes")
	want := []string{"cat", "query", "fly", "glasse", "bus", "status", "42", "b", "goe", "toe"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestBM25RanksAndScores(t *testing.T) {
	ix := New(Params{K1: 1.2, B: 0.75})
	ix.Add("the quick brown fox")                    // 0
	ix.Add("a lazy dog sleeps")                      // 1
	ix.Add("fox fox fox hunting a dog")              // 2
	ix.Add("completely unrelated text about baking") // 3
	if ix.Len() != 4 {
		t.Fatal(ix.Len())
	}
	res := ix.Search("fox", 10, nil)
	if len(res) != 2 || res[0].Slot != 2 || res[1].Slot != 0 {
		t.Fatalf("got %+v", res)
	}
	// Hand-computed BM25 for slot 0: N=4, df=2, idf=ln(1+(4-2+0.5)/(2+0.5))=ln2,
	// tokens: quick brown fox => dl=3; avgdl=(3+3+5+5)/4=4.
	idf := math.Log(2)
	norm := 1.2 * (1 - 0.75 + 0.75*3/4.0)
	want := idf * 1 * 2.2 / (1 + norm)
	if math.Abs(res[1].Score-want) > 1e-9 {
		t.Fatalf("score %f want %f", res[1].Score, want)
	}
	// Repeated query terms count per occurrence (query-term frequency).
	once, twice := ix.Search("fox", 10, nil), ix.Search("fox fox", 10, nil)
	if math.Abs(twice[1].Score-2*once[1].Score) > 1e-12 {
		t.Fatalf("qtf: %v vs %v", twice[1].Score, once[1].Score)
	}
	if ix.IDF("fox") != math.Log(2) || ix.IDF("zebra") != 0 {
		t.Fatal("idf")
	}
	// k caps results; allow filters.
	if r := ix.Search("fox fox dog", 1, nil); len(r) != 1 || r[0].Slot != 2 {
		t.Fatalf("%+v", r)
	}
	if r := ix.Search("fox", 10, func(s int) bool { return s != 2 }); len(r) != 1 || r[0].Slot != 0 {
		t.Fatalf("%+v", r)
	}
	if r := ix.Search("zebra the", 10, nil); len(r) != 0 {
		t.Fatalf("%+v", r)
	}
	if r := ix.Search("fox", 0, nil); r != nil {
		t.Fatal("k=0")
	}
}

func TestEmptyIndexes(t *testing.T) {
	ix := New(Params{})
	if ix.p.K1 != 0.9 || ix.p.B != 0.4 {
		t.Fatal("defaults")
	}
	if ix.Search("x", 5, nil) != nil {
		t.Fatal("empty")
	}
	ix.Add("the and of") // all stopwords => zero length
	if ix.Search("x", 5, nil) != nil {
		t.Fatal("zero avgdl")
	}
}
