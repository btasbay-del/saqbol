package detector

import "regexp"

// Personal data is masked BEFORE the text is sent to the AI model or stored.
// URLs are kept on purpose: the link is usually the strongest fraud signal.
var maskRules = []struct {
	re   *regexp.Regexp
	repl string
}{
	// e-mail
	{regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.]+`), "[EMAIL]"},
	// bank card: 13–19 digits, optionally grouped by spaces/dashes
	{regexp.MustCompile(`\b(?:\d[ -]?){12,18}\d\b`), "[CARD]"},
	// Kazakhstan IIN: exactly 12 digits
	{regexp.MustCompile(`\b\d{12}\b`), "[IIN]"},
	// phone: +7 / 8 followed by 10 digits with optional separators
	{regexp.MustCompile(`(?:\+7|\b8)[\s(-]*\d{3}[\s)-]*\d{3}[\s-]*\d{2}[\s-]*\d{2}\b`), "[PHONE]"},
}

// Mask replaces e-mails, card numbers, IINs and phone numbers with
// placeholders and reports how many items were masked.
func Mask(s string) (string, int) {
	n := 0
	for _, r := range maskRules {
		s = r.re.ReplaceAllStringFunc(s, func(string) string {
			n++
			return r.repl
		})
	}
	return s, n
}
