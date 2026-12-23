// Command eval measures detection quality on data/testset.jsonl and compares
// "rules only" with "rules + AI (hybrid)". "fraud" and "suspicious" verdicts
// both count as a positive (flagged) prediction.
//
//	go run ./cmd/eval                          # rules only + demo model
//	GEMINI_API_KEY=... go run ./cmd/eval       # rules only + real Gemini
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/akzhol/saqbol/internal/detector"
	"github.com/akzhol/saqbol/internal/llm"
)

type sample struct {
	ID, Lang, Label, Text string
}

type counts struct{ tp, fp, fn, tn int }

func (c *counts) add(flagged, fraud bool) {
	switch {
	case flagged && fraud:
		c.tp++
	case flagged:
		c.fp++
	case fraud:
		c.fn++
	default:
		c.tn++
	}
}

func (c counts) row(name string) string {
	p := ratio(c.tp, c.tp+c.fp)
	r := ratio(c.tp, c.tp+c.fn)
	f1 := 0.0
	if p+r > 0 {
		f1 = 2 * p * r / (p + r)
	}
	acc := ratio(c.tp+c.tn, c.tp+c.tn+c.fp+c.fn)
	return fmt.Sprintf("| %-18s | %3d | %3d | %3d | %3d | %.2f | %.2f | %.2f | %.2f |", name, c.tp, c.fp, c.fn, c.tn, acc, p, r, f1)
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

func main() {
	path := flag.String("data", "data/testset.jsonl", "labeled test set")
	rpm := flag.Int("rpm", 10, "max Gemini requests per minute")
	flag.Parse()

	f, err := os.Open(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var data []sample
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var s sample
		if err := json.Unmarshal(sc.Bytes(), &s); err == nil {
			data = append(data, s)
		}
	}
	f.Close()

	var model llm.Client = &detector.FakeModel{}
	modelName := "demo model (NOT a real measurement)"
	if key := os.Getenv("GEMINI_API_KEY"); key != "" {
		m := os.Getenv("GEMINI_MODEL")
		if m == "" {
			m = "gemini-3.1-flash-lite"
		}
		g, err := llm.NewGemini(llm.GeminiConfig{APIKey: key, Model: m, ThinkingLevel: os.Getenv("THINKING_LEVEL"), ThinkingBudget: -1,
			Limiter: tick{time.NewTicker(time.Minute / time.Duration(*rpm))}})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		model, modelName = g, m
	}
	hybrid := &detector.Detector{Model: model, AIWait: 90 * time.Second}
	rulesOnly := &detector.Detector{}

	byLang := map[string]*[2]counts{}
	var total [2]counts
	var fallbacks int
	var errorsList []string
	for i, s := range data {
		if byLang[s.Lang] == nil {
			byLang[s.Lang] = &[2]counts{}
		}
		fraud := s.Label == "fraud"
		r0, _ := rulesOnly.Check(context.Background(), s.Text)
		r1, _ := hybrid.Check(context.Background(), s.Text)
		if r1.Mode != "hybrid" {
			fallbacks++
		}
		f0, f1 := r0.Verdict != detector.VerdictSafe, r1.Verdict != detector.VerdictSafe
		byLang[s.Lang][0].add(f0, fraud)
		byLang[s.Lang][1].add(f1, fraud)
		total[0].add(f0, fraud)
		total[1].add(f1, fraud)
		if f1 != fraud {
			errorsList = append(errorsList, fmt.Sprintf("%s (%s, risk %d, label %s)", s.ID, r1.Verdict, r1.Risk, s.Label))
		}
		fmt.Fprintf(os.Stderr, "\r%d/%d", i+1, len(data))
	}
	fmt.Fprintln(os.Stderr)

	fmt.Printf("Model: %s · %d messages · AI fallbacks: %d\n\n", modelName, len(data), fallbacks)
	fmt.Println("| Detector / slice   |  TP |  FP |  FN |  TN | Acc  | Prec | Rec  | F1   |")
	fmt.Println("|--------------------|-----|-----|-----|-----|------|------|------|------|")
	fmt.Println(total[0].row("rules · all"))
	fmt.Println(total[1].row("hybrid · all"))
	langs := make([]string, 0, len(byLang))
	for l := range byLang {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	for _, l := range langs {
		fmt.Println(byLang[l][0].row("rules · " + l))
		fmt.Println(byLang[l][1].row("hybrid · " + l))
	}
	if len(errorsList) > 0 {
		fmt.Println("\nHybrid errors:", errorsList)
	}
}

type tick struct{ t *time.Ticker }

func (t tick) Acquire(ctx context.Context, _ string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.t.C:
		return nil
	}
}
