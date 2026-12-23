package telegram

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/akzhol/saqbol/internal/detector"
)

func msg(text, lang string) Update {
	m := &Message{MessageID: 7, Text: text}
	m.Chat.ID = 42
	m.Chat.Type = "private"
	if lang != "" {
		m.From = &struct {
			LanguageCode string `json:"language_code"`
		}{lang}
	}
	return Update{UpdateID: 1, Message: m}
}

func noCheck(t *testing.T) Checker {
	return func(context.Context, string) (*detector.Result, bool, error) {
		t.Fatal("check must not be called")
		return nil, false, nil
	}
}

func TestStartIsLocalized(t *testing.T) {
	r := Handle(context.Background(), msg("/start", "kk"), noCheck(t))
	if r == nil || !strings.Contains(r.Text, "Сәлем! Мен") || r.ChatID != 42 || r.Method != "sendMessage" {
		t.Fatalf("kk start: %+v", r)
	}
	if r := Handle(context.Background(), msg("/start", "de"), noCheck(t)); !strings.Contains(r.Text, "Перешлите") {
		t.Fatalf("unknown lang falls back to ru: %q", r.Text)
	}
}

func TestEmptyAndLong(t *testing.T) {
	u := msg("", "en")
	if r := Handle(context.Background(), u, noCheck(t)); !strings.Contains(r.Text, "Send me the text") {
		t.Fatalf("empty: %q", r.Text)
	}
	if r := Handle(context.Background(), msg(strings.Repeat("я", detector.MaxLen+1), "ru"), noCheck(t)); !strings.Contains(r.Text, "Слишком длинный") {
		t.Fatalf("long: %q", r.Text)
	}
	if Handle(context.Background(), Update{}, noCheck(t)) != nil {
		t.Fatal("update without message must be ignored")
	}
}

func TestCaptionIsChecked(t *testing.T) {
	u := msg("", "ru")
	u.Message.Caption = "Апа, бұл мен"
	called := ""
	Handle(context.Background(), u, func(_ context.Context, s string) (*detector.Result, bool, error) {
		called = s
		return &detector.Result{Verdict: "safe", Language: "kk", Category: "legitimate"}, false, nil
	})
	if called != "Апа, бұл мен" {
		t.Fatalf("caption not checked: %q", called)
	}
}

func TestFormatEscapesAndLocalizes(t *testing.T) {
	r := &detector.Result{
		Verdict: detector.VerdictFraud, Risk: 87, Language: "kk", Category: "relative_in_trouble",
		Explanation: "Ссылка <script>alert(1)</script> & т.б.", Advice: "Ақша аудармаңыз.",
		RedFlags: []string{"<b>жаңа нөмір</b>"}, MaskedItems: 1,
	}
	out := Format(r, true)
	for _, want := range []string{"🔴 <b>Алаяқтық</b> — қауіп 87%", "«Туысқан» ақша сұрайды", "&lt;script&gt;", "&amp;", "&lt;b&gt;жаңа нөмір", "кэштен", "жасырылды"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "<script>") {
		t.Fatal("model output must be escaped")
	}
}

func TestCheckErrorGivesFriendlyMessage(t *testing.T) {
	r := Handle(context.Background(), msg("hello", "en"), func(context.Context, string) (*detector.Result, bool, error) {
		return nil, false, errors.New("boom")
	})
	if !strings.Contains(r.Text, "couldn’t check") || r.LinkPreviewOptions == nil || !r.LinkPreviewOptions.IsDisabled {
		t.Fatalf("error reply: %+v", r)
	}
}
