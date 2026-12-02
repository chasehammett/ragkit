package llm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type counter struct {
	n   int
	err error
}

func (c *counter) Complete(_ context.Context, system, user string) (string, error) {
	c.n++
	return system + ">" + user, c.err
}

func TestCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "llm.jsonl")
	inner := &counter{}
	c, err := OpenCache(inner, "m", path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	a, _ := c.Complete(ctx, "s", "u")
	b, _ := c.Complete(ctx, "s", "u")
	if a != "s>u" || b != a || inner.n != 1 || c.Hits != 1 || c.Misses != 1 {
		t.Fatalf("%q %q n=%d", a, b, inner.n)
	}
	c.Close()
	c2, _ := OpenCache(inner, "m", path)
	c2.Complete(ctx, "s", "u")
	c2.Complete(ctx, "s", "other")
	if inner.n != 2 {
		t.Fatal("reload should serve the cached prompt")
	}
	c2.Close()
	c3, _ := OpenCache(inner, "other-model", path)
	c3.Complete(ctx, "s", "u")
	if inner.n != 3 {
		t.Fatal("model is part of the key")
	}
	innerErrTest(t, c3)
}

func innerErrTest(t *testing.T, c *Cache) {
	c.Inner = &counter{err: errors.New("down")}
	if _, err := c.Complete(context.Background(), "x", "y"); err == nil {
		t.Fatal("inner error")
	}
	c.Inner = &counter{}
	c.Close()
	if _, err := c.Complete(context.Background(), "x", "z"); err == nil {
		t.Fatal("write to closed file")
	}
}

func TestCacheOpenErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.jsonl")
	os.WriteFile(bad, []byte("{\n"), 0o644)
	if _, err := OpenCache(&counter{}, "m", bad); err == nil {
		t.Fatal("bad line")
	}
	if _, err := OpenCache(&counter{}, "m", dir); err == nil {
		t.Fatal("directory")
	}
	if _, err := OpenCache(&counter{}, "m", filepath.Join(dir, "x", "y.jsonl")); err == nil {
		t.Fatal("missing parent")
	}
}
