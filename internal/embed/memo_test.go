package embed

import (
	"context"
	"errors"
	"testing"
)

type countEmbed struct {
	n     int
	err   error
	short bool
}

func (c *countEmbed) Embed(_ context.Context, t []string, _ Kind) ([][]float32, error) {
	c.n += len(t)
	if c.err != nil {
		return nil, c.err
	}
	out := make([][]float32, len(t))
	for i, s := range t {
		out[i] = []float32{float32(len(s))}
	}
	if c.short {
		out = out[1:]
	}
	return out, nil
}

func TestMemo(t *testing.T) {
	inner := &countEmbed{}
	m := &Memo{Inner: inner}
	ctx := context.Background()
	m.Embed(ctx, []string{"a", "bb"}, Query)
	v, _ := m.Embed(ctx, []string{"bb", "ccc", "a"}, Query)
	if inner.n != 3 || v[0][0] != 2 || v[1][0] != 3 || v[2][0] != 1 {
		t.Fatalf("n=%d v=%v", inner.n, v)
	}
	m.Embed(ctx, []string{"a"}, Document)
	if inner.n != 4 {
		t.Fatal("documents must not be cached")
	}
	if _, err := (&Memo{Inner: &countEmbed{err: errors.New("x")}}).Embed(ctx, []string{"q"}, Query); err == nil {
		t.Fatal("error")
	}
	if _, err := (&Memo{Inner: &countEmbed{short: true}}).Embed(ctx, []string{"q", "r"}, Query); err == nil {
		t.Fatal("short")
	}
}

func TestMemoWarm(t *testing.T) {
	inner := &countEmbed{}
	m := &Memo{Inner: inner}
	ctx := context.Background()
	d, err := m.Warm(ctx, []string{"a", "bb"})
	if err != nil || len(d) != 2 || inner.n != 2 {
		t.Fatalf("d=%v err=%v n=%d", d, err, inner.n)
	}
	// After warming, a pipeline's query embedding is a cache hit.
	m.Embed(ctx, []string{"bb", "a"}, Query)
	if inner.n != 2 {
		t.Fatalf("warmed queries were embedded again: n=%d", inner.n)
	}
	if _, err := (&Memo{Inner: &countEmbed{err: errors.New("down")}}).Warm(ctx, []string{"q"}); err == nil {
		t.Fatal("Warm must return the embedder's error")
	}
}
