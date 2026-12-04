// Package server exposes ingestion, search, and grounded answers over HTTP.
//
//	POST   /v1/documents        {"documents":[{"id","title","text","meta"}]}  -> {"chunks": n}
//	DELETE /v1/documents/{id}
//	POST   /v1/search           {"query","k","filter"}                      -> retrieve.Result
//	POST   /v1/ask              {"query","k","filter"}                      -> Answer
//	GET    /healthz
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"github.com/chasehammett/ragkit/internal/assemble"
	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/ingest"
	"github.com/chasehammett/ragkit/internal/llm"
	"github.com/chasehammett/ragkit/internal/retrieve"
)

// Server wires the pipeline to HTTP.
type Server struct {
	Pipeline *retrieve.Pipeline
	Indexer  *ingest.Indexer
	LLM      llm.Completer // nil disables /v1/ask
	// Context assembles retrieved chunks for /v1/ask (nil = rank order, no budget).
	Context *assemble.Builder
	// Persist, if set, runs after every write (e.g. saving a Memory store).
	Persist func() error
	// APIKey, if set, is required as "Authorization: Bearer <key>".
	APIKey  string
	MaxK    int   // default 100
	MaxBody int64 // bytes; default 32 MiB
	Log     *slog.Logger

	writeMu sync.Mutex // serializes index+persist so snapshots are consistent
}

// Handler returns the routed handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("POST /v1/documents", s.auth(s.upsert))
	mux.HandleFunc("DELETE /v1/documents/{id...}", s.auth(s.delete))
	mux.HandleFunc("POST /v1/search", s.auth(s.search))
	mux.HandleFunc("POST /v1/ask", s.auth(s.ask))
	return mux
}

func (s *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.APIKey != "" && r.Header.Get("Authorization") != "Bearer "+s.APIKey {
			writeErr(w, http.StatusUnauthorized, errors.New("unauthorized"))
			return
		}
		max := s.MaxBody
		if max <= 0 {
			max = 32 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, max)
		h(w, r)
	}
}

type queryReq struct {
	Query  string      `json:"query"`
	K      int         `json:"k"`
	Filter core.Filter `json:"filter"`
}

func (s *Server) parseQuery(w http.ResponseWriter, r *http.Request, defaultK int) (queryReq, bool) {
	var q queryReq
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return q, false
	}
	if strings.TrimSpace(q.Query) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("query is required"))
		return q, false
	}
	maxK := s.MaxK
	if maxK <= 0 {
		maxK = 100
	}
	if q.K <= 0 {
		q.K = defaultK
	}
	q.K = min(q.K, maxK)
	return q, true
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	q, ok := s.parseQuery(w, r, 10)
	if !ok {
		return
	}
	res, err := s.Pipeline.Search(r.Context(), q.Query, q.K, q.Filter)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) ask(w http.ResponseWriter, r *http.Request) {
	if s.LLM == nil {
		writeErr(w, http.StatusNotImplemented, errors.New("no LLM configured (set RAG_LLM_URL)"))
		return
	}
	q, ok := s.parseQuery(w, r, 6)
	if !ok {
		return
	}
	ans, err := Ask(r.Context(), s.Pipeline, s.LLM, s.Context, q.Query, q.K, q.Filter)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ans)
}

func (s *Server) upsert(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Documents []core.Document `json:"documents"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	for _, d := range req.Documents {
		if d.ID == "" {
			writeErr(w, http.StatusBadRequest, errors.New("every document needs an id"))
			return
		}
		if err := core.CheckText(d.Title + "\n" + d.Text); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("document %s: %w", d.ID, err))
			return
		}
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	n, err := s.Indexer.Index(r.Context(), req.Documents)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !s.persist(w) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"documents": len(req.Documents), "chunks": n})
}

func (s *Server) delete(w http.ResponseWriter, r *http.Request) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.Indexer.Store.DeleteDocument(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	if !s.persist(w) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) persist(w http.ResponseWriter) bool {
	if s.Persist == nil {
		return true
	}
	if err := s.Persist(); err != nil {
		s.fail(w, err)
		return false
	}
	return true
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	if s.Log != nil {
		s.Log.Error("request failed", "err", err)
	}
	writeErr(w, http.StatusInternalServerError, errors.New("internal error"))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v) //nolint:errcheck // client went away
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}
