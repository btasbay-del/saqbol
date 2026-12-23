// Package app wires environment configuration (set by Terraform) and the
// HTTP handlers. The same Handler serves AWS Lambda (cmd/api) and the local
// dev server (cmd/devserver), so what you test locally is what runs in AWS.
package app

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/akzhol/saqbol/internal/detector"
	"github.com/akzhol/saqbol/internal/metrics"
	"github.com/akzhol/saqbol/internal/phone"
	"github.com/akzhol/saqbol/internal/ratelimit"
	"github.com/akzhol/saqbol/internal/store"
	"github.com/akzhol/saqbol/internal/telegram"
)

type Env struct {
	Stage          string
	Table          string
	GeminiKeyParam string
	GeminiModel    string
	ThinkingLevel  string
	ThinkingBudget int
	Limits         ratelimit.Limits
	AIWait         time.Duration
	// TelegramSecretParam is the SSM parameter holding the webhook secret
	// that Telegram sends in X-Telegram-Bot-Api-Secret-Token.
	TelegramSecretParam string
	// PhonePepperParam is the SSM parameter holding the secret used to hash
	// phone numbers and reporter IPs (see package phone).
	PhonePepperParam string
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getint(k string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

func LoadEnv() Env {
	return Env{
		Stage:          getenv("STAGE", "dev"),
		Table:          os.Getenv("TABLE_NAME"),
		GeminiKeyParam: os.Getenv("GEMINI_KEY_PARAM"),
		GeminiModel:    getenv("GEMINI_MODEL", "gemini-3.1-flash-lite"),
		ThinkingLevel:  os.Getenv("THINKING_LEVEL"),
		ThinkingBudget: getint("THINKING_BUDGET", -1),
		Limits:         ratelimit.Limits{PerMinute: getint("LLM_RPM", 10), PerDay: getint("LLM_RPD", 400)},
		AIWait:         time.Duration(getint("AI_WAIT_SECONDS", 15)) * time.Second,

		TelegramSecretParam: os.Getenv("TELEGRAM_SECRET_PARAM"),
		PhonePepperParam:    os.Getenv("PHONE_PEPPER_PARAM"),
	}
}

// Storage is what the handler needs from persistence (DynamoDB in AWS,
// in-memory locally).
type Storage interface {
	PutCheck(ctx context.Context, c *store.Check) error
	GetCheck(ctx context.Context, id string) (*store.Check, error)
	GetCache(ctx context.Context, hash string) (*detector.Result, error)
	PutCache(ctx context.Context, hash string, r *detector.Result) error
	Count(ctx context.Context, fields ...string) error
	Stats(ctx context.Context) (map[string]int, error)
	PhoneReports(ctx context.Context, numberHash string) (int, error)
	AddPhoneReport(ctx context.Context, numberHash, reporterHash string) (added bool, total int, err error)
}

type Handler struct {
	Det   *detector.Detector
	Store Storage
	Model string
	Stage string
	Log   *slog.Logger
	// TelegramSecret enables POST /v1/telegram (empty = route disabled).
	TelegramSecret string
	// PhonePepper enables /v1/phone/* (empty = routes disabled).
	PhonePepper string
}

// ClientIPHeader is set by the entry points (Lambda, dev server) from what
// the client cannot forge; any value the client sends is overwritten.
const ClientIPHeader = "x-saqbol-client-ip"

type Response struct {
	Status int
	Body   any
}

func errResp(code int, msg string) Response { return Response{code, map[string]string{"error": msg}} }

// Route dispatches "METHOD /path" with a JSON body; framework-agnostic.
// headers must have lower-case keys (API Gateway v2 already does that).
func (h *Handler) Route(ctx context.Context, method, path, body string, headers map[string]string) Response {
	switch {
	case method == "GET" && path == "/v1/health":
		return Response{200, map[string]string{"status": "ok", "stage": h.Stage}}
	case method == "GET" && path == "/v1/config":
		return Response{200, map[string]any{"model": h.Model, "max_length": detector.MaxLen, "languages": []string{"kk", "ru", "en"}}}
	case method == "POST" && path == "/v1/check":
		return h.check(ctx, body)
	case method == "GET" && strings.HasPrefix(path, "/v1/checks/"):
		return h.getCheck(ctx, strings.TrimPrefix(path, "/v1/checks/"))
	case method == "POST" && strings.HasPrefix(path, "/v1/feedback/"):
		return h.feedback(ctx, strings.TrimPrefix(path, "/v1/feedback/"), body)
	case method == "POST" && path == "/v1/phone/check":
		return h.phoneCheck(ctx, body)
	case method == "POST" && path == "/v1/phone/report":
		return h.phoneReport(ctx, body, headers)
	case method == "POST" && path == "/v1/telegram":
		return h.telegramWebhook(ctx, body, headers)
	case method == "GET" && path == "/v1/stats":
		st, err := h.Store.Stats(ctx)
		if err != nil {
			return errResp(500, "storage error")
		}
		return Response{200, st}
	}
	return errResp(404, "route not found")
}

func (h *Handler) check(ctx context.Context, body string) Response {
	var in struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		return errResp(400, "invalid JSON body")
	}
	c, err := h.CheckText(ctx, in.Text, "web")
	if err != nil {
		return errResp(400, err.Error())
	}
	return Response{200, c}
}

// CheckText is the one code path for every channel (web, Telegram):
// cache → detector → store → statistics and metrics.
func (h *Handler) CheckText(ctx context.Context, text, source string) (*store.Check, error) {
	masked, _ := detector.Mask(strings.TrimSpace(text))
	hash := store.CacheKey(masked)

	// Cache first: the same scam is sent to thousands of people.
	if r, err := h.Store.GetCache(ctx, hash); err == nil {
		c := &store.Check{ID: store.NewID(), Cached: true, Result: r}
		h.save(ctx, c, source)
		return c, nil
	}

	r, err := h.Det.Check(ctx, text)
	if err != nil {
		return nil, err
	}
	c := &store.Check{ID: store.NewID(), Result: r}
	_ = h.Store.PutCache(ctx, hash, r)
	h.save(ctx, c, source)
	return c, nil
}

// TelegramReply handles one Telegram update (used by the webhook and by
// the local polling bot).
func (h *Handler) TelegramReply(ctx context.Context, u telegram.Update) *telegram.Reply {
	return telegram.Handle(ctx, u, func(ctx context.Context, text string) (*detector.Result, bool, error) {
		c, err := h.CheckText(ctx, text, "telegram")
		if err != nil {
			return nil, false, err
		}
		return c.Result, c.Cached, nil
	})
}

// telegramWebhook answers Telegram's webhook call. The reply is returned in
// the response body as a sendMessage method call, so the Lambda never holds
// the bot token. It always answers 200 (except for a bad secret): any other
// status makes Telegram retry the same update again and again.
func (h *Handler) telegramWebhook(ctx context.Context, body string, headers map[string]string) Response {
	if h.TelegramSecret == "" {
		return errResp(404, "telegram is not configured")
	}
	got := headers["x-telegram-bot-api-secret-token"]
	if subtle.ConstantTimeCompare([]byte(got), []byte(h.TelegramSecret)) != 1 {
		return errResp(401, "bad secret token")
	}
	var u telegram.Update
	if err := json.Unmarshal([]byte(body), &u); err != nil {
		h.Log.Warn("telegram: bad update", "err", err.Error())
		return Response{200, map[string]bool{"ok": true}}
	}
	reply := h.TelegramReply(ctx, u)
	if reply == nil {
		return Response{200, map[string]bool{"ok": true}}
	}
	return Response{200, reply}
}

func (h *Handler) save(ctx context.Context, c *store.Check, source string) {
	if err := h.Store.PutCheck(ctx, c); err != nil {
		h.Log.Error("put check", "err", err.Error())
	}
	fields := append(store.StatFields(c.Result, c.Cached), "source_"+source)
	if err := h.Store.Count(ctx, fields...); err != nil {
		h.Log.Error("count", "err", err.Error())
	}
	r := c.Result
	ms := []metrics.Metric{
		{Name: "Checks", Value: 1, Unit: "Count"},
		{Name: "CheckLatency", Value: float64(r.LatencyMs), Unit: "Milliseconds"},
	}
	if r.Verdict == detector.VerdictFraud {
		ms = append(ms, metrics.Metric{Name: "FraudDetected", Value: 1, Unit: "Count"})
	}
	if r.Mode == "rules_only" && !c.Cached {
		ms = append(ms, metrics.Metric{Name: "AIFallback", Value: 1, Unit: "Count"})
	}
	if c.Cached {
		ms = append(ms, metrics.Metric{Name: "CacheHits", Value: 1, Unit: "Count"})
	}
	metrics.Emit(map[string]string{"Service": "api"}, ms...)
	h.Log.Info("check", "id", c.ID, "verdict", r.Verdict, "risk", r.Risk, "mode", r.Mode,
		"lang", r.Language, "category", r.Category, "cached", c.Cached, "latency_ms", r.LatencyMs, "source", source)
	if r.AIError != "" {
		h.Log.Warn("ai fallback", "id", c.ID, "err", r.AIError)
	}
}

func (h *Handler) getCheck(ctx context.Context, id string) Response {
	if id == "" || len(id) > 64 {
		return errResp(400, "bad id")
	}
	c, err := h.Store.GetCheck(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return errResp(404, "check not found")
	}
	if err != nil {
		return errResp(500, "storage error")
	}
	return Response{200, c}
}

// feedback records whether the user agrees with the verdict — a simple,
// privacy-friendly quality signal in production.
func (h *Handler) feedback(ctx context.Context, id, body string) Response {
	var in struct {
		Correct bool `json:"correct"`
	}
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		return errResp(400, "invalid JSON body")
	}
	c, err := h.Store.GetCheck(ctx, id)
	if err != nil {
		return errResp(404, "check not found")
	}
	field := "feedback_wrong_" + c.Result.Verdict
	if in.Correct {
		field = "feedback_correct_" + c.Result.Verdict
	}
	if err := h.Store.Count(ctx, field); err != nil {
		return errResp(500, "storage error")
	}
	return Response{200, map[string]string{"status": "thanks"}}
}

