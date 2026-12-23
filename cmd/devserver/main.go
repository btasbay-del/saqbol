// Command devserver runs SaqBol locally: the web UI plus the same API
// handler that runs in Lambda, with in-memory storage.
//
//	go run ./cmd/devserver                       # demo model (no key needed)
//	GEMINI_API_KEY=... go run ./cmd/devserver    # real Gemini
//	open http://localhost:8080
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/akzhol/saqbol/internal/app"
	"github.com/akzhol/saqbol/internal/detector"
	"github.com/akzhol/saqbol/internal/llm"
	"github.com/akzhol/saqbol/internal/phone"
	"github.com/akzhol/saqbol/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	det := &detector.Detector{AIWait: 20 * time.Second}
	modelID := "demo (fake)"
	if key := os.Getenv("GEMINI_API_KEY"); key != "" {
		model := os.Getenv("GEMINI_MODEL")
		if model == "" {
			model = "gemini-3.1-flash-lite"
		}
		g, err := llm.NewGemini(llm.GeminiConfig{APIKey: key, Model: model, ThinkingLevel: os.Getenv("THINKING_LEVEL"), ThinkingBudget: -1})
		if err != nil {
			log.Fatal(err)
		}
		det.Model, modelID = g, model
	} else {
		det.Model = &detector.FakeModel{}
		log.Print("GEMINI_API_KEY not set — using the demo model (answers are derived from the rules)")
	}

	mem := store.NewMemory()
	h := &app.Handler{Det: det, Store: mem, Model: modelID, Stage: "local", Log: app.Logger(),
		// Local only: in AWS the pepper is a random secret in SSM.
		PhonePepper: "local-dev-pepper"}
	seedDemoReports(mem, h.PhonePepper)
	mux := http.NewServeMux()
	mux.Handle("/v1/", h)
	mux.HandleFunc("/config.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Write([]byte(`window.SAQBOL_CONFIG = {"apiBase":"","stage":"local"};`))
	})
	mux.Handle("/", http.FileServer(http.Dir("web")))
	log.Printf("SaqBol on http://localhost%s (model: %s)", *addr, modelID)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

// DemoScamNumber already has reports in the local demo, so the "fraud"
// verdict can be shown at once (locally every report comes from one IP and
// would count only once).
const DemoScamNumber = "+7 747 123 00 99"

func seedDemoReports(m *store.Memory, pepper string) {
	n, err := phone.Parse(DemoScamNumber)
	if err != nil {
		log.Fatal(err)
	}
	hash := phone.Hash(pepper, n.E164)
	for _, who := range []string{"demo-1", "demo-2", "demo-3", "demo-4"} {
		_, _, _ = m.AddPhoneReport(context.Background(), hash, who)
	}
	log.Printf("demo: %s has 4 reports", DemoScamNumber)
}
