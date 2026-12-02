// Package core holds the types shared by every stage of the pipeline.
package core

// Document is a unit of source content before chunking.
type Document struct {
	ID    string            `json:"id"`
	Title string            `json:"title,omitempty"`
	Text  string            `json:"text"`
	Meta  map[string]string `json:"meta,omitempty"`
}

// Chunk is a retrievable slice of a Document.
type Chunk struct {
	ID        string            `json:"id"`
	DocID     string            `json:"doc_id"`
	Index     int               `json:"index"`
	Title     string            `json:"title,omitempty"`
	Text      string            `json:"text"`
	Meta      map[string]string `json:"meta,omitempty"`
	Embedding []float32         `json:"-"`
}

// EmbedText is what gets embedded for a chunk. The document title is
// prepended so that chunks deep inside a document keep their context.
func (c Chunk) EmbedText() string {
	if c.Title == "" {
		return c.Text
	}
	return c.Title + "\n\n" + c.Text
}

// Hit is a chunk returned by a retrieval stage with that stage's score.
type Hit struct {
	Chunk Chunk   `json:"chunk"`
	Score float64 `json:"score"`
}

// Filter restricts results to chunks whose Meta contains every key/value pair.
type Filter map[string]string

// Match reports whether meta satisfies the filter.
func (f Filter) Match(meta map[string]string) bool {
	for k, v := range f {
		if meta[k] != v {
			return false
		}
	}
	return true
}
