package store

import (
	"context"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/lexical"
	"github.com/chasehammett/ragkit/internal/topk"
)

// Memory is an exact (brute-force) vector store with a BM25 index. It is the
// reference implementation: results are exact, so it is what evaluation
// should run against when you want to measure the embedding model rather
// than ANN approximation error. Comfortable up to a few hundred thousand
// chunks; use Postgres beyond that or for multi-process access.
type Memory struct {
	BM25 lexical.Params
	// Fingerprint identifies what produced the embeddings (model, prefixes,
	// chunking). It is saved with the snapshot so callers can detect a stale
	// index after changing models.
	Fingerprint string

	mu    sync.RWMutex
	slots []core.Chunk // tombstoned slots have ID == ""
	byID  map[string]int
	byDoc map[string][]int
	lex   *lexical.Index
	dim   int
	dead  int
}

// NewMemory returns an empty store.
func NewMemory(p lexical.Params) *Memory {
	return &Memory{BM25: p, byID: map[string]int{}, byDoc: map[string][]int{}, lex: lexical.New(p)}
}

// Upsert implements Store.
func (m *Memory) Upsert(_ context.Context, chunks []core.Chunk) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.check(chunks); err != nil {
		return err
	}
	m.insert(chunks)
	m.maybeCompact()
	return nil
}

// check validates chunks without changing the store (except fixing the
// dimension on first use).
func (m *Memory) check(chunks []core.Chunk) error {
	dim := m.dim
	for _, c := range chunks {
		if c.ID == "" {
			return fmt.Errorf("store: chunk has empty ID")
		}
		if dim == 0 {
			dim = len(c.Embedding)
		}
		if len(c.Embedding) != dim || dim == 0 {
			return fmt.Errorf("%w: chunk %s has %d, store has %d", ErrDimension, c.ID, len(c.Embedding), dim)
		}
	}
	m.dim = dim
	return nil
}

func (m *Memory) insert(chunks []core.Chunk) {
	for _, c := range chunks {
		if old, ok := m.byID[c.ID]; ok {
			m.tombstone(old)
		}
		slot := m.lex.Add(c.EmbedText())
		m.slots = append(m.slots, c)
		m.byID[c.ID] = slot
		m.byDoc[c.DocID] = append(m.byDoc[c.DocID], slot)
	}
}

// ReplaceDocuments implements Store: validation happens before any change,
// and the swap happens under one lock, so readers never see a document
// missing and a failure changes nothing.
func (m *Memory) ReplaceDocuments(_ context.Context, docIDs []string, chunks []core.Chunk) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.check(chunks); err != nil {
		return err
	}
	for _, id := range docIDs {
		m.deleteDoc(id)
	}
	m.insert(chunks)
	m.maybeCompact()
	return nil
}

func (m *Memory) tombstone(slot int) {
	c := m.slots[slot]
	delete(m.byID, c.ID)
	m.slots[slot] = core.Chunk{}
	m.dead++
}

// DeleteDocument implements Store.
func (m *Memory) DeleteDocument(_ context.Context, docID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deleteDoc(docID)
	m.maybeCompact()
	return nil
}

func (m *Memory) deleteDoc(docID string) {
	for _, slot := range m.byDoc[docID] {
		if m.slots[slot].ID != "" && m.slots[slot].DocID == docID {
			m.tombstone(slot)
		}
	}
	delete(m.byDoc, docID)
}

func (m *Memory) maybeCompact() {
	if m.dead > 0 && m.dead*2 > len(m.slots) {
		m.compact()
	}
}

func (m *Memory) compact() {
	live := make([]core.Chunk, 0, len(m.slots)-m.dead)
	for _, c := range m.slots {
		if c.ID != "" {
			live = append(live, c)
		}
	}
	m.slots = nil
	m.byID = map[string]int{}
	m.byDoc = map[string][]int{}
	m.lex = lexical.New(m.BM25)
	m.dead = 0
	for _, c := range live {
		slot := m.lex.Add(c.EmbedText())
		m.slots = append(m.slots, c)
		m.byID[c.ID] = slot
		m.byDoc[c.DocID] = append(m.byDoc[c.DocID], slot)
	}
}

