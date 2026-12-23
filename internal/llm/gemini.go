package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
)

// GeminiConfig configures the Gemini Developer API (generativelanguage.googleapis.com).
type GeminiConfig struct {
	APIKey string
	Model  string // e.g. "gemini-3.1-flash-lite" — keep configurable, model IDs change often
	// ThinkingLevel is sent for Gemini 3.x models ("minimal", "low", ...).
	// ThinkingBudget is sent for Gemini 2.5 models (0 disables thinking).
	// Leave both empty/negative to send no thinking config.
	ThinkingLevel  string
	ThinkingBudget int
	BaseURL        string
	MaxAttempts    int
	HTTPClient     *http.Client
	Limiter        Limiter
}

// Gemini implements Client over the REST API. It has no SDK dependency on
// purpose: the Lambda binary stays small and the request shape is explicit.
type Gemini struct {
	cfg GeminiConfig
}

func NewGemini(cfg GeminiConfig) (*Gemini, error) {
	if cfg.APIKey == "" {
		return nil, errors.New("gemini: empty API key")
	}
	if cfg.Model == "" {
		return nil, errors.New("gemini: empty model id")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://generativelanguage.googleapis.com/v1beta"
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 2 // synchronous API: fail fast and fall back to rules
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 20 * time.Second}
	}
	if cfg.Limiter == nil {
		cfg.Limiter = NopLimiter{}
	}
	return &Gemini{cfg: cfg}, nil
}

type gPart struct {
	Text    string `json:"text,omitempty"`
	Thought bool   `json:"thought,omitempty"`
}

type gContent struct {
	Role  string  `json:"role,omitempty"`
	Parts []gPart `json:"parts"`
}

type gGenerateResponse struct {
	Candidates []struct {
		Content      gContent `json:"content"`
		FinishReason string   `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
	} `json:"usageMetadata"`
}

func (g *Gemini) Generate(ctx context.Context, req GenerateRequest) (GenerateResult, error) {
	genCfg := map[string]any{"temperature": req.Temperature}
	if req.MaxTokens > 0 {
		genCfg["maxOutputTokens"] = req.MaxTokens
	}
	if req.JSON {
		genCfg["responseMimeType"] = "application/json"
	}
	switch {
	case g.cfg.ThinkingLevel != "":
		genCfg["thinkingConfig"] = map[string]any{"thinkingLevel": g.cfg.ThinkingLevel}
	case g.cfg.ThinkingBudget >= 0:
		genCfg["thinkingConfig"] = map[string]any{"thinkingBudget": g.cfg.ThinkingBudget}
	}
	body := map[string]any{
		"contents":         []gContent{{Role: "user", Parts: []gPart{{Text: req.Prompt}}}},
		"generationConfig": genCfg,
	}
	if req.System != "" {
		body["systemInstruction"] = gContent{Parts: []gPart{{Text: req.System}}}
	}

	url := fmt.Sprintf("%s/models/%s:generateContent", g.cfg.BaseURL, g.cfg.Model)
	var resp gGenerateResponse
	if err := g.post(ctx, "generate", url, body, &resp); err != nil {
		return GenerateResult{}, err
	}
	if len(resp.Candidates) == 0 {
		reason := "no candidates"
		if resp.PromptFeedback != nil && resp.PromptFeedback.BlockReason != "" {
			reason = resp.PromptFeedback.BlockReason
		}
		return GenerateResult{}, fmt.Errorf("%w: %s", ErrBlocked, reason)
	}
	var sb strings.Builder
	for _, p := range resp.Candidates[0].Content.Parts {
		if !p.Thought {
			sb.WriteString(p.Text)
		}
	}
	text := strings.TrimSpace(sb.String())
	if text == "" {
		return GenerateResult{}, fmt.Errorf("%w: empty text (finishReason=%s)", ErrBlocked, resp.Candidates[0].FinishReason)
	}
	return GenerateResult{
		Text:         text,
		InputTokens:  resp.UsageMetadata.PromptTokenCount,
		OutputTokens: resp.UsageMetadata.CandidatesTokenCount + resp.UsageMetadata.ThoughtsTokenCount,
	}, nil
}

// post performs one logical call with limiter + retries (exponential backoff
// with full jitter on 429/5xx). The limiter is consulted on every attempt,
// because every attempt consumes provider quota.
func (g *Gemini) post(ctx context.Context, kind, url string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	var lastErr error
	sawRateLimit := false
	for attempt := 0; attempt < g.cfg.MaxAttempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<attempt) * time.Second
			sleep := time.Duration(rand.Int64N(int64(backoff)))
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(sleep):
			}
		}
		if err := g.cfg.Limiter.Acquire(ctx, kind); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", g.cfg.APIKey)

		resp, err := g.cfg.HTTPClient.Do(req)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()

		switch {
		case resp.StatusCode == http.StatusOK:
			if err := json.Unmarshal(data, out); err != nil {
				return fmt.Errorf("gemini %s: decode: %w", kind, err)
			}
			return nil
		case resp.StatusCode == http.StatusTooManyRequests:
			sawRateLimit = true
			lastErr = fmt.Errorf("gemini %s: 429: %s", kind, truncate(string(data), 300))
		case resp.StatusCode >= 500:
			lastErr = fmt.Errorf("gemini %s: %d: %s", kind, resp.StatusCode, truncate(string(data), 300))
		default:
			// 4xx other than 429 is a caller/config bug: do not retry.
			return fmt.Errorf("gemini %s: %d: %s", kind, resp.StatusCode, truncate(string(data), 500))
		}
	}
	if sawRateLimit {
		return fmt.Errorf("%w (%v)", ErrRateLimited, lastErr)
	}
	return lastErr
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
