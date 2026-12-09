package tags

import "testing"

func TestNormalize(t *testing.T) {
	cases := []struct{ in, want string }{
		{" Big Tits ", "big tit"},
		{"big-tits", "big tit"},
		{"Big_Tits", "big tit"},
		{"Ｂｉｇ　Ｔｉｔｓ", "big tit"},
		{"巨乳", "巨乳"},
		{"中出し", "中出し"},
		{"4K", "4k"},
		{"  ", ""},
	}
	for _, tc := range cases {
		if got := Normalize(tc.in); got != tc.want {
			t.Errorf("Normalize(%q) = %q, 期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestDisplayKeepsCase(t *testing.T) {
	if got := Display("  Ｂｉｇ   Tits "); got != "Big Tits" {
		t.Fatalf("Display = %q", got)
	}
}

func TestLang(t *testing.T) {
	cases := map[string]string{
		"巨乳":       "zh",
		"中出し":      "ja",
		"Big Tits": "en",
		"":         "unknown",
	}
	for in, want := range cases {
		if got := Lang(in); got != want {
			t.Errorf("Lang(%q) = %q, 期望 %q", in, got, want)
		}
	}
}
