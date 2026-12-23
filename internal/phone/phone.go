// Package phone checks a phone number without any external database:
//
//  1. Parse: normalise what people type (8 701 …, +7(701)…, 7011234567) and
//     tell what kind of number it is (Kazakhstan mobile, city, Russian,
//     foreign, short service number).
//  2. Signals: facts about the number itself that matter for fraud, such
//     as "a Russian mobile number" when the caller says he is a Kazakh bank.
//  3. Reports: how many people marked this number as a scammer (crowdsourced,
//     stored in DynamoDB under a keyed hash — never the number itself).
//
// Verdict never says "safe": no reports only means nobody has complained yet.
package phone

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
)

// Kinds of numbers.
const (
	KindKZMobile = "kz_mobile"
	KindKZCity   = "kz_city"
	KindKZFree   = "kz_free"
	KindRUMobile = "ru_mobile"
	KindRU       = "ru"
	KindForeign  = "foreign"
	KindShort    = "short"
)

// Verdicts.
const (
	VerdictFraud      = "fraud"      // many reports
	VerdictSuspicious = "suspicious" // some reports or a risky kind of number
	VerdictUnknown    = "unknown"    // nothing known against it — NOT "safe"
)

// FraudReports is the number of reports from different people after which
// the number is shown as a scammer.
const FraudReports = 3

var ErrInvalid = errors.New("не похоже на номер телефона")

// Number is a parsed phone number. E164 is kept server-side only (it is
// hashed before storage and never returned by the API).
type Number struct {
	E164    string `json:"-"`
	Display string `json:"display"` // masked: +7 701 *** ** 67
	Kind    string `json:"kind"`
	Country string `json:"country"` // ISO code: KZ, RU, … ("" for short numbers)
}

// Signal is one fact about the number, with its weight in the risk score.
type Signal struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Weight int    `json:"weight"`
}

// Result is what the API returns for one number.
type Result struct {
	Number      Number   `json:"number"`
	KindLabel   string   `json:"kind_label"`
	Reports     int      `json:"reports"`
	Verdict     string   `json:"verdict"`
	Risk        int      `json:"risk"`
	Signals     []Signal `json:"signals"`
	Explanation string   `json:"explanation"`
	Advice      string   `json:"advice"`
}

// Kazakhstan mobile codes (+7 7xx). Numbers move between operators
// (number portability), so the operator is deliberately not shown.
var kzMobile = map[string]bool{
	"700": true, "701": true, "702": true, "705": true, "706": true, "707": true,
	"708": true, "747": true, "771": true, "775": true, "776": true, "777": true, "778": true,
}

// A few country codes people in Kazakhstan often see; anything else is
// shown as "foreign number".
var countries = []struct{ code, iso, name string }{
	{"998", "UZ", "Узбекистан"}, {"996", "KG", "Кыргызстан"}, {"992", "TJ", "Таджикистан"},
	{"993", "TM", "Туркменистан"}, {"994", "AZ", "Азербайджан"}, {"995", "GE", "Грузия"},
	{"380", "UA", "Украина"}, {"375", "BY", "Беларусь"}, {"374", "AM", "Армения"},
	{"371", "LV", "Латвия"}, {"372", "EE", "Эстония"}, {"370", "LT", "Литва"},
	{"90", "TR", "Турция"}, {"86", "CN", "Китай"}, {"44", "GB", "Великобритания"},
	{"49", "DE", "Германия"}, {"48", "PL", "Польша"}, {"91", "IN", "Индия"},
	{"92", "PK", "Пакистан"}, {"62", "ID", "Индонезия"}, {"63", "PH", "Филиппины"},
	{"84", "VN", "Вьетнам"}, {"971", "AE", "ОАЭ"}, {"1", "US", "США / Канада"},
}

var countryName = map[string]string{"KZ": "Казахстан", "RU": "Россия"}

func init() {
	for _, c := range countries {
		countryName[c.iso] = c.name
	}
}

