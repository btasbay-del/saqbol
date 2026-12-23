package lang

import "testing"

func TestDetect(t *testing.T) {
	cases := map[string]string{
		"What is the capital of Kazakhstan?":      EN,
		"Какой город является столицей?":          RU,
		"Қазақстанның астанасы қай қала?":         KK,
		"Абай қай жылы туған?":                    KK, // ң/ғ/і absent but "қ" present
		"Python 3.12":                             EN,
		"Кто написал «Қан мен тер»?":              RU, // quoted Kazakh title in a Russian question
		"«Қан мен тер» трилогиясының авторы кім?": KK,
	}
	for in, want := range cases {
		if got := Detect(in); got != want {
			t.Errorf("Detect(%q)=%s want %s", in, got, want)
		}
	}
}
