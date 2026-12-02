package embed

import (
	"context"
	"hash/fnv"
	"strings"
	"unicode"
)

// Hashing is a deterministic, model-free embedder (feature hashing of word
// unigrams and bigrams). It exists for tests and offline smoke runs. It is
// lexical, not semantic: never use it to judge retrieval quality.
type Hashing struct {
	Dim int // default 256
}

// Embed implements Embedder.
func (h Hashing) Embed(_ context.Context, texts []string, _ Kind) ([][]float32, error) {
	dim := h.Dim
	if dim <= 0 {
		dim = 256
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v := make([]float32, dim)
		words := strings.FieldsFunc(strings.ToLower(t), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		})
		for j, w := range words {
			v[bucket(w, dim)] += 1
			if j > 0 {
				v[bucket(words[j-1]+" "+w, dim)] += 0.5
			}
		}
		out[i] = Normalize(v)
	}
	return out, nil
}

func bucket(s string, dim int) int {
	f := fnv.New32a()
	f.Write([]byte(s))
	return int(f.Sum32() % uint32(dim))
}
