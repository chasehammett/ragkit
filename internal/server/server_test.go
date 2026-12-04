package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chasehammett/ragkit/internal/assemble"
	"github.com/chasehammett/ragkit/internal/chunk"
	"github.com/chasehammett/ragkit/internal/core"
	"github.com/chasehammett/ragkit/internal/embed"
	"github.com/chasehammett/ragkit/internal/ingest"
	"github.com/chasehammett/ragkit/internal/lexical"
	"github.com/chasehammett/ragkit/internal/retrieve"
	"github.com/chasehammett/ragkit/internal/store"
)

type echoLLM struct{ err error }

func (e echoLLM) Complete(_ context.Context, sys, user string) (string, error) {
	first, _, _ := strings.Cut(user, "\n")
	return "answer [1] from: " + first, e.err
}

type failStore struct{ store.Store }

type failRerank struct{}

func (failRerank) Rerank(context.Context, string, []string) ([]float64, error) {
	return nil, errors.New("down")
}

func (failStore) DeleteDocument(context.Context, string) error { return errors.New("db down") }

func newServer(t *testing.T) (*Server, *store.Memory, *int) {
	t.Helper()
	m := store.NewMemory(lexical.Params{})
	emb := embed.Hashing{Dim: 64}
	persisted := 0
	s := &Server{
		Pipeline: &retrieve.Pipeline{Store: m, Embedder: emb, Mode: retrieve.Hybrid},
		Indexer:  &ingest.Indexer{Splitter: chunk.Splitter{MaxWords: 50}, Embedder: emb, Store: m},
		LLM:      echoLLM{},
		Persist:  func() error { persisted++; return nil },
		APIKey:   "secret",
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return s, m, &persisted
}

func do(t *testing.T, h http.Handler, method, path, body string, auth bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if auth {
		req.Header.Set("Authorization", "Bearer secret")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestEndToEnd(t *testing.T) {
	s, m, persisted := newServer(t)
	h := s.Handler()
	if w := do(t, h, "GET", "/healthz", "", false); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := do(t, h, "POST", "/v1/search", `{"query":"x"}`, false); w.Code != 401 {
		t.Fatal("auth not enforced", w.Code)
	}
	docs := `{"documents":[{"id":"guide/rockets.md","title":"Rockets","text":"Rockets burn fuel to reach orbit."},
		{"id":"bread","title":"Bread","text":"Bread needs flour, water, and yeast.","meta":{"team":"kitchen"}}]}`
	w := do(t, h, "POST", "/v1/documents", docs, true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"chunks":2`) || *persisted != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = do(t, h, "POST", "/v1/search", `{"query":"how do rockets reach orbit","k":1}`, true)
	var res retrieve.Result
	json.Unmarshal(w.Body.Bytes(), &res)
	if w.Code != 200 || len(res.Hits) != 1 || res.Hits[0].Chunk.DocID != "guide/rockets.md" {
		t.Fatal(w.Code, w.Body.String())
	}
	w = do(t, h, "POST", "/v1/search", `{"query":"rockets","filter":{"team":"kitchen"}}`, true)
	json.Unmarshal(w.Body.Bytes(), &res)
	if len(res.Hits) != 1 || res.Hits[0].Chunk.DocID != "bread" {
		t.Fatal("filter", w.Body.String())
	}
	w = do(t, h, "POST", "/v1/ask", `{"query":"what does bread need"}`, true)
	var ans Answer
	json.Unmarshal(w.Body.Bytes(), &ans)
	if w.Code != 200 || !strings.HasPrefix(ans.Answer, "answer [1] from: [1] Bread") || len(ans.Sources) != 2 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := do(t, h, "DELETE", "/v1/documents/guide/rockets.md", "", true); w.Code != 204 || *persisted != 2 {
		t.Fatal(w.Code)
	}
	if n, _ := m.Count(context.Background()); n != 1 {
		t.Fatal("delete", n)
	}
}

func TestBadRequests(t *testing.T) {
	s, _, _ := newServer(t)
	s.MaxK, s.MaxBody = 5, 200
	h := s.Handler()
	cases := []struct{ method, path, body string }{
		{"POST", "/v1/search", `{`},
		{"POST", "/v1/search", `{"query":"  "}`},
		{"POST", "/v1/ask", `{`},
		{"POST", "/v1/documents", `{`},
		{"POST", "/v1/documents", `{"documents":[{"text":"no id"}]}`},
		{"POST", "/v1/documents", `{"documents":[{"id":"bin","text":"a\u0000\u0001b"}]}`},
		{"POST", "/v1/documents", `{"documents":[{"id":"x","text":"` + strings.Repeat("a", 300) + `"}]}`},
	}
	for _, c := range cases {
		if w := do(t, h, c.method, c.path, c.body, true); w.Code != 400 {
			t.Errorf("%s %s %q: got %d", c.method, c.path, c.body, w.Code)
		}
	}
	w := do(t, h, "POST", "/v1/search", `{"query":"x","k":500}`, true)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestFailures(t *testing.T) {
	s, _, _ := newServer(t)
	s.Persist = func() error { return errors.New("disk full") }
	h := s.Handler()
	if w := do(t, h, "POST", "/v1/documents", `{"documents":[{"id":"a","text":"x"}]}`, true); w.Code != 500 || strings.Contains(w.Body.String(), "disk") {
		t.Fatal("persist failure should be a generic 500", w.Code, w.Body.String())
	}
	if w := do(t, h, "DELETE", "/v1/documents/a", "", true); w.Code != 500 {
		t.Fatal(w.Code)
	}
	s.Indexer.Splitter = chunk.Splitter{MaxWords: 1, Overlap: 5}
	if w := do(t, h, "POST", "/v1/documents", `{"documents":[{"id":"a","text":"x"}]}`, true); w.Code != 500 {
		t.Fatal(w.Code)
	}
	s.Indexer.Store = failStore{}
	if w := do(t, h, "DELETE", "/v1/documents/a", "", true); w.Code != 500 {
		t.Fatal(w.Code)
	}
	s.Pipeline.Mode = "bogus"
	if w := do(t, h, "POST", "/v1/search", `{"query":"x"}`, true); w.Code != 500 {
		t.Fatal(w.Code)
	}
	if w := do(t, h, "POST", "/v1/ask", `{"query":"x"}`, true); w.Code != 500 {
		t.Fatal(w.Code)
	}
	s.Pipeline.Mode = retrieve.Lexical
	s.LLM = echoLLM{err: errors.New("llm down")}
	// Nothing retrieved: decline without calling the (broken) LLM.
	if w := do(t, h, "POST", "/v1/ask", `{"query":"x"}`, true); w.Code != 200 || !strings.Contains(w.Body.String(), NotFound) {
		t.Fatal(w.Code, w.Body.String())
	}
	s.Pipeline.Store.Upsert(context.Background(), []core.Chunk{{ID: "z", DocID: "z", Text: "x marks the spot", Embedding: make([]float32, 64)}})
	if w := do(t, h, "POST", "/v1/ask", `{"query":"x"}`, true); w.Code != 500 {
		t.Fatal(w.Code)
	}
	s.LLM = nil
	s.Log = nil
	if w := do(t, h, "POST", "/v1/ask", `{"query":"x"}`, true); w.Code != 501 {
		t.Fatal(w.Code)
	}
	s.Persist = nil
	s.Indexer.Store = store.NewMemory(lexical.Params{})
	s.Indexer.Splitter = chunk.Splitter{}
	if w := do(t, h, "POST", "/v1/documents", `{"documents":[{"id":"a","text":"x"}]}`, true); w.Code != 200 {
		t.Fatal("no persist hook", w.Code)
	}
	s.Pipeline.Store = nil
	var buf bytes.Buffer
	s.Log = slog.New(slog.NewTextHandler(&buf, nil))
	do(t, h, "POST", "/v1/search", `{"query":"x"}`, true)
	if !strings.Contains(buf.String(), "has no store") {
		t.Fatal("error not logged", buf.String())
	}
}

func TestAskDirect(t *testing.T) {
	m := store.NewMemory(lexical.Params{})
	m.Upsert(context.Background(), []core.Chunk{{ID: "a", DocID: "a", Title: "T", Text: "body", Embedding: []float32{1}}})
	p := &retrieve.Pipeline{Store: m, Mode: retrieve.Lexical}
	ans, err := Ask(context.Background(), p, echoLLM{}, nil, "body", 3, nil)
	if err != nil || len(ans.Sources) != 1 || ans.Sources[0].N != 1 || ans.Tokens == 0 {
		t.Fatal(ans, err)
	}
	// Nothing survives the post-rerank floor: decline without calling the LLM.
	p.PostRerank = []retrieve.Filter{retrieve.MinScore{Min: 1e9}}
	ans, err = Ask(context.Background(), p, echoLLM{err: errors.New("must not be called")}, nil, "body", 3, nil)
	if err != nil || ans.Answer != NotFound || len(ans.Sources) != 0 {
		t.Fatal(ans, err)
	}
	p.PostRerank = nil
	b := &assemble.Builder{Compress: &assemble.Compressor{Reranker: failRerank{}}}
	if _, err := Ask(context.Background(), p, echoLLM{}, b, "body", 3, nil); err == nil {
		t.Fatal("assembly error")
	}
}
