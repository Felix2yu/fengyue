package builtin

import "strings"

// sourceLabels 是中文索引站（airav、iqqtv）会写在番号前的来源名。
var sourceLabels = []string{"caribbeancom", "1pondo", "10musume", "pacopacomama"}

// splitSourceLabel 把「来源名 + 番号」拆成来源名与剥除来源名后的番号。
// 来源名可带一个前导下划线，与番号之间可直接相连或以 _ / - 分隔；
// 认不得的写法原样返回，来源名为空。
func splitSourceLabel(number string) (label, bare string) {
	candidate := strings.TrimPrefix(number, "_")
	folded := strings.ToLower(candidate)
	for _, item := range sourceLabels {
		if !strings.HasPrefix(folded, item) {
			continue
		}
		rest := candidate[len(item):]
		if strings.HasPrefix(rest, "_") || strings.HasPrefix(rest, "-") {
			rest = rest[1:]
		}
		if rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			return item, rest
		}
	}
	return "", number
}

// matchesSourceNumber 判定候选番号与入参是否同指一部。
// 入参带来源名时，候选须为同一来源名；入参不带来源名时不限定来源名。
// 番号本身沿用 numberMatch 的既有口径。
func matchesSourceNumber(found, query string) bool {
	foundLabel, foundNumber := splitSourceLabel(found)
	queryLabel, queryNumber := splitSourceLabel(query)
	if queryLabel != "" && foundLabel != queryLabel {
		return false
	}
	return numberMatch(foundNumber, queryNumber) == 2
}
