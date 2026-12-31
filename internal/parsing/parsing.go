// Package parsing 是纯函数：从路径或自由文本提取番号、产地、类型与文件相位标记。
package parsing

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/Felix2yu/fengyue/internal/model"
)

var (
	alphaNumber = regexp.MustCompile(`(?i)\b([a-z]{2,10})[-_]?(\d{3,6})(?:\D|$)`)
	digitsPair  = regexp.MustCompile(`\b(\d{4,6})[-_](\d{2,5})\b`)
	definition  = regexp.MustCompile(`(?i)\b(2160p|4k|1080p|720p|480p)\b`)
	cdPattern   = regexp.MustCompile(`(?i)\b(?:cd|part)\s*(\d{1,2})\b`)
)

// FileInfo 是路径相位投影，不写回元数据。
// 国产与欧美片没有番号，改用标题与标题键识别；Region 决定后续走哪条刮削链路。
type FileInfo struct {
	Number            string
	Region            string
	TitleKey          string
	Title             string
	Actors            []string
	Tags              []string
	Site              string
	ReleaseDate       string
	Name              string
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

// cnBracketPattern 去掉名称里的括号备注片段（各语种括号混用）。
var cnBracketPattern = regexp.MustCompile(`[\[\(（【][^\]\)）】]*[\]\)）】]`)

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

// DetectContentType 按番号前缀与路径关键词判定有码/无码。
// 产地不在这里判定：chinese/western 已迁移为 region，content_type 只保留编码形态。
func DetectContentType(number, path string) string {
	lower := strings.ToLower(number + " " + path)
	if strings.Contains(lower, "uncensored") || strings.Contains(lower, "无码") ||
		strings.Contains(lower, "fc2") || strings.Contains(lower, "heyzo") {
		return "uncensored"
	}
	if strings.Contains(lower, "censored") || strings.Contains(lower, "有码") {
		return "censored"
	}
	return "unknown"
}

var (
	cnActorPattern = regexp.MustCompile(`【([^】]+)】`)
	// 欧美命名约定：site.YY.MM.DD.name（年份也可四位），与 namer 的识别口径一致。
	westernPattern = regexp.MustCompile(`(?i)^([a-z0-9][a-z0-9+&' ]*?)[.\-_ ](\d{2}|\d{4})[.\-_ ](\d{2})[.\-_ ](\d{2})[.\-_ ]+(.+)$`)
	// 片名之后的画质/编码标记属于噪声，不能进标题键。
	westernNoise = regexp.MustCompile(`(?i)[.\-_ ]+(?:2160p|4k|1080p|720p|480p|x264|x265|hevc|aac|hdtv|web[-.]?dl|bluray|mp4|mkv|avi|wmv|mov)\b.*$`)
	cnSeparators = regexp.MustCompile(`[\s._\-+&,，、|]+`)
	// 只剩标点的片段（如发布组常留的 @、#）没有标签价值。
	cnPunctOnly = regexp.MustCompile(`^[^\p{L}\p{N}]+$`)
)

// cnNoiseTokens 是整词命中的文件名噪声：画质、编码、音轨、语言字幕、封装与发布状态。
// 中文站点文件名爱把这些信息直接拼进名字，留着会污染标签与标题。
var cnNoiseTokens = map[string]bool{
	// 画质
	"8k": true, "4k": true, "2160p": true, "1440p": true, "1080p": true, "1080i": true,
	"720p": true, "576p": true, "540p": true, "480p": true, "360p": true,
	"hd": true, "fhd": true, "uhd": true, "qhd": true, "sd": true, "hq": true,
	"高清": true, "超清": true, "标清": true, "蓝光": true, "原盘": true,
	"bd": true, "bdrip": true, "webrip": true, "webdl": true, "web": true,
	"hdtv": true, "dvdrip": true, "remux": true,
	// 编码
	"x264": true, "x265": true, "h264": true, "h265": true, "hevc": true, "avc": true,
	"av1": true, "vp9": true, "10bit": true, "8bit": true, "hdr": true, "hdr10": true,
	"sdr": true, "60fps": true, "30fps": true, "24fps": true, "120fps": true, "60帧": true,
	// 音轨
	"aac": true, "ac3": true, "eac3": true, "dts": true, "flac": true, "mp3": true,
	"ddp": true, "truehd": true, "atmos": true,
	// 封装
	"mp4": true, "mkv": true, "avi": true, "wmv": true, "mov": true, "rmvb": true,
	"flv": true, "ts": true, "m2ts": true, "webm": true, "iso": true,
	// 语言与字幕
	"chs": true, "cht": true, "中字": true, "字幕": true, "中文字幕": true, "简中": true,
	"繁中": true, "简体": true, "繁体": true, "双语": true, "国语": true, "粤语": true,
	"日语": true, "英语": true, "无字幕": true, "外挂": true, "内嵌": true,
	"硬字幕": true, "软字幕": true, "sub": true, "subs": true, "subbed": true,
	// 内容与版本标记
	"无码": true, "有码": true, "无修正": true, "未修正": true, "破解": true, "流出": true,
	"censored": true, "uncensored": true, "leaked": true, "crack": true,
	"完整版": true, "未删减": true, "无删减": true, "加长版": true, "修复版": true,
	"重制版": true, "珍藏版": true, "高清版": true, "合集": true, "合集版": true,
	"全集": true, "完结": true, "首发": true, "独家": true, "更新": true, "连载": true,
	"新片": true, "热播": true, "原版": true, "正片": true,
	// 水印、域名与推广
	"无水印": true, "水印": true, "广告": true, "推广": true, "网盘": true, "下载": true,
	"在线": true, "观看": true, "试看": true, "预览": true, "vip": true,
	"www": true, "com": true, "net": true, "org": true, "xyz": true, "top": true,
	"info": true, "cc": true,
	// 常见发布组与站点
	"1024": true, "草榴": true, "sis001": true, "sehuatang": true, "hhd800": true,
	"thzu": true, "javbus": true, "jav321": true, "avmoo": true, "busfan": true,
	"18av": true, "91porn": true, "91cm": true, "91自拍": true, "第一会所": true,
	"色花堂": true,
}

// cnNoiseFragments 是包含即丢弃的片段：复合标记（无码破解、中文字幕）、站点水印与发布组。
// 新命名习惯常把多个标记拼成一个 token，整词表兜不住，需要片段匹配。
var cnNoiseFragments = []string{
	"hhd800", "sehuatang", "thzu", "t66y", "javbus", "avmoo", "busfan", "91porn",
	"sis001", "草榴", "第一会所", "色花堂",
	"无码", "有码", "破解", "流出", "无修正", "未修正",
	"中字", "字幕", "双语", "简繁", "高清", "超清", "蓝光", "完整版", "未删减", "无删减", "水印",
}

// isCNNoiseToken 判断国产文件名切出的片段是否属于噪声。
func isCNNoiseToken(token string) bool {
	lower := strings.ToLower(strings.TrimSpace(token))
	if lower == "" || cnPunctOnly.MatchString(lower) {
		return true
	}
	// 发布组常把分隔符或 @ 粘在词尾（hhd800.com@），去掉两侧标点后再比对。
	core := strings.TrimFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if core == "" {
		return true
	}
	if cnNoiseTokens[core] {
		return true
	}
	for _, fragment := range cnNoiseFragments {
		if strings.Contains(core, fragment) {
			return true
		}
	}
	return false
}

// MatchKeywords 用国产关键词表匹配文件名。命中关键词或任一别名时返回一条命中记录：
//   - Add 是归一后的目标写法；
//   - Remove 是应清掉的别名标签，避免「麻豆」和「麻豆传媒」同时挂在条目上。
//
// Kind 决定写回位置：tag 进标签体系，studio/actor 写条目的厂牌与演员字段。
func MatchKeywords(filename string, keywords []model.CNKeyword) []model.KeywordHit {
	lower := strings.ToLower(filename)
	hits := make([]model.KeywordHit, 0, 4)
	for _, kw := range keywords {
		if !kw.Enabled {
			continue
		}
		name := strings.TrimSpace(kw.Keyword)
		if name == "" {
			continue
		}
		matched := strings.Contains(lower, strings.ToLower(name))
		if !matched {
			for _, synonym := range kw.Synonyms {
				synonym = strings.TrimSpace(synonym)
				if synonym != "" && strings.Contains(lower, strings.ToLower(synonym)) {
					matched = true
					break
				}
			}
		}
		if !matched {
			continue
		}
		hit := model.KeywordHit{Kind: model.NormalizeKeywordKind(kw.Kind), Add: name}
		for _, synonym := range kw.Synonyms {
			synonym = strings.TrimSpace(synonym)
			if synonym != "" && !strings.EqualFold(synonym, name) {
				hit.Remove = appendTag(hit.Remove, synonym)
			}
		}
		hits = append(hits, hit)
	}
	return hits
}

// appendTag 忽略大小写去重后再追加。
func appendTag(list []string, value string) []string {
	for _, item := range list {
		if strings.EqualFold(item, value) {
			return list
		}
	}
	return append(list, value)
}

// NormalizeRegion 收敛产地取值；未知值回落日本。
func NormalizeRegion(region string) string {
	switch strings.ToLower(strings.TrimSpace(region)) {
	case model.RegionCN, "chinese":
		return model.RegionCN
	case model.RegionWestern:
		return model.RegionWestern
	default:
		return model.RegionJP
	}
}

// ValidRegion 判断产地取值是否合法，供建档接口拒绝拼写错误。
func ValidRegion(region string) bool {
	switch strings.ToLower(strings.TrimSpace(region)) {
	case model.RegionJP, model.RegionCN, model.RegionWestern:
		return true
	}
	return false
}

// ChineseInfo 是国产文件名解析结果：演员来自【】，关键词取括号外切词后的有效片段。
type ChineseInfo struct {
	Title    string
	Actors   []string
	Tags     []string
	TitleKey string
}

// ParseChineseName 从国产文件名提取演员、关键词与标题。
// 例：【张三】麻豆传媒.高清.mp4 → 演员 [张三]、标签 [麻豆传媒]、标题「麻豆传媒」。
func ParseChineseName(base string) ChineseInfo {
	base = strings.TrimSuffix(base, filepath.Ext(base))
	var actors []string
	for _, m := range cnActorPattern.FindAllStringSubmatch(base, -1) {
		for _, name := range cnSeparators.Split(m[1], -1) {
			name = strings.TrimSpace(name)
			if name != "" && !containsString(actors, name) {
				actors = append(actors, name)
			}
		}
	}
	rest := cnActorPattern.ReplaceAllString(base, " ")
	rest = cnBracketPattern.ReplaceAllString(rest, " ")
	tags := make([]string, 0, 6)
	for _, token := range cnSeparators.Split(rest, -1) {
		token = strings.TrimSpace(token)
		if token == "" || isCNNoiseToken(token) || containsString(actors, token) || containsString(tags, token) {
			continue
		}
		tags = append(tags, token)
	}
	// 标题取有效片段拼回：分辨率、中字等噪声已剔除，不再是原始文件名。
	title := strings.Join(tags, " ")
	if title == "" {
		title = strings.TrimSpace(cnSeparators.ReplaceAllString(rest, " "))
	}
	key := NormalizeKey(title)
	if key == "" {
		key = NormalizeKey(base)
	}
	return ChineseInfo{Title: title, Actors: actors, Tags: tags, TitleKey: "cn:" + key}
}

// WesternInfo 是欧美文件名解析结果：site + 日期 + 片名，标题键由三者拼成。
type WesternInfo struct {
	Site     string
	Date     string
	Name     string
	Title    string
	TitleKey string
}

// ParseWesternName 解析 site.YY.MM.DD.name 形态；不符时 ok=false。
func ParseWesternName(base string) (WesternInfo, bool) {
	return parseWesternName(strings.TrimSuffix(base, filepath.Ext(base)))
}

func parseWesternName(base string) (WesternInfo, bool) {
	m := westernPattern.FindStringSubmatch(strings.TrimSpace(base))
	if len(m) < 6 {
		return WesternInfo{}, false
	}
	site := strings.TrimSpace(cnSeparators.ReplaceAllString(m[1], " "))
	date := normalizeDate(m[2], m[3], m[4])
	if site == "" || date == "" {
		return WesternInfo{}, false
	}
	name := cnSeparators.ReplaceAllString(westernNoise.ReplaceAllString(m[5], ""), " ")
	name = strings.TrimSpace(name)
	if name == "" {
		return WesternInfo{}, false
	}
	title := name
	key := "western:" + NormalizeKey(site) + "|" + date + "|" + NormalizeKey(name)
	return WesternInfo{Site: site, Date: date, Name: name, Title: title, TitleKey: key}, true
}

func normalizeDate(year, month, day string) string {
	y, err := strconv.Atoi(year)
	if err != nil {
		return ""
	}
	if len(year) == 2 {
		if y < 50 {
			y += 2000
		} else {
			y += 1900
		}
	}
	m, err := strconv.Atoi(month)
	if err != nil || m < 1 || m > 12 {
		return ""
	}
	d, err := strconv.Atoi(day)
	if err != nil || d < 1 || d > 31 {
		return ""
	}
	return strconv.Itoa(y) + "-" + pad2(m) + "-" + pad2(d)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// NormalizeKey 把标题收敛成稳定键：只保留字母与数字，避免分隔符与大小写造成重复条目。
func NormalizeKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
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

// ParsePath 解析完整路径。region 来自媒体库建档时的选择，不再从文件名猜产地。
// 字幕检查只查看同目录内号相同（或主名相同）的字幕文件。
func ParsePath(path string, subtitleExts []string, region string) FileInfo {
	base := filepath.Base(path)
	dirName := filepath.Base(filepath.Dir(path))
	number := ParseNumber(base)
	if number == "" {
		number = ParseNumber(dirName)
	}
	region = NormalizeRegion(region)
	info := FileInfo{
		Number:            number,
		Region:            region,
		ContentType:       DetectContentType(number, path),
		Definition:        strings.ToLower(definition.FindString(path)),
		Mosaic:            detectMosaic(path),
		HasSubtitleInName: detectMosaic(base) != "" || containsSubtitleMark(base),
	}
	switch region {
	case model.RegionCN:
		cn := ParseChineseName(base)
		info.Title, info.Actors, info.Tags, info.TitleKey = cn.Title, cn.Actors, cn.Tags, cn.TitleKey
		// 国产片没有审查分级信息，按无码处理，避免片库筛选把它们归入「未知」。
		if info.ContentType == "unknown" {
			info.ContentType = "uncensored"
		}
	case model.RegionWestern:
		if w, ok := ParseWesternName(base); ok {
			info.Site, info.ReleaseDate, info.Name = w.Site, w.Date, w.Name
			info.Title, info.TitleKey = w.Title, w.TitleKey
		} else {
			stem := strings.TrimSuffix(base, filepath.Ext(base))
			info.Title = strings.TrimSpace(cnSeparators.ReplaceAllString(stem, " "))
			info.TitleKey = "western:" + NormalizeKey(stem)
		}
		if info.ContentType == "unknown" {
			info.ContentType = "uncensored"
		}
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
