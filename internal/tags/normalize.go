// Package tags 提供标签的确定性归一化：同一语义在不同来源、不同写法下收敛到同一比较键。
package tags

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// separators 把常见的分隔符与连接符统一成空格，避免 big-tits / big_tits / big tits 分成三个别名。
var separators = strings.NewReplacer(
	"_", " ", "-", " ", "–", " ", "—", " ", "・", " ", "·", " ",
	"/", " ", "\\", " ", "、", " ", "，", " ", ",", " ", "。", " ",
	"|", " ", "~", " ", "〜", " ",
)

// Normalize 返回用于别名查重的比较键：全半角、大小写、分隔符、标点与简单复数差异都被抹平。
func Normalize(raw string) string {
	s := Display(raw)
	if s == "" {
		return ""
	}
	s = strings.ToLower(s)
	s = separators.Replace(s)
	s = strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	return singular(s)
}

// Display 返回落库与展示用的形态：只做兼容性与空白归一，保留原始大小写。
func Display(raw string) string {
	s := norm.NFKC.String(raw)
	s = strings.TrimSpace(s)
	return strings.Join(strings.Fields(s), " ")
}

// Lang 粗略判断标签原文语言，仅用于别名溯源，不参与匹配。
func Lang(raw string) string {
	var han, kana, latin bool
	for _, r := range raw {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			kana = true
		case unicode.Is(unicode.Han, r):
			han = true
		case r < unicode.MaxASCII && unicode.IsLetter(r):
			latin = true
		}
	}
	switch {
	case kana:
		return "ja"
	case han:
		return "zh"
	case latin:
		return "en"
	default:
		return "unknown"
	}
}

// singular 只抹平最常见的英文复数后缀，避免 big tits / big tit 落成两个别名。
func singular(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return s
	}
	last := fields[len(fields)-1]
	switch {
	case len(last) > 4 && strings.HasSuffix(last, "ies"):
		last = last[:len(last)-3] + "y"
	case len(last) > 4 && strings.HasSuffix(last, "es") &&
		(strings.HasSuffix(last, "ses") || strings.HasSuffix(last, "xes") ||
			strings.HasSuffix(last, "zes") || strings.HasSuffix(last, "ches") || strings.HasSuffix(last, "shes")):
		last = last[:len(last)-2]
	case len(last) > 3 && strings.HasSuffix(last, "s") && !strings.HasSuffix(last, "ss"):
		last = last[:len(last)-1]
	}
	fields[len(fields)-1] = last
	return strings.Join(fields, " ")
}
