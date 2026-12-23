package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestGeminiGenerateRequestShapeAndThoughtFiltering(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "k" {
			t.Errorf("missing api key header")
		}
		if r.URL.Path != "/models/m:generateContent" {
			t.Errorf("path %s", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"thinking...","thought":true},{"text":" Astana. "}]},"finishReason":"STOP"}],
			"usageMetadata":{"promptTokenCount":12,"candidatesTokenCount":3,"thoughtsTokenCount":5}}`))
	}))
	defer srv.Close()

	g, err := NewGemini(GeminiConfig{APIKey: "k", Model: "m", BaseURL: srv.URL, ThinkingLevel: "minimal"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := g.Generate(context.Background(), GenerateRequest{Prompt: "q", System: "s", Temperature: 1, MaxTokens: 64, JSON: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Astana." {
		t.Fatalf("thought parts must be dropped, got %q", res.Text)
	}
	if res.InputTokens != 12 || res.OutputTokens != 8 {
		t.Fatalf("usage %+v", res)
	}
	gc := got["generationConfig"].(map[string]any)
	if gc["responseMimeType"] != "application/json" || gc["maxOutputTokens"].(float64) != 64 {
		t.Fatalf("generationConfig %v", gc)
	}
	if gc["thinkingConfig"].(map[string]any)["thinkingLevel"] != "minimal" {
		t.Fatalf("thinking config %v", gc["thinkingConfig"])
	}
	if got["systemInstruction"] == nil {
		t.Fatal("system instruction missing")
	}
}

func TestGeminiRetriesThenRateLimited(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(429)
		w.Write([]byte(`{"error":{"status":"RESOURCE_EXHAUSTED"}}`))
	}))
	defer srv.Close()
	g, _ := NewGemini(GeminiConfig{APIKey: "k", Model: "m", BaseURL: srv.URL, MaxAttempts: 2, ThinkingBudget: -1})
	_, err := g.Generate(context.Background(), GenerateRequest{Prompt: "q"})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("want ErrRateLimited, got %v", err)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("want 2 attempts, got %d", calls)
	}
}

func TestGeminiNoRetryOn400AndBlocked(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":"bad model"}`))
			return
		}
		w.Write([]byte(`{"promptFeedback":{"blockReason":"SAFETY"}}`))
	}))
	defer srv.Close()
	g, _ := NewGemini(GeminiConfig{APIKey: "k", Model: "m", BaseURL: srv.URL, ThinkingBudget: -1})
	if _, err := g.Generate(context.Background(), GenerateRequest{Prompt: "q"}); err == nil || calls != 1 {
		t.Fatalf("400 must fail fast: err=%v calls=%d", err, calls)
	}
	if _, err := g.Generate(context.Background(), GenerateRequest{Prompt: "q"}); !errors.Is(err, ErrBlocked) {
		t.Fatalf("want ErrBlocked, got %v", err)
	}
}
