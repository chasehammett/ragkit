// Package topk keeps the k highest-scoring items seen in a stream.
package topk

import "container/heap"

// Item is a scored slot.
type Item struct {
	Slot  int
	Score float64
}

// below reports whether a ranks below b: lower score, ties broken by
// higher slot, so output order is deterministic.
func below(a, b Item) bool {
	if a.Score != b.Score {
		return a.Score < b.Score
	}
	return a.Slot > b.Slot
}

type minHeap []Item

func (h minHeap) Len() int           { return len(h) }
func (h minHeap) Less(i, j int) bool { return below(h[i], h[j]) }
func (h minHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x any)        { *h = append(*h, x.(Item)) }
func (h *minHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// Collector accumulates the top K items. The zero value keeps nothing.
type Collector struct {
	K int
	h minHeap
}

// Push offers an item.
func (c *Collector) Push(slot int, score float64) {
	if c.K <= 0 {
		return
	}
	it := Item{Slot: slot, Score: score}
	if len(c.h) < c.K {
		heap.Push(&c.h, it)
		return
	}
	if below(c.h[0], it) {
		c.h[0] = it
		heap.Fix(&c.h, 0)
	}
}

// Merge pushes every item from other.
func (c *Collector) Merge(other *Collector) {
	for _, it := range other.h {
		c.Push(it.Slot, it.Score)
	}
}

// Results drains the collector, best first.
func (c *Collector) Results() []Item {
	out := make([]Item, len(c.h))
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = heap.Pop(&c.h).(Item)
	}
	return out
}
