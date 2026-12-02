package rerank

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// server scores each doc by its length and returns results shuffled.
func server(t *testing.T, format Format, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rerank" {
			w.WriteHeader(404)
			return
		}
		calls.Add(1)
		var req struct {
			Query     string   `json:"query"`
			Texts     []string `json:"texts"`
			Documents []string `json:"documents"`
			Model     string   `json:"model"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		docs := req.Texts
		if format == FormatCohere {
			docs = req.Documents
			if req.Model != "m" {
				w.WriteHeader(400)
				return
			}
		}
		type res struct {
			Index int     `json:"index"`
			Score float64 `json:"score,omitempty"`
			Rel   float64 `json:"relevance_score,omitempty"`
		}
		var out []res
		for i := len(docs) - 1; i >= 0; i-- {
			s := float64(len(docs[i]))
			if format == FormatCohere {
				out = append(out, res{Index: i, Rel: s})
			} else {
				out = append(out, res{Index: i, Score: s})
			}
		}
		if format == FormatCohere {
			json.NewEncoder(w).Encode(map[string]any{"results": out})
		} else {
			json.NewEncoder(w).Encode(out)
		}
	}))
}

func TestFormats(t *testing.T) {
	for _, f := range []Format{FormatTEI, FormatCohere, ""} {
		t.Run(string(f), func(t *testing.T) {
			var calls atomic.Int32
			wire := f
			if wire == "" {
				wire = FormatTEI
			}
			srv := server(t, wire, &calls)
			defer srv.Close()
			c := &Client{BaseURL: srv.URL + "/", Format: f, Model: "m", BatchSize: 2}
			got, err := c.Rerank(context.Background(), "q", []string{"a", "ccc", "bb"})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, []float64{1, 3, 2}) || calls.Load() != 2 {
				t.Fatalf("got %v calls %d", got, calls.Load())
			}
		})
	}
}

func TestEmptyAndUnknownFormat(t *testing.T) {
	if s, err := (&Client{}).Rerank(context.Background(), "q", nil); s != nil || err != nil {
		t.Fatal(s, err)
	}
	if _, err := (&Client{Format: "x"}).Rerank(context.Background(), "q", []string{"a"}); err == nil {
		t.Fatal("unknown format")
	}
}

func TestResponseValidation(t *testing.T) {
	cases := map[string]string{
		"bad json":  `{`,
		"count":     `[{"index":0,"score":1}]`,
		"bad index": `[{"index":9,"score":1},{"index":0,"score":1}]`,
		"dup index": `[{"index":0,"score":1},{"index":0,"score":1}]`,
		"http 400":  ``,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if body == "" {
					w.WriteHeader(400)
				}
				w.Write([]byte(body))
			}))
			defer srv.Close()
			c := &Client{BaseURL: srv.URL, MaxRetries: -1, Backoff: time.Millisecond, HTTP: srv.Client()}
			if _, err := c.Rerank(context.Background(), "q", []string{"a", "b"}); err == nil || !strings.HasPrefix(err.Error(), "rerank:") {
				t.Fatal(err)
			}
		})
	}
}
