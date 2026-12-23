// Command telegrambot runs the SaqBol Telegram bot on your own computer with
// long polling — no AWS and no public URL needed. Handy for development and
// as a demo fallback. It uses the same handler as the cloud webhook.
//
//	read -s "TELEGRAM_BOT_TOKEN?Bot token: "; export TELEGRAM_BOT_TOKEN
//	go run ./cmd/telegrambot              # demo model
//	GEMINI_API_KEY=... go run ./cmd/telegrambot
//
// If a webhook is set for the bot (cloud deployment), Telegram refuses
// polling; run with -delete-webhook to switch the bot back to polling.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/akzhol/saqbol/internal/app"
	"github.com/akzhol/saqbol/internal/detector"
	"github.com/akzhol/saqbol/internal/llm"
	"github.com/akzhol/saqbol/internal/store"
	"github.com/akzhol/saqbol/internal/telegram"
)

type client struct {
	base  string
	token string
	http  *http.Client
}

func (c *client) call(ctx context.Context, method string, payload any, out any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/bot"+c.token+"/"+method, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		// never print the URL: it contains the token
		return fmt.Errorf("%s: request failed", method)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var env struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return fmt.Errorf("%s: HTTP %d", method, resp.StatusCode)
	}
	if !env.OK {
		return fmt.Errorf("%s: %s", method, env.Description)
	}
	if out != nil {
		return json.Unmarshal(env.Result, out)
	}
	return nil
}

func main() {
	deleteWebhook := flag.Bool("delete-webhook", false, "remove the cloud webhook so this bot can poll")
	flag.Parse()

	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		log.Fatal(`TELEGRAM_BOT_TOKEN is not set. Run: read -s "TELEGRAM_BOT_TOKEN?Bot token: "; export TELEGRAM_BOT_TOKEN`)
	}
	base := os.Getenv("TELEGRAM_API_BASE") // tests only; default is the real Bot API
	if base == "" {
		base = "https://api.telegram.org"
	}
	c := &client{base: base, token: token, http: &http.Client{Timeout: 60 * time.Second}}
	ctx := context.Background()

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
	}
	h := &app.Handler{Det: det, Store: store.NewMemory(), Model: modelID, Stage: "local", Log: app.Logger()}

	if *deleteWebhook {
		if err := c.call(ctx, "deleteWebhook", map[string]any{}, nil); err != nil {
			log.Fatal(err)
		}
		log.Print("webhook removed — the bot now works by polling")
	}
	var me struct {
		Username string `json:"username"`
	}
	if err := c.call(ctx, "getMe", map[string]any{}, &me); err != nil {
		log.Fatalf("%v (is the token correct?)", err)
	}
	log.Printf("SaqBol bot @%s is running (model: %s). Press Ctrl+C to stop.", me.Username, modelID)

	var offset int64
	for {
		var updates []telegram.Update
		err := c.call(ctx, "getUpdates", map[string]any{
			"offset": offset, "timeout": 30, "allowed_updates": []string{"message"},
		}, &updates)
		if err != nil {
			log.Printf("getUpdates: %v", err)
			if isConflict(err) {
				log.Fatal("a webhook is set for this bot (cloud mode). Run with -delete-webhook to use polling here.")
			}
			time.Sleep(3 * time.Second)
			continue
		}
		for _, u := range updates {
			offset = u.UpdateID + 1
			reply := h.TelegramReply(ctx, u)
			if reply == nil {
				continue
			}
			reply.Method = "" // sendMessage takes the same fields without "method"
			if err := c.call(ctx, "sendMessage", reply, nil); err != nil {
				log.Printf("sendMessage: %v", err)
			}
		}
	}
}

func isConflict(err error) bool {
	return err != nil && bytes.Contains([]byte(err.Error()), []byte("webhook is active"))
}
