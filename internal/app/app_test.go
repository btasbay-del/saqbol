package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/akzhol/saqbol/internal/detector"
	"github.com/akzhol/saqbol/internal/phone"
	"github.com/akzhol/saqbol/internal/store"
	"github.com/akzhol/saqbol/internal/telegram"
)

func newHandler() (*Handler, *detector.FakeModel) {
	f := &detector.FakeModel{}
	return &Handler{
		Det: &detector.Detector{Model: f}, Store: store.NewMemory(), Model: "fake", Stage: "test",
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, f
}

func TestCheckCacheStatsFeedback(t *testing.T) {
	h, f := newHandler()
	ctx := context.Background()
	body := `{"text":"Kaspi: карта заблокирована. Срочно перейдите kaspi-help.top и сообщите код из SMS"}`

	r1 := h.Route(ctx, "POST", "/v1/check", body, nil)
	if r1.Status != 200 {
		t.Fatalf("status %d %v", r1.Status, r1.Body)
	}
	c1 := r1.Body.(*store.Check)
	if c1.Cached || c1.Result.Verdict != detector.VerdictFraud {
		t.Fatalf("first check: %+v", c1.Result)
	}

	// same scam, different spacing/case → cache hit, no second model call
	r2 := h.Route(ctx, "POST", "/v1/check", `{"text":"kaspi:  карта заблокирована. срочно перейдите kaspi-help.top и сообщите код из sms"}`, nil)
	if c2 := r2.Body.(*store.Check); !c2.Cached || f.Calls != 1 {
		t.Fatalf("expected cache hit with 1 model call, got cached=%v calls=%d", c2.Cached, f.Calls)
	}

	if r := h.Route(ctx, "GET", "/v1/checks/"+c1.ID, "", nil); r.Status != 200 {
		t.Fatalf("get check: %d", r.Status)
	}
	if r := h.Route(ctx, "POST", "/v1/feedback/"+c1.ID, `{"correct":true}`, nil); r.Status != 200 {
		t.Fatalf("feedback: %d", r.Status)
	}
	st := h.Route(ctx, "GET", "/v1/stats", "", nil).Body.(map[string]int)
	if st["total"] != 2 || st["verdict_fraud"] != 2 || st["cache_hits"] != 1 || st["feedback_correct_fraud"] != 1 {
		t.Fatalf("stats %v", st)
	}
	b, _ := json.Marshal(r1.Body)
	if len(b) == 0 {
		t.Fatal("response must serialize")
	}
}

func TestValidation(t *testing.T) {
	h, _ := newHandler()
	ctx := context.Background()
	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/v1/check", `not json`, 400},
		{"POST", "/v1/check", `{"text":"   "}`, 400},
		{"GET", "/v1/checks/nope", "", 404},
		{"GET", "/v1/unknown", "", 404},
		{"GET", "/v1/health", "", 200},
	} {
		if r := h.Route(ctx, c.method, c.path, c.body, nil); r.Status != c.want {
			t.Errorf("%s %s → %d, want %d", c.method, c.path, r.Status, c.want)
		}
	}
}

func TestPersonalDataNeverStored(t *testing.T) {
	h, _ := newHandler()
	r := h.Route(context.Background(), "POST", "/v1/check", `{"text":"Мама, это я, новый номер +7 701 555 44 33, скинь на 4400 4301 2345 6789"}`, nil)
	c := r.Body.(*store.Check)
	stored, _ := h.Store.GetCheck(context.Background(), c.ID)
	b, _ := json.Marshal(stored)
	for _, leak := range []string{"701 555", "4400 4301"} {
		if strings.Contains(string(b), leak) {
			t.Fatalf("personal data %q stored: %s", leak, b)
		}
	}
}

