package topk

import (
	"reflect"
	"testing"
)

func TestCollector(t *testing.T) {
	c := Collector{K: 3}
	for i, s := range []float64{0.1, 0.9, 0.5, 0.9, 0.2, 0.7} {
		c.Push(i, s)
	}
	got := c.Results()
	want := []Item{{1, 0.9}, {3, 0.9}, {5, 0.7}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	var zero Collector
	zero.Push(1, 1)
	if len(zero.Results()) != 0 {
		t.Fatal("zero K keeps nothing")
	}
}

func TestMerge(t *testing.T) {
	a, b := Collector{K: 2}, Collector{K: 2}
	a.Push(0, 1)
	a.Push(1, 3)
	b.Push(2, 2)
	b.Push(3, 4)
	a.Merge(&b)
	if got := a.Results(); !reflect.DeepEqual(got, []Item{{3, 4}, {1, 3}}) {
		t.Fatalf("got %v", got)
	}
}