// phoneCheck: kind of number + crowdsourced reports.
func (h *Handler) phoneCheck(ctx context.Context, body string) Response {
	n, hash, resp := h.parsePhone(body)
	if resp != nil {
		return *resp
	}
	reports, err := h.Store.PhoneReports(ctx, hash)
	if err != nil {
		h.Log.Error("phone reports", "err", err.Error())
		return errResp(500, "storage error")
	}
	r := phone.Evaluate(n, reports)
	_ = h.Store.Count(ctx, "phone_checks", "phone_verdict_"+r.Verdict, "phone_kind_"+n.Kind)
	metrics.Emit(map[string]string{"Service": "api"}, metrics.Metric{Name: "PhoneChecks", Value: 1, Unit: "Count"})
	h.Log.Info("phone check", "kind", n.Kind, "country", n.Country, "reports", reports, "verdict", r.Verdict)
	return Response{200, r}
}

// phoneReport: one report per person (keyed hash of the client IP) per
// number per 30 days, so one person cannot push a number to "fraud" alone.
func (h *Handler) phoneReport(ctx context.Context, body string, headers map[string]string) Response {
	n, hash, resp := h.parsePhone(body)
	if resp != nil {
		return *resp
	}
	if n.Kind == phone.KindShort {
		return errResp(400, "на короткие сервисные номера жаловаться нельзя")
	}
	ip := headers[ClientIPHeader]
	if ip == "" {
		ip = "unknown"
	}
	added, total, err := h.Store.AddPhoneReport(ctx, hash, phone.Hash(h.PhonePepper, "ip:"+ip))
	if err != nil {
		h.Log.Error("phone report", "err", err.Error())
		return errResp(500, "storage error")
	}
	if added {
		_ = h.Store.Count(ctx, "phone_reports")
		metrics.Emit(map[string]string{"Service": "api"}, metrics.Metric{Name: "PhoneReports", Value: 1, Unit: "Count"})
	}
	h.Log.Info("phone report", "kind", n.Kind, "added", added, "reports", total)
	return Response{200, map[string]any{"added": added, "result": phone.Evaluate(n, total)}}
}

