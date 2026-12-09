package parsing

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
)

func TestParseNumber(t *testing.T) {
	cases := map[string]string{
		"/media/ABC-123/ABC-123.mkv":       "ABC-123",
		"DEF456.mp4":                       "DEF-456",
		"release 12345-678 [1080p].mkv":    "12345-678",
		"no-number-here.mkv":               "",
		"/data/GH789/gh789-C cracking.mkv": "GH-789",
	}
	for input, want := range cases {
		if got := ParseNumber(input); got != want {
			t.Errorf("ParseNumber(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestNormalizeNumber(t *testing.T) {
	cases := map[string]string{
		"  abp-123  ":      "ABP-123",
		"ABC123":           "ABC-123",
		"FC2-PPV-123456":   "FC2-PPV-123456",
		"123456":           "123456",
		"":                 "",
		"   ":              "",
		"not-a-number":     "",
		"hello-world-foo":  "",
		"abc":              "",
		"a":                "",
		"no-number-here!!": "",
	}
	for input, want := range cases {
		if got := NormalizeNumber(input); got != want {
			t.Errorf("NormalizeNumber(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDetectContentTypeAndMosaic(t *testing.T) {
	if got := DetectContentType("ABC-123", "/视频/国产/ABC-123.mp4"); got != "unknown" {
		t.Errorf("content type = %s", got)
	}
	if got := DetectContentType("FC2-12345", ""); got != "uncensored" {
		t.Errorf("content type = %s", got)
	}
	if got := DetectContentType("ABC-123", ""); got != "unknown" {
		t.Errorf("content type = %s", got)
	}
	if got := detectMosaic("ABC-123 [无码][破解].mkv"); got != "crack" {
		t.Errorf("mosaic = %s", got)
	}
	if got := detectMosaic("ABC-123 [流出].mkv"); got != "leak" {
		t.Errorf("mosaic = %s", got)
	}
}

func TestRegionHelpers(t *testing.T) {
	if got := NormalizeRegion("CN"); got != "cn" {
		t.Fatalf("NormalizeRegion = %q", got)
	}
	if got := NormalizeRegion("欧美"); got != "jp" {
		t.Fatalf("未知取值应回落日本: %q", got)
	}
	if got := NormalizeRegion(""); got != "jp" {
		t.Fatalf("空值应回落日本: %q", got)
	}
	for _, region := range []string{"jp", "cn", "western"} {
		if !ValidRegion(region) {
			t.Fatalf("%s 应合法", region)
		}
	}
	if ValidRegion("chinese") {
		t.Fatal("chinese 不是合法产地")
	}
}

func TestParseChineseName(t *testing.T) {
	info := ParseChineseName("【张三】【李四】麻豆传媒.高清.完整版.mp4")
	if len(info.Actors) != 2 || info.Actors[0] != "张三" || info.Actors[1] != "李四" {
		t.Fatalf("actors = %v", info.Actors)
	}
	if info.Title != "麻豆传媒" {
		t.Fatalf("title = %q", info.Title)
	}
	if len(info.Tags) != 1 || info.Tags[0] != "麻豆传媒" {
		t.Fatalf("tags = %v", info.Tags)
	}
	if info.TitleKey != "cn:麻豆传媒" {
		t.Fatalf("title key = %q", info.TitleKey)
	}
}

func TestParseChineseNameNoise(t *testing.T) {
	cases := []struct {
		name   string
		actors []string
		tags   []string
	}{
		// 复合标记：无码破解、中文字幕、60FPS 必须整体丢弃。
		{
			name:   "【王五】糖心传媒.无码破解.中文字幕.1080P.60FPS.mp4",
			actors: []string{"王五"},
			tags:   []string{"糖心传媒"},
		},
		// 站点水印与域名残留（含 @ 粘连）。
		{
			name:   "hhd800.com@【李四】星空传媒.无水印.4K.mp4",
			actors: []string{"李四"},
			tags:   []string{"星空传媒"},
		},
		// 只剩标点的片段不该成为标签。
		{
			name:   "【张三】麻豆传媒.@@@.mp4",
			actors: []string{"张三"},
			tags:   []string{"麻豆传媒"},
		},
		// 新词：蓝光原盘、国粤双语、简繁中字。
		{
			name:   "【赵六】果冻传媒.蓝光原盘.国粤双语.简繁中字.mp4",
			actors: []string{"赵六"},
			tags:   []string{"果冻传媒"},
		},
	}
	for _, tc := range cases {
		info := ParseChineseName(tc.name)
		if len(info.Actors) != len(tc.actors) || (len(tc.actors) > 0 && info.Actors[0] != tc.actors[0]) {
			t.Errorf("%s: actors = %v", tc.name, info.Actors)
		}
		if len(info.Tags) != len(tc.tags) {
			t.Errorf("%s: tags = %v", tc.name, info.Tags)
			continue
		}
		for i := range tc.tags {
			if info.Tags[i] != tc.tags[i] {
				t.Errorf("%s: tags = %v", tc.name, info.Tags)
				break
			}
		}
	}
}

func TestMatchKeywords(t *testing.T) {
	keywords := []model.CNKeyword{
		{Keyword: "麻豆传媒", Kind: model.KeywordKindTag, Synonyms: model.StringList{"麻豆", "MD"}, Enabled: true},
		{Keyword: "糖心", Synonyms: model.StringList{"糖心传媒"}, Enabled: false},
		{Keyword: "星空传媒", Kind: model.KeywordKindStudio, Enabled: true},
		{Keyword: "三上悠亚", Kind: model.KeywordKindActor, Enabled: true},
		{Keyword: "无类型", Enabled: true},
	}
	hits := MatchKeywords("【张三】麻豆.MD-0123.1080P.mp4", keywords)
	if len(hits) != 1 || hits[0].Add != "麻豆传媒" || hits[0].Kind != model.KeywordKindTag {
		t.Fatalf("hits = %+v", hits)
	}
	if len(hits[0].Remove) != 2 || hits[0].Remove[0] != "麻豆" || hits[0].Remove[1] != "MD" {
		t.Fatalf("remove = %v", hits[0].Remove)
	}
	// 停用条目与未命中的条目都不参与。
	if hits := MatchKeywords("无关文件名.mp4", keywords); len(hits) != 0 {
		t.Fatalf("未命中 = %+v", hits)
	}
	// kind 缺省按标签处理，厂牌与演员关键词各自带出 kind。
	studio := MatchKeywords("星空传媒-001.mp4", keywords)
	if len(studio) != 1 || studio[0].Kind != model.KeywordKindStudio {
		t.Fatalf("厂牌命中 = %+v", studio)
	}
	actor := MatchKeywords("三上悠亚-001.mp4", keywords)
	if len(actor) != 1 || actor[0].Kind != model.KeywordKindActor {
		t.Fatalf("演员命中 = %+v", actor)
	}
	plain := MatchKeywords("无类型-001.mp4", keywords)
	if len(plain) != 1 || plain[0].Kind != model.KeywordKindTag {
		t.Fatalf("缺省类型 = %+v", plain)
	}
}

func TestParseWesternName(t *testing.T) {
	info, ok := ParseWesternName("Blacked.24.01.30.Some.Name.1080p.mp4")
	if !ok {
		t.Fatal("应识别 site.YY.MM.DD.name 形态")
	}
	if info.Site != "Blacked" || info.Date != "2024-01-30" || info.Name != "Some Name" {
		t.Fatalf("info = %+v", info)
	}
	if info.TitleKey != "western:blacked|2024-01-30|somename" {
		t.Fatalf("title key = %q", info.TitleKey)
	}
	// 年份四位、分隔符为短横线也要能识别。
	if _, ok := ParseWesternName("Vixen-2023-12-05-Test-Scene.mp4"); !ok {
		t.Fatal("四位年份形态未识别")
	}
	if _, ok := ParseWesternName("ABC-123.mp4"); ok {
		t.Fatal("普通番号不应被当成欧美命名")
	}
}

func TestParsePathByRegion(t *testing.T) {
	dir := t.TempDir()
	cnPath := filepath.Join(dir, "【张三】麻豆传媒.mp4")
	if err := os.WriteFile(cnPath, []byte("v"), 0o644); err != nil {
		t.Fatal(err)
	}
	cn := ParsePath(cnPath, nil, "cn")
	if cn.Region != "cn" || cn.TitleKey == "" || cn.Number != "" {
		t.Fatalf("国产解析 = %+v", cn)
	}
	if cn.ContentType != "uncensored" {
		t.Fatalf("国产内容类型 = %s", cn.ContentType)
	}
	// 同一文件放进日本库时不再按文件名猜产地，也不产出国产标题键。
	jp := ParsePath(cnPath, nil, "jp")
	if jp.Region != "jp" || jp.TitleKey != "" || len(jp.Actors) != 0 {
		t.Fatalf("日本库解析 = %+v", jp)
	}
	western := ParsePath(filepath.Join(dir, "Blacked.24.01.30.Some.Name.mp4"), nil, "western")
	if western.Region != "western" || western.Site != "Blacked" || western.ReleaseDate != "2024-01-30" {
		t.Fatalf("欧美解析 = %+v", western)
	}
}

func TestParsePathWithExternalSubtitle(t *testing.T) {
	dir := t.TempDir()
	video := filepath.Join(dir, "ABC-123 [1080p][无码].mkv")
	sub := filepath.Join(dir, "ABC-123.chs.srt")
	if err := os.WriteFile(video, []byte("v"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sub, []byte("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	info := ParsePath(video, []string{".srt", ".ass"}, "jp")
	if info.Number != "ABC-123" {
		t.Fatalf("number = %s", info.Number)
	}
	if info.Definition != "1080p" {
		t.Fatalf("definition = %s", info.Definition)
	}
	if info.Mosaic != "uncensored" {
		t.Fatalf("mosaic = %s", info.Mosaic)
	}
	if !info.HasSubtitle {
		t.Fatal("external subtitle not detected")
	}
}

func TestSanitizeSegment(t *testing.T) {
	if got := SanitizeSegment("  title. "); got != "title" {
		t.Errorf("sanitize = %q", got)
	}
	if got := SanitizeSegment("   "); got != "Unknown" {
		t.Errorf("sanitize = %q", got)
	}
}
