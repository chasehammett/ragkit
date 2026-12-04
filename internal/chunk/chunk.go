// Package chunk splits documents into overlapping chunks at natural breaks.
// It is separator-based, not structure-aware: it does not parse Markdown
// headings, HTML or tables.
//
// Splitting is recursive: paragraphs first, then lines, then sentences, then
// words, so a chunk boundary lands on the most natural break that keeps the
// chunk under MaxWords. Pieces are then packed greedily with Overlap words of
// trailing context carried into the next chunk.
package chunk

import (
	"fmt"
	"strings"

	"github.com/chasehammett/ragkit/internal/core"
)

// Splitter configures chunking. Sizes are in whitespace-delimited words.
// Measured on WixQA with the bge-small tokenizer, 200-word chunks (title
// included) are median 212 tokens, p99 313, max 1,303: 10 of 17,279 exceed
// the model's 512-token limit and are truncated by the embedding server.
type Splitter struct {
	MaxWords int // hard cap per chunk; default 200
	// Overlap is words of trailing context repeated in the next chunk. The
	// package default is 0 (none); the app config (RAG_CHUNK_OVERLAP) sets 30.
	Overlap int
}

var separators = []string{"\n\n", "\n", ". ", "? ", "! ", "; "}

func (s Splitter) withDefaults() (Splitter, error) {
	if s.MaxWords == 0 {
		s.MaxWords = 200
	}
	if s.MaxWords < 1 || s.Overlap < 0 {
		return s, fmt.Errorf("chunk: MaxWords must be >= 1 and Overlap >= 0")
	}
	if s.Overlap >= s.MaxWords {
		return s, fmt.Errorf("chunk: Overlap (%d) must be smaller than MaxWords (%d)", s.Overlap, s.MaxWords)
	}
	return s, nil
}

// Split chunks one document. Chunk IDs are "<docID>#<index>".
func (s Splitter) Split(doc core.Document) ([]core.Chunk, error) {
	s, err := s.withDefaults()
	if err != nil {
		return nil, err
	}
	if doc.ID == "" {
		return nil, fmt.Errorf("chunk: document has empty ID")
	}
	texts := s.SplitText(doc.Text)
	out := make([]core.Chunk, 0, len(texts))
	for i, t := range texts {
		out = append(out, core.Chunk{
			ID:    fmt.Sprintf("%s#%d", doc.ID, i),
			DocID: doc.ID,
			Index: i,
			Title: doc.Title,
			Text:  t,
			Meta:  doc.Meta,
		})
	}
	return out, nil
}

// SplitText chunks raw text. It does not validate; use Split for that.
func (s Splitter) SplitText(text string) []string {
	if s.MaxWords < 1 {
		s.MaxWords = 200
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	units := splitRecursive(text, s.MaxWords, separators)
	return pack(units, s.MaxWords, s.Overlap)
}

func wordCount(s string) int { return len(strings.Fields(s)) }

func splitRecursive(text string, max int, seps []string) []string {
	if wordCount(text) <= max {
		return []string{text}
	}
	if len(seps) == 0 {
		words := strings.Fields(text)
		var out []string
		for i := 0; i < len(words); i += max {
			end := min(i+max, len(words))
			out = append(out, strings.Join(words[i:end], " ")+" ")
		}
		return out
	}
	parts := strings.SplitAfter(text, seps[0])
	if len(parts) == 1 {
		return splitRecursive(text, max, seps[1:])
	}
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) == "" {
			continue
		}
		out = append(out, splitRecursive(p, max, seps[1:])...)
	}
	return out
}

func pack(units []string, max, overlap int) []string {
	var chunks []string
	var cur []string
	curN := 0
	flush := func() {
		if t := strings.TrimSpace(strings.Join(cur, "")); t != "" {
			chunks = append(chunks, t)
		}
	}
	for _, u := range units {
		n := wordCount(u)
		if curN+n > max && len(cur) > 0 {
			flush()
			var keep []string
			k := 0
			for i := len(cur) - 1; i >= 0; i-- {
				w := wordCount(cur[i])
				if k+w > overlap {
					break
				}
				keep = append([]string{cur[i]}, keep...)
				k += w
			}
			cur, curN = keep, k
			if curN+n > max {
				cur, curN = nil, 0
			}
		}
		cur = append(cur, u)
		curN += n
	}
	flush()
	return chunks
}
