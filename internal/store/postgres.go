package store

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"

	"github.com/chasehammett/ragkit/internal/core"
)

// Postgres stores chunks in Postgres with pgvector (HNSW, cosine) for dense
// search and a generated tsvector column (GIN) for lexical search.
//
// Lexical ranking here is Postgres ts_rank_cd, not BM25. It is good enough
// as a hybrid component; if you need BM25 parity at scale, add the
// pg_search or VectorChord-bm25 extension and swap LexicalSearch.
type Postgres struct {
	pool     *pgxpool.Pool
	table    string
	dim      int
	EfSearch int // hnsw.ef_search per query; default 100 (pgvector default is 40)
}

var identRe = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// OpenPostgres connects and runs idempotent migrations for a table of the
// given embedding dimension. table must be a lowercase SQL identifier.
func OpenPostgres(ctx context.Context, dsn, table string, dim int) (*Postgres, error) {
	if !identRe.MatchString(table) {
		return nil, fmt.Errorf("store: invalid table name %q", table)
	}
	if dim <= 0 || dim > 16000 {
		return nil, fmt.Errorf("store: invalid dimension %d", dim)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	p := &Postgres{pool: pool, table: table, dim: dim, EfSearch: 100}
	if err := p.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return p, nil
}

func (p *Postgres) migrate(ctx context.Context) error {
	t := p.table
	stmts := []string{
		`CREATE EXTENSION IF NOT EXISTS vector`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
			id        text PRIMARY KEY,
			doc_id    text NOT NULL,
			idx       int  NOT NULL,
			title     text NOT NULL DEFAULT '',
			body      text NOT NULL,
			meta      jsonb NOT NULL DEFAULT '{}',
			embedding vector(%d) NOT NULL,
			tsv       tsvector GENERATED ALWAYS AS (to_tsvector('english', title || ' ' || body)) STORED
		)`, t, p.dim),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_doc_idx ON %s (doc_id)`, t, t),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_meta_idx ON %s USING gin (meta jsonb_path_ops)`, t, t),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_tsv_idx ON %s USING gin (tsv)`, t, t),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_hnsw_idx ON %s USING hnsw (embedding vector_cosine_ops) WITH (m = 16, ef_construction = 64)`, t, t),
	}
	for _, s := range stmts {
		if _, err := p.pool.Exec(ctx, s); err != nil {
			return fmt.Errorf("store: migrate: %w", err)
		}
	}
	var dim int
	err := p.pool.QueryRow(ctx, `SELECT atttypmod FROM pg_attribute WHERE attrelid = $1::regclass AND attname = 'embedding'`, t).Scan(&dim)
	if err != nil {
		return fmt.Errorf("store: read dimension: %w", err)
	}
	if dim != p.dim {
		return fmt.Errorf("%w: table %s is vector(%d), embedder produces %d; use a new table per model", ErrDimension, t, dim, p.dim)
	}
	return nil
}

// Upsert implements Store.
func (p *Postgres) Upsert(ctx context.Context, chunks []core.Chunk) error {
	if len(chunks) == 0 {
		return nil
	}
	q := fmt.Sprintf(`INSERT INTO %s (id, doc_id, idx, title, body, meta, embedding)
		VALUES ($1, $2, $3, $4, $5, $6, $7::vector)
		ON CONFLICT (id) DO UPDATE SET doc_id = EXCLUDED.doc_id, idx = EXCLUDED.idx, title = EXCLUDED.title,
			body = EXCLUDED.body, meta = EXCLUDED.meta, embedding = EXCLUDED.embedding`, p.table)
	batch := &pgx.Batch{}
	for _, c := range chunks {
		if c.ID == "" {
			return fmt.Errorf("store: chunk has empty ID")
		}
		if len(c.Embedding) != p.dim {
			return fmt.Errorf("%w: chunk %s has %d, store has %d", ErrDimension, c.ID, len(c.Embedding), p.dim)
		}
		meta, _ := json.Marshal(nonNil(c.Meta))
		batch.Queue(q, c.ID, c.DocID, c.Index, c.Title, c.Text, meta, pgvector.NewVector(c.Embedding))
	}
	return p.pool.SendBatch(ctx, batch).Close()
}

func nonNil(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// DeleteDocument implements Store.
func (p *Postgres) DeleteDocument(ctx context.Context, docID string) error {
	_, err := p.pool.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE doc_id = $1`, p.table), docID)
	return err
}

// VectorSearch implements Store.
func (p *Postgres) VectorSearch(ctx context.Context, vec []float32, k int, f core.Filter) ([]core.Hit, error) {
	if len(vec) != p.dim {
		return nil, fmt.Errorf("%w: query has %d, store has %d", ErrDimension, len(vec), p.dim)
	}
	meta, _ := json.Marshal(nonNil(f))
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // read-only; rollback after commit is a no-op
	if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL hnsw.ef_search = %d`, max(p.EfSearch, k))); err != nil {
		return nil, err
	}
	// iterative_scan keeps filtered HNSW queries from returning < k rows (pgvector >= 0.8).
	if _, err := tx.Exec(ctx, `SET LOCAL hnsw.iterative_scan = relaxed_order`); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT id, doc_id, idx, title, body, meta, 1 - (embedding <=> $1::vector) AS score
		FROM %s WHERE meta @> $2 ORDER BY embedding <=> $1::vector LIMIT $3`, p.table),
		pgvector.NewVector(vec), meta, k)
	if err != nil {
		return nil, err
	}
	hits, err := scanHits(rows)
	if err != nil {
		return nil, err
	}
	return hits, tx.Commit(ctx)
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// OrQuery turns free text into an OR'd tsquery string ("a | b | c"), so
// natural-language questions match on any term rather than requiring all.
func OrQuery(q string) string {
	var terms []string
	for _, t := range nonWord.Split(strings.ToLower(q), -1) {
		if t != "" {
			terms = append(terms, t)
		}
	}
	return strings.Join(terms, " | ")
}

// LexicalSearch implements Store.
func (p *Postgres) LexicalSearch(ctx context.Context, query string, k int, f core.Filter) ([]core.Hit, error) {
	tsq := OrQuery(query)
	if tsq == "" {
		return nil, nil
	}
	meta, _ := json.Marshal(nonNil(f))
	rows, err := p.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, doc_id, idx, title, body, meta, ts_rank_cd(tsv, q, 32) AS score
		FROM %s, to_tsquery('english', $1) q
		WHERE tsv @@ q AND meta @> $2 ORDER BY score DESC LIMIT $3`, p.table), tsq, meta, k)
	if err != nil {
		return nil, err
	}
	return scanHits(rows)
}

func scanHits(rows pgx.Rows) ([]core.Hit, error) {
	defer rows.Close()
	var out []core.Hit
	for rows.Next() {
		var h core.Hit
		var meta []byte
		if err := rows.Scan(&h.Chunk.ID, &h.Chunk.DocID, &h.Chunk.Index, &h.Chunk.Title, &h.Chunk.Text, &meta, &h.Score); err != nil {
			return nil, err
		}
		if len(meta) > 2 {
			if err := json.Unmarshal(meta, &h.Chunk.Meta); err != nil {
				return nil, err
			}
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// Count implements Store.
func (p *Postgres) Count(ctx context.Context) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s`, p.table)).Scan(&n)
	return n, err
}

// Close implements Store.
func (p *Postgres) Close() error {
	p.pool.Close()
	return nil
}
