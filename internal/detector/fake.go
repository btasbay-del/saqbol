package detector

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/akzhol/saqbol/internal/llm"
)

// FakeModel imitates the AI for tests and the offline dev server: it derives
// its answer from the rule engine plus a few phrases, and answers in the
// requested language. It is NOT a measurement of the real model.
type FakeModel struct{ Calls int }

func (f *FakeModel) Generate(_ context.Context, req llm.GenerateRequest) (llm.GenerateResult, error) {
	f.Calls++
	msg := req.Prompt
	if i := strings.Index(msg, "<<<MESSAGE"); i >= 0 {
		msg = msg[i+len("<<<MESSAGE"):]
	}
	msg = strings.TrimSuffix(strings.TrimSpace(msg), "MESSAGE>>>")
	sig, score := RuleCheck(msg)
	risk := score + 10
	if len(sig) == 0 {
		risk = 5
	}
	if risk > 100 {
		risk = 100
	}
	flags := []string{}
	for i, s := range sig {
		if i == 4 {
			break
		}
		flags = append(flags, s.Label)
	}
	expl, adv := fallbackText(langFromPrompt(req.Prompt), risk)
	b, _ := json.Marshal(AIResult{
		Verdict: VerdictFor(risk), Risk: risk, Category: categoryFromRules(sig),
		RedFlags: flags, Explanation: "[demo model] " + expl, Advice: adv,
	})
	return llm.GenerateResult{Text: string(b), InputTokens: len(req.Prompt) / 4, OutputTokens: len(b) / 4}, nil
}

func langFromPrompt(p string) string {
	switch {
	case strings.Contains(p, "in Kazakh"):
		return "kk"
	case strings.Contains(p, "in Russian"):
		return "ru"
	default:
		return "en"
	}
}