func TestTelegramWebhook(t *testing.T) {
	h, _ := newHandler()
	ctx := context.Background()
	update := `{"update_id":1,"message":{"message_id":5,"chat":{"id":99,"type":"private"},"from":{"language_code":"kk"},"text":"Апа, бұл мен, жаңа нөмірден. Шұғыл ақша аударып жіберші"}}`

	if r := h.Route(ctx, "POST", "/v1/telegram", update, nil); r.Status != 404 {
		t.Fatalf("disabled route: %d", r.Status)
	}
	h.TelegramSecret = "s3cret"
	if r := h.Route(ctx, "POST", "/v1/telegram", update, map[string]string{"x-telegram-bot-api-secret-token": "wrong"}); r.Status != 401 {
		t.Fatalf("wrong secret: %d", r.Status)
	}
	r := h.Route(ctx, "POST", "/v1/telegram", update, map[string]string{"x-telegram-bot-api-secret-token": "s3cret"})
	reply, ok := r.Body.(*telegram.Reply)
	if r.Status != 200 || !ok || reply.Method != "sendMessage" || reply.ChatID != 99 {
		t.Fatalf("webhook reply: %d %+v", r.Status, r.Body)
	}
	if !strings.Contains(reply.Text, "Алаяқтық") && !strings.Contains(reply.Text, "Күдікті") {
		t.Fatalf("expected a Kazakh verdict, got:\n%s", reply.Text)
	}
	// a broken update must still get 200, or Telegram retries forever
	if r := h.Route(ctx, "POST", "/v1/telegram", "not json", map[string]string{"x-telegram-bot-api-secret-token": "s3cret"}); r.Status != 200 {
		t.Fatalf("bad update: %d", r.Status)
	}
	st := h.Route(ctx, "GET", "/v1/stats", "", nil).Body.(map[string]int)
	if st["source_telegram"] != 1 {
		t.Fatalf("telegram checks must be counted: %v", st)
	}
}

func TestPhoneCheckAndReports(t *testing.T) {
	h, _ := newHandler()
	h.PhonePepper = "test-pepper"
	ctx := context.Background()
	num := `{"number":"+7 701 555 44 33"}`
	ipHeaders := func(ip string) map[string]string { return map[string]string{ClientIPHeader: ip} }

	r := h.Route(ctx, "POST", "/v1/phone/check", num, nil)
	if r.Status != 200 || r.Body.(phone.Result).Verdict != phone.VerdictUnknown {
		t.Fatalf("clean number: %d %+v", r.Status, r.Body)
	}

	// the same person reporting twice counts once
	for i := 0; i < 2; i++ {
		h.Route(ctx, "POST", "/v1/phone/report", num, ipHeaders("10.0.0.1"))
	}
	if got := h.Route(ctx, "POST", "/v1/phone/check", num, nil).Body.(phone.Result).Reports; got != 1 {
		t.Fatalf("duplicate report from one IP must count once, got %d", got)
	}

	h.Route(ctx, "POST", "/v1/phone/report", `{"number":"87015554433"}`, ipHeaders("10.0.0.2")) // same number, other format
	h.Route(ctx, "POST", "/v1/phone/report", num, ipHeaders("10.0.0.3"))
	res := h.Route(ctx, "POST", "/v1/phone/check", num, nil).Body.(phone.Result)
	if res.Reports != 3 || res.Verdict != phone.VerdictFraud {
		t.Fatalf("3 reports → fraud, got %+v", res)
	}
	b, _ := json.Marshal(res)
	if strings.Contains(string(b), "5554433") {
		t.Fatalf("the full number must never be returned: %s", b)
	}

	if r := h.Route(ctx, "POST", "/v1/phone/report", `{"number":"1414"}`, ipHeaders("10.0.0.4")); r.Status != 400 {
		t.Fatalf("short numbers cannot be reported: %d", r.Status)
	}
	if r := h.Route(ctx, "POST", "/v1/phone/check", `{"number":"hello"}`, nil); r.Status != 400 {
		t.Fatalf("invalid number: %d", r.Status)
	}
	st := h.Route(ctx, "GET", "/v1/stats", "", nil).Body.(map[string]int)
	if st["phone_reports"] != 3 || st["phone_checks"] != 3 {
		t.Fatalf("stats %v", st)
	}

	h.PhonePepper = ""
	if r := h.Route(ctx, "POST", "/v1/phone/check", num, nil); r.Status != 503 {
		t.Fatalf("no pepper → 503, got %d", r.Status)
	}
}
