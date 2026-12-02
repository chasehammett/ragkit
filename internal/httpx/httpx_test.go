package httpx

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSuccessSendsAuthAndBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer k" || string(b) != `{"x":1}` || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(400)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	b, err := PostJSON(context.Background(), srv.Client(), srv.URL, "k", []byte(`{"x":1}`), 0, time.Millisecond)
	if err != nil || string(b) != "ok" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestRetriesThenSucceeds(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) < 3 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	b, err := PostJSON(context.Background(), srv.Client(), srv.URL, "", nil, 3, time.Millisecond)
	if err != nil || string(b) != "ok" || n.Load() != 3 {
		t.Fatalf("%q %v calls=%d", b, err, n.Load())
	}
}

func TestNonRetryableFailsFast(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.WriteHeader(400)
		w.Write([]byte(strings.Repeat("e", 400)))
	}))
	defer srv.Close()
	_, err := PostJSON(context.Background(), srv.Client(), srv.URL, "", nil, 3, time.Millisecond)
	se, ok := err.(*StatusError)
	if !ok || se.Code != 400 || se.Retryable() || n.Load() != 1 || !strings.HasSuffix(se.Body, "...") || !strings.Contains(err.Error(), "http 400") {
		t.Fatalf("%v calls=%d", err, n.Load())
	}
}

func TestExhaustsRetries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	_, err := PostJSON(context.Background(), srv.Client(), srv.URL, "", nil, 2, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "after 3 attempts") {
		t.Fatal(err)
	}
}

func TestTransportErrorRetriedAndCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // connection refused
	_, err := PostJSON(context.Background(), http.DefaultClient, url, "", nil, 1, time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "after 2 attempts") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := PostJSON(ctx, http.DefaultClient, url, "", nil, 3, time.Hour); err != context.Canceled {
		t.Fatalf("want canceled, got %v", err)
	}
}

func TestCancelDuringBackoff(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := PostJSON(ctx, srv.Client(), srv.URL, "", nil, 3, time.Hour); err != context.DeadlineExceeded {
		t.Fatalf("got %v", err)
	}
}

func TestBadURLAndBodyReadError(t *testing.T) {
	if _, err := PostJSON(context.Background(), http.DefaultClient, "://bad", "", nil, 0, 0); err == nil {
		t.Fatal("expected error")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte("short"))
	}))
	defer srv.Close()
	if _, err := PostJSON(context.Background(), srv.Client(), srv.URL, "", nil, 0, 0); err == nil {
		t.Fatal("expected truncated body error")
	}
}
