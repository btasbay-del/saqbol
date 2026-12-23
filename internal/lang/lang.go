// Package lang holds the languages studied in the project and a tiny
// script-based detector (enough to route EN / RU / KK user questions).
package lang

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	EN = "en"
	RU = "ru"
	KK = "kk"
)

var names = map[string]string{EN: "English", RU: "Russian", KK: "Kazakh"}

// Supported reports whether code is one of the studied languages.
func Supported(code string) bool { _, ok := names[code]; return ok }

// Name returns the English name used inside prompts ("Respond in Kazakh").
func Name(code string) string {
	if n, ok := names[code]; ok {
		return n
	}
	return "English"
}

// kazakhOnly are Cyrillic letters used in Kazakh but not in Russian.
var kazakhOnly = map[rune]bool{
	'ә': true, 'ғ': true, 'қ': true, 'ң': true, 'ө': true, 'ұ': true, 'ү': true, 'һ': true, 'і': true,
	'Ә': true, 'Ғ': true, 'Қ': true, 'Ң': true, 'Ө': true, 'Ұ': true, 'Ү': true, 'Һ': true, 'І': true,
}

// quoted matches «…», "…" and “…” spans. Titles are often quoted in the
// original language ("Кто написал «Қан мен тер»?" is a Russian question).
var quoted = regexp.MustCompile(`«[^»]*»|"[^"]*"|“[^”]*”`)

// Detect guesses EN / RU / KK from the script, ignoring quoted spans.
// Any Kazakh-specific letter ⇒ kk; otherwise mostly Cyrillic ⇒ ru; else en.
func Detect(s string) string {
	if stripped := quoted.ReplaceAllString(s, " "); strings.TrimSpace(stripped) != "" {
		s = stripped
	}
	var cyr, lat int
	for _, r := range s {
		if kazakhOnly[r] {
			return KK
		}
		switch {
		case unicode.Is(unicode.Cyrillic, r):
			cyr++
		case unicode.Is(unicode.Latin, r):
			lat++
		}
	}
	if cyr > lat {
		return RU
	}
	return EN
}
