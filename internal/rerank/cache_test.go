package rerank

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type counting struct {
	calls [][]string
	err   error
	short bool
}

func (c *counting) Rerank(_ context.Context, q string, docs []string) ([]float64, error) {
	c.calls = append(c.calls, docs)
	if c.err != nil {
		return nil, c.err
	}
	out := make([]float64, len(docs))
	for i, d := range docs {
		out[i] = float64(len(d)) + float64(len(q))/100
	}
	if c.short {
		out = out[:len(out)-1]
	}
	return out, nil
}

func TestCacheScoresOnlyMissesAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	inner := &counting{}
	c, err := OpenCache(inner, "m1", path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	a, _ := c.Rerank(ctx, "q", []string{"aa", "bbb"})
	b, _ := c.Rerank(ctx, "q", []string{"bbb", "c", "aa"})
	if !reflect.DeepEqual(a, []float64{2.01, 3.01}) || !reflect.DeepEqual(b, []float64{3.01, 1.01, 2.01}) {
		t.Fatalf("%v %v", a, b)
	}
	if len(inner.calls) != 2 || !reflect.DeepEqual(inner.calls[1], []string{"c"}) || c.Hits != 2 || c.Misses != 3 {
		t.Fatalf("calls=%v hits=%d misses=%d", inner.calls, c.Hits, c.Misses)
	}
	if all, _ := c.Rerank(ctx, "q", []string{"c"}); all[0] != 1.01 || len(inner.calls) != 2 {
		t.Fatal("full hit should not call inner")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	// Reopen: everything is served from disk; a different model or query misses.
	inner2 := &counting{}
	c2, err := OpenCache(inner2, "m1", path)
	if err != nil || c2.Len() != 3 {
		t.Fatal(err, c2.Len())
	}
	c2.Rerank(ctx, "q", []string{"aa", "bbb", "c"})
	if len(inner2.calls) != 0 {
		t.Fatal("reopened cache should serve all")
	}
	c2.Close()
	c3, _ := OpenCache(inner2, "m2", path)
	c3.Rerank(ctx, "q", []string{"aa"})
	c3.Rerank(ctx, "q2", []string{"aa"})
	if len(inner2.calls) != 2 {
		t.Fatal("model and query must be part of the key")
	}
	c3.Close()
}

func TestCacheKeyIsUnambiguous(t *testing.T) {
	c := &Cache{Model: "m"}
	if c.key("ab", "c") == c.key("a", "bc") {
		t.Fatal("length-prefixed key must separate fields")
	}
}

func TestCacheErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.jsonl")
	os.WriteFile(bad, []byte("{not json\n"), 0o644)
	if _, err := OpenCache(&counting{}, "m", bad); err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Fatal(err)
	}
	if _, err := OpenCache(&counting{}, "m", filepath.Join(dir, "no", "such", "dir.jsonl")); err == nil {
		t.Fatal("unwritable path")
	}
	if _, err := OpenCache(&counting{}, "m", dir); err == nil {
		t.Fatal("directory is not a cache file")
	}
	c, _ := OpenCache(&counting{err: errors.New("down")}, "m", filepath.Join(dir, "e.jsonl"))
	if _, err := c.Rerank(context.Background(), "q", []string{"a"}); err == nil {
		t.Fatal("inner error")
	}
	c.Inner = &counting{short: true}
	if _, err := c.Rerank(context.Background(), "q", []string{"a", "b"}); err == nil {
		t.Fatal("short response")
	}
	c.f.Close() // force write/close errors
	c.Inner = &counting{}
	if _, err := c.Rerank(context.Background(), "q", []string{strings.Repeat("x", 5000)}); err == nil {
		t.Fatal("expected flush error on closed file")
	}
	if err := c.Close(); err == nil {
		t.Fatal("expected close error")
	}
}
