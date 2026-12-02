package llm

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

// Cache wraps a Completer with a persistent, content-addressed cache keyed
// by sha256(model, system, user). With greedy decoding the output is a pure
// function of the prompt, so cached results are exact; this makes LLM-based
// query transforms reproducible across evaluation runs and cheap to replay.
type Cache struct {
	Inner Completer
	Model string

	mu     sync.Mutex
	m      map[string]string
	f      *os.File
	Hits   int
	Misses int
}

type cacheLine struct {
	K string `json:"k"`
	V string `json:"v"`
}

// OpenCache loads (or creates) the JSONL cache at path.
func OpenCache(inner Completer, model, path string) (*Cache, error) {
	c := &Cache{Inner: inner, Model: model, m: map[string]string{}}
	if f, err := os.Open(path); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<16), 16<<20)
		n := 0
		for sc.Scan() {
			n++
			var l cacheLine
			if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
				f.Close()
				return nil, fmt.Errorf("llm: cache %s line %d: %w", path, n, err)
			}
			c.m[l.K] = l.V
		}
		f.Close()
		if err := sc.Err(); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	c.f = f
	return c, nil
}

func (c *Cache) key(system, user string) string {
	h := sha256.New()
	for _, s := range []string{c.Model, system, user} {
		fmt.Fprintf(h, "%d:%s", len(s), s)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Complete implements Completer.
func (c *Cache) Complete(ctx context.Context, system, user string) (string, error) {
	k := c.key(system, user)
	c.mu.Lock()
	if v, ok := c.m[k]; ok {
		c.Hits++
		c.mu.Unlock()
		return v, nil
	}
	c.mu.Unlock()
	v, err := c.Inner.Complete(ctx, system, user)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[k] = v
	c.Misses++
	b, _ := json.Marshal(cacheLine{K: k, V: v})
	if _, err := c.f.Write(append(b, '\n')); err != nil {
		return "", fmt.Errorf("llm: cache write: %w", err)
	}
	return v, nil
}

// Close closes the cache file.
func (c *Cache) Close() error { return c.f.Close() }