// Parse normalises a typed phone number. It accepts spaces, dashes, dots and
// brackets, a leading 8 for +7 and a leading 00 for +.
func Parse(raw string) (Number, error) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 40 {
		return Number{}, ErrInvalid
	}
	plus := strings.HasPrefix(s, "+")
	var d strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			d.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')' || r == '.' || (r == '+' && d.Len() == 0):
		default:
			return Number{}, ErrInvalid
		}
	}
	digits := d.String()
	if !plus && strings.HasPrefix(digits, "00") {
		plus, digits = true, digits[2:]
	}

	// Short service numbers (1414, 7111, 9999 …): what banks and services use.
	if !plus && len(digits) >= 3 && len(digits) <= 6 {
		return Number{E164: digits, Display: digits, Kind: KindShort}, nil
	}

	switch {
	case !plus && len(digits) == 11 && (digits[0] == '8' || digits[0] == '7'):
		digits = "7" + digits[1:]
	case !plus && len(digits) == 10 && (digits[0] == '7' || digits[0] == '6' || digits[0] == '9'):
		digits = "7" + digits
	case plus:
	default:
		return Number{}, ErrInvalid
	}
	if len(digits) < 8 || len(digits) > 15 {
		return Number{}, ErrInvalid
	}

	n := Number{E164: "+" + digits}
	if digits[0] == '7' {
		if len(digits) != 11 {
			return Number{}, ErrInvalid
		}
		code := digits[1:4]
		switch {
		case strings.HasPrefix(digits[1:], "800080"):
			n.Kind, n.Country = KindKZFree, "KZ"
		case kzMobile[code]:
			n.Kind, n.Country = KindKZMobile, "KZ"
		case code[0] == '7' || code[0] == '6':
			n.Kind, n.Country = KindKZCity, "KZ"
		case code[0] == '9':
			n.Kind, n.Country = KindRUMobile, "RU"
		default:
			n.Kind, n.Country = KindRU, "RU"
		}
		n.Display = "+7 " + code + " *** ** " + digits[9:]
		return n, nil
	}

	n.Kind = KindForeign
	for _, c := range countries {
		if strings.HasPrefix(digits, c.code) {
			n.Country = c.iso
			break
		}
	}
	n.Display = "+" + digits[:min(3, len(digits)-4)] + " *** " + digits[len(digits)-2:]
	return n, nil
}

// Hash is the storage key for a number: HMAC-SHA256 with a server-side
// secret ("pepper"). Without the pepper the hash cannot be reversed by
// trying all ~10^10 Kazakh numbers, so the table holds no phone numbers.
func Hash(pepper, e164 string) string {
	m := hmac.New(sha256.New, []byte(pepper))
	m.Write([]byte(e164))
	return hex.EncodeToString(m.Sum(nil))[:40]
}

// KindLabel is the human-readable kind of number.
func KindLabel(n Number) string {
	switch n.Kind {
	case KindKZMobile:
		return "Мобильный номер Казахстана"
	case KindKZCity:
		return "Городской номер Казахстана"
	case KindKZFree:
		return "Бесплатная линия Казахстана (8 800 080…)"
	case KindRUMobile:
		return "Мобильный номер России"
	case KindRU:
		return "Номер России"
	case KindShort:
		return "Короткий сервисный номер"
	}
	if name := countryName[n.Country]; name != "" {
		return "Иностранный номер: " + name
	}
	return "Иностранный номер"
}

// Evaluate combines the kind of number and the number of reports.
func Evaluate(n Number, reports int) Result {
	r := Result{Number: n, KindLabel: KindLabel(n), Reports: reports, Signals: []Signal{}}
	add := func(id, label string, w int) { r.Signals = append(r.Signals, Signal{id, label, w}) }

	switch n.Kind {
	case KindRUMobile, KindRU:
		add("ru_number", "Российский номер: банки, eGov и полиция Казахстана с таких не звонят", 35)
	case KindForeign:
		add("foreign_number", "Иностранный номер: казахстанские банки и госорганы с таких не звонят", 35)
	case KindShort:
		add("short_number", "Короткий номер — так пишут банки и сервисы, но имя отправителя можно подделать", 0)
	}
	if reports > 0 {
		w := 25 * reports
		if w > 75 {
			w = 75
		}
		add("reports", "Жалобы пользователей SaqBol: "+itoa(reports), w)
	}

	for _, s := range r.Signals {
		r.Risk += s.Weight
	}
	if r.Risk > 100 {
		r.Risk = 100
	}

	switch {
	case reports >= FraudReports:
		r.Verdict = VerdictFraud
		r.Explanation = "Жалоб на этот номер: " + itoa(reports) + ". С него уже пытались обмануть людей."
		r.Advice = "Не отвечайте, не перезванивайте и ничего не сообщайте. Заблокируйте номер."
	case reports > 0:
		r.Verdict = VerdictSuspicious
		r.Explanation = "На этот номер уже жаловались. Будьте осторожны."
		r.Advice = "Не называйте коды из SMS и данные карты. Если звонят «из банка» — положите трубку и позвоните в банк сами по номеру на карте."
	case n.Kind == KindRUMobile || n.Kind == KindRU || n.Kind == KindForeign:
		r.Verdict = VerdictSuspicious
		r.Explanation = "Жалоб пока нет, но номер не казахстанский. Мошенники часто звонят из-за рубежа и представляются банком или полицией."
		r.Advice = "Если звонящий говорит, что он из банка или госоргана Казахстана, — это почти наверняка обман. Положите трубку."
	default:
		r.Verdict = VerdictUnknown
		r.Explanation = "Жалоб на этот номер нет. Это не значит, что номер безопасный: мошенники часто меняют номера."
		r.Advice = "Банк никогда не просит код из SMS и не просит переводить деньги на «безопасный счёт». Сомневаетесь — позвоните в банк сами."
	}
	return r
}

func itoa(n int) string { return strconv.Itoa(n) }
