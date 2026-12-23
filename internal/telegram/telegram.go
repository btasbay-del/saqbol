// Package telegram turns Telegram updates into SaqBol checks and formats the
// answer as a Telegram message in the language of the checked text.
//
// It has no network code: the AWS deployment answers Telegram's webhook call
// with the reply in the HTTP response body (so the Lambda never needs the bot
// token), and the local polling bot (cmd/telegrambot) sends the same reply
// with sendMessage.
package telegram

import (
	"context"
	"fmt"
	"html"
	"strings"

	"github.com/akzhol/saqbol/internal/detector"
)

// Update is the part of a Telegram update the bot uses.
type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message"`
}

type Message struct {
	MessageID int64  `json:"message_id"`
	Text      string `json:"text"`
	Caption   string `json:"caption"` // text of a forwarded photo/screenshot message
	Chat      struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	From *struct {
		LanguageCode string `json:"language_code"`
	} `json:"from"`
}

// Reply is a sendMessage call. With Method set it can be returned directly
// as the body of the webhook response; Telegram then executes it.
type Reply struct {
	Method             string           `json:"method,omitempty"`
	ChatID             int64            `json:"chat_id"`
	Text               string           `json:"text"`
	ParseMode          string           `json:"parse_mode"`
	ReplyParameters    *ReplyParameters `json:"reply_parameters,omitempty"`
	LinkPreviewOptions *LinkPreview     `json:"link_preview_options,omitempty"`
}

type ReplyParameters struct {
	MessageID                int64 `json:"message_id"`
	AllowSendingWithoutReply bool  `json:"allow_sending_without_reply"`
}

type LinkPreview struct {
	IsDisabled bool `json:"is_disabled"`
}

// Checker runs one SaqBol check (the same code path as POST /v1/check).
type Checker func(ctx context.Context, text string) (r *detector.Result, cached bool, err error)

// Handle returns the reply for one update, or nil when there is nothing to
// answer (edited messages, channel posts, service messages).
func Handle(ctx context.Context, u Update, check Checker) *Reply {
	m := u.Message
	if m == nil {
		return nil
	}
	uiLang := userLang(m)
	text := strings.TrimSpace(m.Text)
	if text == "" {
		text = strings.TrimSpace(m.Caption)
	}

	reply := func(body string) *Reply {
		return &Reply{
			Method: "sendMessage", ChatID: m.Chat.ID, Text: body, ParseMode: "HTML",
			ReplyParameters:    &ReplyParameters{MessageID: m.MessageID, AllowSendingWithoutReply: true},
			LinkPreviewOptions: &LinkPreview{IsDisabled: true}, // never preview a scam link
		}
	}

	switch {
	case text == "":
		return reply(t(uiLang, "need_text"))
	case strings.HasPrefix(text, "/start"), strings.HasPrefix(text, "/help"):
		return reply(t(uiLang, "welcome"))
	case strings.HasPrefix(text, "/"):
		return reply(t(uiLang, "need_text"))
	case len([]rune(text)) > detector.MaxLen:
		return reply(t(uiLang, "too_long"))
	}

	r, cached, err := check(ctx, text)
	if err != nil || r == nil {
		return reply(t(uiLang, "error"))
	}
	return reply(Format(r, cached))
}

func userLang(m *Message) string {
	if m.From != nil {
		switch strings.ToLower(m.From.LanguageCode) {
		case "kk":
			return "kk"
		case "en":
			return "en"
		}
	}
	return "ru"
}

var icons = map[string]string{
	detector.VerdictFraud:      "🔴",
	detector.VerdictSuspicious: "🟠",
	detector.VerdictSafe:       "🟢",
}

