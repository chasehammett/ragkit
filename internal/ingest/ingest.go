// Package ingest loads documents, chunks them, embeds the chunks, and
// writes them to a store.
package ingest

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/chasehammett/ragkit/internal/chunk"
	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/store"
)

// Indexer chunks, embeds, and stores documents.
type Indexer struct {
	Splitter chunk.Splitter
	Embedder embed.Embedder
	Store    store.Store
	// BatchSize is how many chunks are embedded and written per round trip. Default 128.
	BatchSize int
	// Progress, if set, is called after each batch with chunks done and total.
	Progress func(done, total int)
}

// Index replaces each document's chunks in the store. Re-indexing a document
// removes chunks that no longer exist (e.g. it got shorter).
func (ix *Indexer) Index(ctx context.Context, docs []core.Document) (int, error) {
	var chunks []core.Chunk
	for _, d := range docs {
		cs, err := ix.Splitter.Split(d)
		if err != nil {
			return 0, err
		}
		chunks = append(chunks, cs...)
	}
	for _, d := range docs {
		if err := ix.Store.DeleteDocument(ctx, d.ID); err != nil {
			return 0, err
		}
	}
	bs := ix.BatchSize
	if bs <= 0 {
		bs = 128
	}
	for start := 0; start < len(chunks); start += bs {
		end := min(start+bs, len(chunks))
		batch := chunks[start:end]
		texts := make([]string, len(batch))
		for i, c := range batch {
			texts[i] = c.EmbedText()
		}
		vecs, err := ix.Embedder.Embed(ctx, texts, embed.Document)
		if err != nil {
			return start, err
		}
		if len(vecs) != len(batch) {
			return start, fmt.Errorf("ingest: embedder returned %d vectors for %d chunks", len(vecs), len(batch))
		}
		for i := range batch {
			batch[i].Embedding = vecs[i]
		}
		if err := ix.Store.Upsert(ctx, batch); err != nil {
			return start, err
		}
		if ix.Progress != nil {
			ix.Progress(end, len(chunks))
		}
	}
	return len(chunks), nil
}

// LoadDir reads every .md, .markdown, and .txt file under root. Document IDs
// are slash-separated paths relative to root; the title is the first
// Markdown heading, else the file name.
func LoadDir(root string) ([]core.Document, error) {
	var docs []core.Document
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".md", ".markdown", ".txt":
		default:
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		text := string(b)
		docs = append(docs, core.Document{
			ID:    rel,
			Title: titleOf(text, filepath.Base(path)),
			Text:  text,
			Meta:  map[string]string{"source": rel},
		})
		return nil
	})
	return docs, err
}

func titleOf(text, fallback string) string {
	for _, line := range strings.SplitN(text, "\n", 50) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			if t := strings.TrimSpace(strings.TrimLeft(line, "#")); t != "" {
				return t
			}
		}
	}
	return strings.TrimSuffix(fallback, filepath.Ext(fallback))
}

// ReadJSONL reads documents, one JSON object per line. It accepts both
// ragkit's shape {"id","title","text","meta"} and BEIR's {"_id","title","text"}.
func ReadJSONL(r io.Reader) ([]core.Document, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	var docs []core.Document
	line := 0
	for sc.Scan() {
		line++
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		var rec struct {
			ID     string            `json:"id"`
			BeirID string            `json:"_id"`
			Title  string            `json:"title"`
			Text   string            `json:"text"`
			Meta   map[string]string `json:"meta"`
		}
		if err := json.Unmarshal([]byte(raw), &rec); err != nil {
			return nil, fmt.Errorf("ingest: line %d: %w", line, err)
		}
		if rec.ID == "" {
			rec.ID = rec.BeirID
		}
		if rec.ID == "" {
			return nil, fmt.Errorf("ingest: line %d: missing id", line)
		}
		docs = append(docs, core.Document{ID: rec.ID, Title: rec.Title, Text: rec.Text, Meta: rec.Meta})
	}
	return docs, sc.Err()
}

// LoadJSONL opens path and reads it with ReadJSONL.
func LoadJSONL(path string) ([]core.Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ReadJSONL(f)
}
