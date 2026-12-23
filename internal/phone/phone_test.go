package phone

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in, e164, kind, country, display string
	}{
		{"+7 701 555 44 33", "+77015554433", KindKZMobile, "KZ", "+7 701 *** ** 33"},
		{"8 (707) 123-45-67", "+77071234567", KindKZMobile, "KZ", "+7 707 *** ** 67"},
		{"87771234567", "+77771234567", KindKZMobile, "KZ", "+7 777 *** ** 67"},
		{"7011234567", "+77011234567", KindKZMobile, "KZ", "+7 701 *** ** 67"},
		{"+7 727 250 00 00", "+77272500000", KindKZCity, "KZ", "+7 727 *** ** 00"},
		{"8 800 080 30 30", "+78000803030", KindKZFree, "KZ", "+7 800 *** ** 30"},
		{"+7 916 123 45 67", "+79161234567", KindRUMobile, "RU", "+7 916 *** ** 67"},
		{"+7 495 123 45 67", "+74951234567", KindRU, "RU", "+7 495 *** ** 67"},
		{"+998 90 123 45 67", "+998901234567", KindForeign, "UZ", "+998 *** 67"},
		{"00 44 20 7946 0958", "+442079460958", KindForeign, "GB", "+442 *** 58"},
		{"1414", "1414", KindShort, "", "1414"},
	}
	for _, c := range cases {
		n, err := Parse(c.in)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if n.E164 != c.e164 || n.Kind != c.kind || n.Country != c.country || n.Display != c.display {
			t.Errorf("%q → %+v", c.in, n)
		}
	}
	for _, bad := range []string{"", "hello", "+7 701 555", "12", "8 701 555 44 33 99", "+7 (701) 555-44-3a"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q must be invalid", bad)
		}
	}
}

func TestEvaluate(t *testing.T) {
	kz, _ := Parse("+7 701 555 44 33")
	ru, _ := Parse("+7 916 123 45 67")

	if r := Evaluate(kz, 0); r.Verdict != VerdictUnknown || r.Risk != 0 {
		t.Errorf("clean KZ number: %+v", r)
	}
	if r := Evaluate(ru, 0); r.Verdict != VerdictSuspicious || r.Risk != 35 {
		t.Errorf("RU number: %+v", r)
	}
	if r := Evaluate(kz, 1); r.Verdict != VerdictSuspicious {
		t.Errorf("1 report: %+v", r)
	}
	if r := Evaluate(kz, FraudReports); r.Verdict != VerdictFraud || r.Risk != 75 {
		t.Errorf("%d reports: %+v", FraudReports, r)
	}
	if r := Evaluate(ru, 10); r.Risk != 100 {
		t.Errorf("risk must be capped at 100: %d", r.Risk)
	}
}

func TestHash(t *testing.T) {
	a, b := Hash("p1", "+77015554433"), Hash("p2", "+77015554433")
	if a == b || len(a) != 40 || a == Hash("p1", "+77015554434") {
		t.Fatalf("hash must depend on pepper and number: %s %s", a, b)
	}
}