func (m *Memory) live(slot int, f core.Filter) bool {
	c := &m.slots[slot]
	return c.ID != "" && f.Match(c.Meta)
}

// VectorSearch implements Store. Exact search, parallelized across CPUs.
func (m *Memory) VectorSearch(ctx context.Context, vec []float32, k int, f core.Filter) ([]core.Hit, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if k <= 0 || len(m.slots) == 0 {
		return nil, nil
	}
	if len(vec) != m.dim {
		return nil, fmt.Errorf("%w: query has %d, store has %d", ErrDimension, len(vec), m.dim)
	}
	n := len(m.slots)
	workers := 1
	if n >= 20000 {
		workers = runtime.GOMAXPROCS(0)
	}
	parts := make([]topk.Collector, workers)
	var wg sync.WaitGroup
	per := (n + workers - 1) / workers
	for w := range workers {
		parts[w].K = k
		lo, hi := w*per, min((w+1)*per, n)
		wg.Add(1)
		go func(c *topk.Collector, lo, hi int) {
			defer wg.Done()
			for i := lo; i < hi; i++ {
				if m.live(i, f) {
					c.Push(i, float64(embed.Dot(vec, m.slots[i].Embedding)))
				}
			}
		}(&parts[w], lo, hi)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	all := topk.Collector{K: k}
	for i := range parts {
		all.Merge(&parts[i])
	}
	return m.hits(all.Results()), nil
}

// LexicalSearch implements Store (BM25).
func (m *Memory) LexicalSearch(_ context.Context, query string, k int, f core.Filter) ([]core.Hit, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	res := m.lex.Search(query, k, func(slot int) bool { return m.live(slot, f) })
	items := make([]topk.Item, len(res))
	for i, r := range res {
		items[i] = topk.Item{Slot: r.Slot, Score: r.Score}
	}
	return m.hits(items), nil
}

func (m *Memory) hits(items []topk.Item) []core.Hit {
	out := make([]core.Hit, len(items))
	for i, it := range items {
		out[i] = core.Hit{Chunk: m.slots[it.Slot], Score: it.Score}
	}
	return out
}

// Count implements Store.
func (m *Memory) Count(context.Context) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.slots) - m.dead, nil
}

// Close implements Store.
func (m *Memory) Close() error { return nil }

// Dim is the embedding dimension, or 0 if empty.
func (m *Memory) Dim() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.dim
}

type snapshot struct {
	Version     int
	Dim         int
	Fingerprint string
	Chunks      []core.Chunk
}

// Save writes the store to path atomically (temp file + rename).
func (m *Memory) Save(path string) error {
	m.mu.Lock()
	m.compact()
	snap := snapshot{Version: 1, Dim: m.dim, Fingerprint: m.Fingerprint, Chunks: m.slots}
	m.mu.Unlock()

	tmp, err := os.CreateTemp(filepath.Dir(path), ".ragkit-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := gob.NewEncoder(tmp).Encode(snap); err != nil {
		tmp.Close()
		return fmt.Errorf("store: encode: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// LoadMemory reads a store written by Save.
func LoadMemory(path string, p lexical.Params) (*Memory, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var snap snapshot
	if err := gob.NewDecoder(f).Decode(&snap); err != nil {
		return nil, fmt.Errorf("store: decode %s: %w", path, err)
	}
	if snap.Version != 1 {
		return nil, fmt.Errorf("store: unsupported snapshot version %d", snap.Version)
	}
	m := NewMemory(p)
	m.Fingerprint = snap.Fingerprint
	if err := m.Upsert(context.Background(), snap.Chunks); err != nil {
		return nil, err
	}
	return m, nil
}
