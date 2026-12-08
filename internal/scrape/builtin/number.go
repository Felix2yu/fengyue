package builtin

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var leadingDigitsRE = regexp.MustCompile(`^\d+`)

// foldNumber 把番号折成比较键：NFKC、大写、只保留字母数字。
func foldNumber(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKC.String(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// withoutLeadingDigits 去掉番号开头的数字段，站点常把这一段写或不写。
func withoutLeadingDigits(s string) string {
	return leadingDigitsRE.ReplaceAllString(foldNumber(s), "")
}

// numberVariants 给出番号在站点上可能的检索词，原样在前、去重保序。
func numberVariants(number string) []string {
	out := []string{number}
	if m := leadingDigitsRE.FindString(number); m != "" && len(m) < len(number) {
		out = append(out, number[len(m):])
	}
	seen := make(map[string]bool, len(out))
	uniq := make([]string, 0, len(out))
	for _, v := range out {
		if v != "" && !seen[v] {
			seen[v] = true
			uniq = append(uniq, v)
		}
	}
	return uniq
}

// numberMatch 的返回值：2 精确，1 仅差开头数字段，0 不同。
func numberMatch(found, query string) int {
	f, q := foldNumber(found), foldNumber(query)
	if f != "" && f == q {
		return 2
	}
	lf, lq := withoutLeadingDigits(found), withoutLeadingDigits(query)
	if lf != "" && lf == lq {
		return 1
	}
	return 0
}

// selectNumberIndex 选出候选番号中与目标同一部的下标。
// 精确优先；仅差数字段的候选必须唯一才取，避免同尾号的两部作品被随便认领。
func selectNumberIndex(candidates []string, want string) int {
	exact := -1
	loose := make([]int, 0, len(candidates))
	for i, item := range candidates {
		switch numberMatch(item, want) {
		case 2:
			if exact < 0 {
				exact = i
			}
		case 1:
			loose = append(loose, i)
		}
	}
	if exact >= 0 {
		return exact
	}
	if len(loose) == 1 {
		return loose[0]
	}
	return -1
}
