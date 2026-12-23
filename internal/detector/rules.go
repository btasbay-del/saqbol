package detector

import (
	"regexp"
	"strings"
)

// Signal is one red flag found by the rule engine.
type Signal struct {
	ID     string `json:"id"`
	Label  string `json:"label"` // shown in the UI (Russian)
	Weight int    `json:"weight"`
}

type rule struct {
	id     string
	label  string
	weight int
	match  func(lower string) bool
}

func anyOf(words ...string) func(string) bool {
	return func(s string) bool {
		for _, w := range words {
			if strings.Contains(s, w) {
				return true
			}
		}
		return false
	}
}

func both(a, b func(string) bool) func(string) bool {
	return func(s string) bool { return a(s) && b(s) }
}

func not(a func(string) bool) func(string) bool {
	return func(s string) bool { return !a(s) }
}

// Real one-time-code SMS from banks say "never tell anyone this code";
// such a message must not trigger the "asks for your code" rule.
var otpDisclaimer = anyOf("никому не", "не сообщайте", "не передавайте", "ешкімге", "айтпаңыз", "do not share", "don't share", "never share", "do not tell")

var (
	reURL       = regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+|\b[a-z0-9-]+\.(?:kz|ru|com|net|org|top|xyz|online|site|click|info|icu|buzz|shop|live|link|cc|me|io)\b(?:/\S*)?`)
	reShortener = regexp.MustCompile(`(?i)\b(?:bit\.ly|clck\.ru|tinyurl\.com|cutt\.ly|goo\.su|t\.ly|is\.gd|u\.to|vk\.cc|qps\.ru)/`)
	reBadTLD    = regexp.MustCompile(`(?i)\.(?:top|xyz|online|site|click|icu|buzz|shop|live|link|cc)\b`)
	reBrandLink = regexp.MustCompile(`(?i)\b(?:kaspi|halyk|egov|kazpost|jusan|forte|bcc|homecredit|freedom|kolesa|olx|wildberries)[a-z0-9]*-[a-z0-9-]*\.[a-z]{2,}|\b[a-z0-9-]+-(?:kaspi|halyk|egov|kazpost|jusan)\.[a-z]{2,}`)
)

// Keyword lists cover Russian, Kazakh and English. They are deliberately
// stems, so inflected forms ("заблокирована", "бұғатталды") still match.
var rules = []rule{
	{"link", "В сообщении есть ссылка", 10, func(s string) bool { return reURL.MatchString(s) }},
	{"short_link", "Сокращённая ссылка скрывает настоящий адрес", 20, func(s string) bool { return reShortener.MatchString(s) }},
	{"bad_tld", "Подозрительный домен (.top, .xyz, .online …)", 20, func(s string) bool { return reBadTLD.MatchString(s) }},
	{"fake_brand_link", "Ссылка маскируется под банк или госсервис", 25, func(s string) bool { return reBrandLink.MatchString(s) }},
	{"asks_code", "Просят сообщить код из SMS", 35, both(both(
		anyOf("код", "code", "пароль", "password"),
		anyOf("сообщ", "назов", "продиктуй", "отправьте", "скажите", "айтыңыз", "айтып", "айтсаңыз", "жіберіңіз", "send", "tell", "share", "введите на")),
		not(otpDisclaimer))},
	{"card_data", "Просят данные карты (номер, CVV, срок)", 30, anyOf("cvv", "cvc", "данные карты", "номер карты", "срок действия карты", "карта деректер", "card number")},
	{"urgency", "Давят срочностью или блокировкой", 15, anyOf("срочно", "немедленно", "в течение 24", "в течение часа", "заблокир", "блокировк", "приостановл", "шұғыл", "дереу", "бұғатта", "urgent", "immediately", "blocked", "suspended", "последнее предупреждение")},
	{"prize", "Обещают выигрыш, приз или бонус", 15, anyOf("выиграл", "выигрыш", "приз ", "приз!", "приз.", "призы", "бонус", "подарок", "розыгрыш", "ұтыс", "ұттыңыз", "сыйлық", "жүлде", "prize", "you won", "winner", "gift card")},
	{"relative", "Пишут от имени родственника с нового номера", 20, anyOf("это я", "новый номер", "мой новый", "попал в", "попала в", "бұл мен", "жаңа нөмір", "мама,", "папа,", "апа,", "it's me", "new number")},
	{"transfer", "Просят перевести деньги", 20, anyOf("переведи", "перевести", "скинь", "скиньте", "одолжи", "аударыңыз", "аударып жібер", "ақша аудар", "салып жібер", "transfer", "send money")},
	{"safe_account", "«Безопасный счёт» / «служба безопасности банка»", 30, anyOf("безопасный счет", "безопасный счёт", "служба безопасности", "қауіпсіз шот", "қауіпсіздік қызметі", "safe account", "security service")},
	{"investment", "Обещают лёгкий доход или инвестиции", 15, anyOf("доход от", "% в день", "в день без", "заработок от", "без вложений", "пассивный доход", "инвестиц", "крипт", "табыс табу", "күніне", "per day", "passive income", "crypto")},
	{"parcel", "Посылка/доставка с требованием перейти по ссылке", 10, both(
		anyOf("посылк", "доставк", "сәлемдеме", "жеткізу", "parcel", "delivery", "казпочт", "kazpost"),
		func(s string) bool { return reURL.MatchString(s) })},
	{"gov_pressure", "Пугают госорганом, штрафом или судом", 15, anyOf("штраф", "в суд", "судебн", "повестк", "полици", "налоговая", "айыппұл", "сотқа", "сот шешім", "полиция", "pay the fine", "court", "police")},
}

// RuleCheck runs all rules on the (masked) text and returns the matched
// signals and a score 0–100 (sum of weights, capped).
func RuleCheck(text string) ([]Signal, int) {
	lower := strings.ToLower(text)
	var sig []Signal
	score := 0
	for _, r := range rules {
		if r.match(lower) {
			sig = append(sig, Signal{ID: r.id, Label: r.label, Weight: r.weight})
			score += r.weight
		}
	}
	if score > 100 {
		score = 100
	}
	return sig, score
}
