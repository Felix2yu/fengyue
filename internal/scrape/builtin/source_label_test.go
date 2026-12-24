package builtin

import "testing"

func TestSplitSourceLabel(t *testing.T) {
	cases := []struct {
		value string
		label string
		bare  string
	}{
		{"caribbeancom_051318-665", "caribbeancom", "051318-665"},
		{"caribbeancom051318-665", "caribbeancom", "051318-665"},
		{"caribbeancom-121723-001", "caribbeancom", "121723-001"},
		{"_1pondo_050815_076", "1pondo", "050815_076"},
		{"1pondo_050815_076", "1pondo", "050815_076"},
		{"10musume_061126_01", "10musume", "061126_01"},
		{"PACOPACOMAMA_062320_320", "pacopacomama", "062320_320"},
		{"HEYZO-3607", "", "HEYZO-3607"},
		{"111026_001", "", "111026_001"},
		{"1pondo_", "", "1pondo_"},
		{"caribbeancom", "", "caribbeancom"},
		{"caribbeancom-abc", "", "caribbeancom-abc"},
	}
	for _, tc := range cases {
		label, bare := splitSourceLabel(tc.value)
		if label != tc.label || bare != tc.bare {
			t.Errorf("splitSourceLabel(%q) = (%q, %q), want (%q, %q)", tc.value, label, bare, tc.label, tc.bare)
		}
	}
}

func TestMatchesSourceNumber(t *testing.T) {
	cases := []struct {
		found string
		query string
		want  bool
	}{
		{"caribbeancom121723-001", "121723-001", true},
		{"caribbeancom_121723-001", "caribbeancom121723-001", true},
		{"_1pondo_050815_076", "050815_076", true},
		{"1pondo_050815_076", "_1pondo_050815_076", true},
		{"10musume_061126_01", "10musume_061126_01", true},
		{"pacopacomama_062320_320", "062320_320", true},
		{"HEYZO-3607", "HEYZO-3607", true},
		{"SSIS-497", "SSIS-497", true},
		{"caribbeancom121723-001", "1pondo_121723-001", false},
		{"10musume_061126_01", "pacopacomama_061126_01", false},
		// 项目既有口径：foldNumber 不看 _ 与 - 的区别。
		{"caribbeancom121723-001", "121723_001", true},
		{"111026_001", "111026-001", true},
		// 入参带来源名时候选必须同来源名。
		{"121723-001", "caribbeancom121723-001", false},
	}
	for _, tc := range cases {
		if got := matchesSourceNumber(tc.found, tc.query); got != tc.want {
			t.Errorf("matchesSourceNumber(%q, %q) = %v, want %v", tc.found, tc.query, got, tc.want)
		}
	}
}
