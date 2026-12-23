// Package llm defines the model-facing interface used by the detector and a
// Gemini REST implementation. The detector only talks to the Client
// interface, so tests and the local dev server can use a fake model.
package llm

import (
	"context"
	"errors"
)

// Purpose tags every call (used in logs and metrics).
type Purpose string

const PurposeClassify Purpose = "classify"

// GenerateRequest is a single text-generation call.
type GenerateRequest struct {
	Purpose     Purpose
	System      string
	Prompt      string
	Temperature float64
	MaxTokens   int
	JSON        bool // ask the model for application/json output
}

// GenerateResult is the model output plus usage accounting.
type GenerateResult struct {
	Text         string
	InputTokens  int
	OutputTokens int
}

// Client is the only dependency the pipeline has on a model provider.
type Client interface {
	Generate(ctx context.Context, req GenerateRequest) (GenerateResult, error)
}

// Limiter is consulted before every outbound model call. The production
// implementation is a DynamoDB-backed distributed limiter that keeps all
// Lambda instances together under the Gemini free-tier quota.
type Limiter interface {
	Acquire(ctx context.Context, kind string) error
}

// NopLimiter never blocks.
type NopLimiter struct{}

func (NopLimiter) Acquire(context.Context, string) error { return nil }

var (
	// ErrRateLimited means the provider kept answering 429 after all retries.
	ErrRateLimited = errors.New("llm: rate limited by provider")
	// ErrDailyQuota means our own daily budget (free-tier guard) is spent.
	ErrDailyQuota = errors.New("llm: daily request budget exhausted")
	// ErrBlocked means the provider returned no candidate (safety block etc.).
	ErrBlocked = errors.New("llm: response blocked or empty")
)