// Format renders a check result as Telegram HTML in the result's language.
func Format(r *detector.Result, cached bool) string {
	l := r.Language
	if _, ok := texts[l]; !ok {
		l = "ru"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s <b>%s</b> — %s %d%%\n", icons[r.Verdict], esc(t(l, "verdict_"+r.Verdict)), esc(t(l, "risk")), r.Risk)
	fmt.Fprintf(&b, "%s: %s\n\n", esc(t(l, "type")), esc(category(l, r.Category)))
	if r.Explanation != "" {
		fmt.Fprintf(&b, "<b>%s</b>\n%s\n\n", esc(t(l, "why")), esc(r.Explanation))
	}
	if len(r.RedFlags) > 0 {
		fmt.Fprintf(&b, "<b>%s</b>\n", esc(t(l, "flags")))
		for _, f := range r.RedFlags {
			fmt.Fprintf(&b, "• %s\n", esc(f))
		}
		b.WriteString("\n")
	}
	if r.Advice != "" {
		fmt.Fprintf(&b, "<b>%s</b>\n%s\n", esc(t(l, "advice")), esc(r.Advice))
	}
	if r.Note != "" {
		fmt.Fprintf(&b, "\n<i>%s</i>\n", esc(r.Note))
	}
	if cached {
		fmt.Fprintf(&b, "\n<i>%s</i>\n", esc(t(l, "cached")))
	}
	if r.MaskedItems > 0 {
		fmt.Fprintf(&b, "\n<i>%s</i>", esc(t(l, "masked")))
	}
	return strings.TrimSpace(b.String())
}

// esc escapes text for Telegram's HTML parse mode. Message text, model output
// and red flags are all untrusted, so everything dynamic goes through here.
func esc(s string) string { return html.EscapeString(s) }

func t(lang, key string) string {
	if s, ok := texts[lang][key]; ok {
		return s
	}
	return texts["ru"][key]
}

func category(lang, c string) string {
	if s, ok := categories[lang][c]; ok {
		return s
	}
	return categories["ru"]["other_fraud"]
}

var texts = map[string]map[string]string{
	"ru": {
		"welcome":            "Сәлем! Я <b>SaqBol</b> 🛡\n\nПерешлите мне подозрительное SMS или вставьте его текст — скажу, мошенничество это или нет, и объясню почему.\n\nМожно писать на қазақша, русском или English. Номера телефонов и карт я скрываю перед проверкой.",
		"need_text":          "Пришлите текст подозрительного сообщения — я его проверю.",
		"too_long":           "Слишком длинный текст: пришлите до 1000 символов.",
		"error":              "Не получилось проверить сообщение. Попробуйте ещё раз через минуту.",
		"verdict_fraud":      "Мошенничество",
		"verdict_suspicious": "Подозрительно",
		"verdict_safe":       "Похоже на безопасное",
		"risk":               "риск",
		"type":               "Тип",
		"why":                "Почему",
		"flags":              "Тревожные признаки",
		"advice":             "Что делать",
		"cached":             "Это сообщение уже проверяли — ответ из кэша.",
		"masked":             "Личные данные из сообщения были скрыты перед проверкой.",
	},
	"kk": {
		"welcome":            "Сәлем! Мен <b>SaqBol</b> 🛡\n\nКүдікті SMS-ті маған жіберіңіз немесе мәтінін қойыңыз — алаяқтық па, жоқ па, айтып, себебін түсіндіремін.\n\nҚазақша, орысша немесе ағылшынша жаза аласыз. Телефон мен карта нөмірлерін тексеру алдында жасырамын.",
		"need_text":          "Күдікті хабарламаның мәтінін жіберіңіз — мен оны тексеремін.",
		"too_long":           "Мәтін тым ұзын: 1000 таңбаға дейін жіберіңіз.",
		"error":              "Хабарламаны тексеру мүмкін болмады. Бір минуттан кейін қайталап көріңіз.",
		"verdict_fraud":      "Алаяқтық",
		"verdict_suspicious": "Күдікті",
		"verdict_safe":       "Қауіпсіз сияқты",
		"risk":               "қауіп",
		"type":               "Түрі",
		"why":                "Неліктен",
		"flags":              "Қауіпті белгілер",
		"advice":             "Не істеу керек",
		"cached":             "Бұл хабарлама бұрын тексерілген — нәтиже кэштен алынды.",
		"masked":             "Хабарламадағы жеке деректер тексеру алдында жасырылды.",
	},
	"en": {
		"welcome":            "Hi! I’m <b>SaqBol</b> 🛡\n\nForward me a suspicious SMS or paste its text — I’ll tell you whether it’s a scam and explain why.\n\nYou can write in Kazakh, Russian or English. I hide phone and card numbers before checking.",
		"need_text":          "Send me the text of the suspicious message and I’ll check it.",
		"too_long":           "The text is too long: please send up to 1,000 characters.",
		"error":              "I couldn’t check the message. Please try again in a minute.",
		"verdict_fraud":      "Fraud",
		"verdict_suspicious": "Suspicious",
		"verdict_safe":       "Looks safe",
		"risk":               "risk",
		"type":               "Type",
		"why":                "Why",
		"flags":              "Red flags",
		"advice":             "What to do",
		"cached":             "This message was checked before — answer from the cache.",
		"masked":             "Personal data in the message was hidden before the check.",
	},
}

var categories = map[string]map[string]string{
	"ru": {
		"fake_bank": "Фальшивый банк / «служба безопасности»", "fake_government": "Поддельный госорган, штраф, суд",
		"relative_in_trouble": "«Родственник» просит деньги", "prize_or_bonus": "Выигрыш, приз, бонус",
		"parcel_delivery": "Посылка / доставка", "investment": "Лёгкий заработок, инвестиции",
		"job_offer": "Фальшивая работа", "phishing_link": "Фишинговая ссылка",
		"other_fraud": "Другой вид мошенничества", "legitimate": "Обычное сообщение",
	},
	"kk": {
		"fake_bank": "Жалған банк / «қауіпсіздік қызметі»", "fake_government": "Жалған мемлекеттік орган, айыппұл, сот",
		"relative_in_trouble": "«Туысқан» ақша сұрайды", "prize_or_bonus": "Ұтыс, сыйлық, бонус",
		"parcel_delivery": "Сәлемдеме / жеткізу", "investment": "Оңай табыс, инвестиция",
		"job_offer": "Жалған жұмыс ұсынысы", "phishing_link": "Фишингтік сілтеме",
		"other_fraud": "Алаяқтықтың басқа түрі", "legitimate": "Қалыпты хабарлама",
	},
	"en": {
		"fake_bank": "Fake bank / “security service”", "fake_government": "Fake government agency, fine or court",
		"relative_in_trouble": "“Relative” asking for money", "prize_or_bonus": "Prize or bonus",
		"parcel_delivery": "Parcel / delivery", "investment": "Easy income, investment",
		"job_offer": "Fake job offer", "phishing_link": "Phishing link",
		"other_fraud": "Other fraud", "legitimate": "Regular message",
	},
}
