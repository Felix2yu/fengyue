package builtin

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	dateRE      = regexp.MustCompile(`(\d{4})\s*[-/.年]\s*(\d{1,2})\s*[-/.月]\s*(\d{1,2})`)
	compactDate = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})$`)
)

// Normalize 把适配器输出的字段收成上层聚合可直接消费的形态：
// 评分统一十分制、日期统一 YYYY-MM-DD、列表去重、单值字段去空。
func Normalize(fields map[string]any) map[string]any {
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		out[k] = v
	}

	if max := toFloat(out["score_max"]); max > 0 {
		if score := toFloat(out["score"]); score != 0 {
			out["score"] = score * 10 / max
		}
		delete(out, "score_max")
	}
	if v, ok := out["score"]; ok {
		if score := toFloat(v); score > 0 {
			out["score"] = score
		} else {
			delete(out, "score")
		}
	}
	if v, ok := out["release_date"]; ok {
		if date := normalizeDate(anyToString(v)); date != "" {
			out["release_date"] = date
		} else {
			delete(out, "release_date")
		}
	}
	for _, field := range []string{"actors", "tags", "fanart"} {
		if v, ok := out[field]; ok {
			list := uniqueStrings(toStrings(v))
			if len(list) == 0 {
				delete(out, field)
			} else {
				out[field] = list
			}
		}
	}
	if v, ok := out["director"]; ok {
		list := toStrings(v)
		if len(list) == 0 {
			delete(out, "director")
		} else {
			out["director"] = list[0]
		}
	}
	for _, field := range []string{"title", "studio", "publisher", "series", "plot", "poster_url", "thumb_url"} {
		if v, ok := out[field]; ok {
			s := anyToString(v)
			if s == "" {
				delete(out, field)
			} else {
				out[field] = s
			}
		}
	}
	return out
}

func normalizeDate(value string) string {
	if m := dateRE.FindStringSubmatch(value); len(m) == 4 {
		return padDate(m[1], m[2], m[3])
	}
	if m := compactDate.FindStringSubmatch(value); len(m) == 4 {
		return padDate(m[1], m[2], m[3])
	}
	return ""
}

func padDate(year, month, day string) string {
	_, errY := strconv.Atoi(year)
	mo, errM := strconv.Atoi(month)
	d, errD := strconv.Atoi(day)
	if errY != nil || errM != nil || errD != nil || mo < 1 || mo > 12 || d < 1 || d > 31 {
		return ""
	}
	return year + "-" + twoDigits(mo) + "-" + twoDigits(d)
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		s := strings.TrimSpace(strings.ReplaceAll(x, "点", ""))
		if i := strings.IndexAny(s, " \t/"); i >= 0 {
			s = s[:i]
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0
		}
		return f
	default:
		return 0
	}
}

func anyToString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(x, "\n", " "), "\t", " "))
	case []string:
		if len(x) > 0 {
			return anyToString(x[0])
		}
		return ""
	case []any:
		if len(x) > 0 {
			return anyToString(x[0])
		}
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func toStrings(v any) []string {
	switch x := v.(type) {
	case nil:
		return nil
	case []string:
		return x
	case string:
		if x == "" {
			return nil
		}
		return []string{x}
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			if s := anyToString(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		if s := anyToString(v); s != "" {
			return []string{s}
		}
		return nil
	}
}

func uniqueStrings(items []string) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}