func (h *Handler) parsePhone(body string) (phone.Number, string, *Response) {
	if h.PhonePepper == "" {
		r := errResp(503, "проверка номеров не настроена")
		return phone.Number{}, "", &r
	}
	var in struct {
		Number string `json:"number"`
	}
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		r := errResp(400, "invalid JSON body")
		return phone.Number{}, "", &r
	}
	n, err := phone.Parse(in.Number)
	if err != nil {
		r := errResp(400, err.Error())
		return phone.Number{}, "", &r
	}
	return n, phone.Hash(h.PhonePepper, n.E164), nil
}

// ServeHTTP lets the same handler run as a plain net/http server (dev server).
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body []byte
	if r.Body != nil {
		body = make([]byte, 0, 4096)
		buf := make([]byte, 4096)
		for len(body) < 16<<10 {
			n, err := r.Body.Read(buf)
			body = append(body, buf[:n]...)
			if err != nil {
				break
			}
		}
	}
	headers := map[string]string{}
	for k, v := range r.Header {
		if len(v) > 0 {
			headers[strings.ToLower(k)] = v[0]
		}
	}
	ip := r.RemoteAddr
	if i := strings.LastIndex(ip, ":"); i > 0 {
		ip = ip[:i]
	}
	headers[ClientIPHeader] = strings.Trim(ip, "[]")
	resp := h.Route(r.Context(), r.Method, r.URL.Path, string(body), headers)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(resp.Status)
	_ = json.NewEncoder(w).Encode(resp.Body)
}

func Logger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
}
