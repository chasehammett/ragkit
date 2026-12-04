// Package store persists chunks with their embeddings and serves dense
// (vector) and lexical (keyword) search over them.
package store

import (
	"context"
	"errors"

	"github.com/chasehammett/ragkit/internal/core"
)

// Store is implemented by Memory (exact search, file-backed) and Postgres
// (pgvector HNSW + Postgres full-text search).
type Store interface {
	// Upsert inserts chunks or replaces chunks with the same ID. Every chunk
	// must carry an Embedding of the store's dimension.
	Upsert(ctx context.Context, chunks []core.Chunk) error
	// DeleteDocument removes every chunk of a document.
	DeleteDocument(ctx context.Context, docID string) error
	// ReplaceDocuments atomically removes every chunk of docIDs and inserts
	// chunks (which must belong to those documents). Either all of it
	// happens or none does, so a failure never leaves a document missing.
	ReplaceDocuments(ctx context.Context, docIDs []string, chunks []core.Chunk) error
	// VectorSearch returns the k chunks nearest to the (normalized) query
	// vector by cosine similarity.
	VectorSearch(ctx context.Context, vec []float32, k int, f core.Filter) ([]core.Hit, error)
	// LexicalSearch returns the k best keyword matches.
	LexicalSearch(ctx context.Context, query string, k int, f core.Filter) ([]core.Hit, error)
	// Count is the number of live chunks.
	Count(ctx context.Context) (int, error)
	Close() error
}

// ErrDimension is returned when a vector's length does not match the store.
var ErrDimension = errors.New("store: embedding dimension mismatch")
