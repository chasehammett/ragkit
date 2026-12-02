package embed

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeServer returns embeddings [len(text), 1, 0] in reverse index order.
func fakeServer(t *testing.T, calls *atomic.Int32, inputs *[]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			w.WriteHeader(404)
			return
		}
		calls.Add(1)
		var req embedRequest
		json.NewDecoder(r.Body).Decode(&req)
		*inputs = append(*inputs, req.Input...)
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		var data []item
		for i := len(req.Input) - 1; i >= 0; i-- {
			data = append(data, item{i, []float32{float32(len(req.Input[i])), 1, 0}})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
}

func TestClientBatchesPrefixesNormalizesAndOrders(t *testing.T) {
	var calls atomic.Int32
	var inputs []string
	srv := fakeServer(t, &calls, &inputs)
	defer srv.Close()
	c := &Client{BaseURL: srv.URL + "/v1/", Model: "m", QueryPrefix: "q: ", DocPrefix: "d: ", BatchSize: 2}
	vecs, err := c.Embed(context.Background(), []string{"a", "bbb", "cc"}, Document)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("want 2 batches, got %d", calls.Load())
	}
	if inputs[0] != "d: a" || inputs[2] != "d: cc" {
		t.Fatalf("prefix not applied: %q", inputs)
	}
	for i, wantLen := range []float64{4, 6, 5} { // len("d: a")=4 ...
		v := vecs[i]
		if math.Abs(float64(v[0])/float64(v[1])-wantLen) > 1e-4 {
			t.Errorf("vec %d out of order: %v", i, v)
		}
		if n := math.Sqrt(float64(Dot(v, v))); math.Abs(n-1) > 1e-5 {
			t.Errorf("vec %d not normalized: %f", i, n)
		}
	}
	inputs = nil
	if _, err := c.Embed(context.Background(), []string{"x"}, Query); err != nil || inputs[0] != "q: x" {
		t.Fatalf("query prefix: %q %v", inputs, err)
	}
}

func TestEmptyInput(t *testing.T) {
	v, err := (&Client{}).Embed(context.Background(), nil, Query)
	if v != nil || err != nil {
		t.Fatal(v, err)
	}
}

func respond(body string, code int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
}

func TestResponseValidation(t *testing.T) {
	cases := map[string]string{
		"bad json":       `{`,
		"count mismatch": `{"data":[]}`,
		"bad index":      `{"data":[{"index":5,"embedding":[1]}]}`,
		"dup index":      `{"data":[{"index":0,"embedding":[1]},{"index":0,"embedding":[1]}]}`,
		"dim mismatch":   `{"data":[{"index":0,"embedding":[1,2]},{"index":1,"embedding":[1]}]}`,
		"empty vector":   `{"data":[{"index":0,"embedding":[]},{"index":1,"embedding":[]}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			srv := respond(body, 200)
			defer srv.Close()
			_, err := (&Client{BaseURL: srv.URL}).Embed(context.Background(), []string{"a", "b"}, Document)
			if err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestHTTPErrorAndDefaults(t *testing.T) {
	srv := respond("nope", 401)
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, APIKey: "k", MaxRetries: -1, Backoff: time.Millisecond}
	if _, err := c.Embed(context.Background(), []string{"a"}, Document); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatal(err)
	}
	d := &Client{}
	if d.retries() != 4 || d.backoff() != 500*time.Millisecond || d.httpClient().Timeout != 120*time.Second {
		t.Fatal("defaults")
	}
	if c.retries() != 0 || c.backoff() != time.Millisecond {
		t.Fatal("overrides")
	}
	hc := &http.Client{}
	if (&Client{HTTP: hc}).httpClient() != hc {
		t.Fatal("custom http client")
	}
}

func TestHashing(t *testing.T) {
	h := Hashing{Dim: 64}
	a, _ := h.Embed(context.Background(), []string{"red apple pie", "red apple pie", "blue whale song", ""}, Document)
	if Dot(a[0], a[1]) < 0.999 {
		t.Fatal("not deterministic")
	}
	if Dot(a[0], a[2]) > 0.5 {
		t.Fatal("unrelated texts too similar")
	}
	if len(a[3]) != 64 || Dot(a[3], a[3]) != 0 {
		t.Fatal("empty text should be zero vector")
	}
	d, _ := Hashing{}.Embed(context.Background(), []string{"x"}, Query)
	if len(d[0]) != 256 {
		t.Fatal("default dim")
	}
}

func TestPrefixesTable(t *testing.T) {
	for _, k := range []string{"bge", "e5", "nomic", "none"} {
		if _, ok := Prefixes[k]; !ok {
			t.Fatal(k)
		}
	}
}
