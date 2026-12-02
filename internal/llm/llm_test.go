package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestComplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model     string              `json:"model"`
			Messages  []map[string]string `json:"messages"`
			MaxTokens int                 `json:"max_tokens"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		if r.URL.Path != "/v1/chat/completions" || req.Model != "m" || req.MaxTokens != 9 {
			w.WriteHeader(400)
			return
		}
		reply := req.Messages[len(req.Messages)-1]["content"] + "|" + req.Messages[0]["role"]
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "  " + reply + " \n"}}}})
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL + "/v1/", Model: "m", MaxTokens: 9}
	got, err := c.Complete(context.Background(), "sys", "hi")
	if err != nil || got != "hi|system" {
		t.Fatalf("%q %v", got, err)
	}
	got, _ = c.Complete(context.Background(), "", "hi")
	if got != "hi|user" {
		t.Fatalf("no system message expected: %q", got)
	}
}

func TestCompleteErrors(t *testing.T) {
	for name, body := range map[string]string{"json": "{", "empty": `{"choices":[]}`, "http": ""} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if body == "" {
					w.WriteHeader(422)
				}
				w.Write([]byte(body))
			}))
			defer srv.Close()
			c := &Client{BaseURL: srv.URL, MaxRetries: -1, Backoff: time.Millisecond, HTTP: srv.Client()}
			if _, err := c.Complete(context.Background(), "", "x"); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
