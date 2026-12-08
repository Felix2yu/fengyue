// Package parsing 是纯函数：从路径或自由文本提取番号、类型与文件相位标记。
package parsing

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	alphaNumber = regexp.MustCompile(`(?i)\b([a-z]{2,10})[-_]?(\d{3,6})(?:\D|$)`)
	digitsPair  = regexp.MustCompile(`\b(\d{4,6})[-_](\d{2,5})\b`)
	definition  = regexp.MustCompile(`(?i)\b(2160p|4k|1080p|720p|480p)\b`)
	cdPattern   = regexp.MustCompile(`(?i)\b(?:cd|part)\s*(\d{1,2})\b`)
)

// FileInfo 是路径相位投影，不写回元数据。
type FileInfo struct {
	Number            string
	ContentType       string
	Definition        string
	Mosaic            string
	CD                string
	HasSubtitleInName bool
	HasSubtitle       bool
}

// ParseNumber 从自由文本提取番号。
func ParseNumber(text string) string {
	if m := alphaNumber.FindStringSubmatch(text); len(m) >= 3 {
		return strings.ToUpper(m[1] + "-" + m[2])
	}
	if m := digitsPair.FindStringSubmatch(text); len(m) >= 3 {
		return m[1] + "-" + m[2]
	}
	return ""
}

// looseNumber 允许字母数字与连字符/下划线的规范形态，用于兜住 FC2-PPV-123456 这类多段番号。
var looseNumber = regexp.MustCompile(`^[A-Z0-9]{2,20}(?:[-_][A-Z0-9]{1,10})*$`)

// NormalizeNumber 把用户输入收敛成入库番号；无法识别时返回空串。
// 建档、批量导入与刮削都走这里，避免「无效番号也建了档」。
func NormalizeNumber(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	upper := strings.ToUpper(text)
	if !looseNumber.MatchString(upper) {
		if n := ParseNumber(text); n != "" {
			return n
		}
		return ""
	}
	// 多段形态（FC2-PPV-123456）保留原样：ParseNumber 只会取到 PPV-123456，会把前缀截掉。
	// 但多段本身不构成番号依据 —— "NOT-A-NUMBER" 也是多段，必须同时含有数字才算。
	if strings.Count(upper, "-") > 1 && digitCount(upper) >= 3 {
		return upper
	}
	if n := ParseNumber(text); n != "" {
		return n
	}
	if digitCount(upper) >= 3 {
		return upper
	}
	return ""
}

func digitCount(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

// DetectContentType 按番号前缀与路径关键词判定类型。
// 可取 censored / uncensored / chinese / unknown；番号不可改，因此类型只在此刻落定。
func DetectContentType(number, path string) string {
	lower := strings.ToLower(number + " " + path)
	for _, kw := range []string{"国产", "chinese", "mdx", "91cm", "91cm-", "cz-", "heyzo"} {
		if strings.Contains(lower, kw) {
			if strings.Contains(lower, "heyzo") || strings.Contains(lower, "fc2") {
				return "uncensored"
			}
			return "chinese"
		}
	}
	if strings.Contains(lower, "uncensored") || strings.Contains(lower, "无码") || strings.Contains(lower, "fc2") {
		return "uncensored"
	}
	if strings.Contains(lower, "censored") || strings.Contains(lower, "有码") {
		return "censored"
	}
	return "unknown"
}

func detectMosaic(text string) string {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "crack"), strings.Contains(lower, "破解"):
		return "crack"
	case strings.Contains(lower, "leak"), strings.Contains(lower, "流出"):
		return "leak"
	case strings.Contains(lower, "uncensored"), strings.Contains(lower, "无码"):
		return "uncensored"
	case strings.Contains(lower, "censored"), strings.Contains(lower, "有码"):
		return "censored"
	default:
		return ""
	}
}

// ParsePath 解析完整路径；字幕检查只查看同目录内号相同（或主名相同）的字幕文件。
func ParsePath(path string, subtitleExts []string) FileInfo {
	base := filepath.Base(path)
	dirName := filepath.Base(filepath.Dir(path))
	number := ParseNumber(base)
	if number == "" {
		number = ParseNumber(dirName)
	}
	info := FileInfo{
		Number:            number,
		ContentType:       DetectContentType(number, path),
		Definition:        strings.ToLower(definition.FindString(path)),
		Mosaic:            detectMosaic(path),
		HasSubtitleInName: detectMosaic(base) != "" || containsSubtitleMark(base),
	}
	if m := cdPattern.FindStringSubmatch(base); len(m) >= 2 {
		info.CD = m[1]
	} else if m := cdPattern.FindStringSubmatch(dirName); len(m) >= 2 {
		info.CD = m[1]
	}
	info.HasSubtitle = info.HasSubtitleInName || hasExternalSubtitle(path, number, subtitleExts)
	return info
}

func containsSubtitleMark(name string) bool {
	lower := strings.ToLower(name)
	return strings.Contains(lower, "中字") || strings.Contains(lower, "chs") ||
		strings.Contains(lower, "subbed") || strings.Contains(lower, "sub ")
}

func hasExternalSubtitle(path, number string, exts []string) bool {
	dir := filepath.Dir(path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		ok := false
		for _, want := range exts {
			if ext == strings.ToLower(want) {
				ok = true
				break
			}
		}
		if !ok {
			continue
		}
		stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		if number != "" {
			if strings.EqualFold(ParseNumber(stem), number) {
				return true
			}
		} else if strings.EqualFold(stem, base) {
			return true
		}
	}
	return false
}

// SanitizeSegment 对齐 Windows 创建结果：段尾点与空格去掉，控制字符替换为空格。
func SanitizeSegment(segment string) string {
	segment = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, segment)
	segment = strings.TrimSpace(segment)
	segment = strings.TrimRight(segment, " .")
	if segment == "" {
		return "Unknown"
	}
	return segment
}
