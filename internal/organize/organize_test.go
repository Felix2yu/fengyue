package organize

import "testing"

func TestRenderOptionalAndMissing(t *testing.T) {
	fields := map[string]string{
		"number": "ABC-123", "title": "Test", "studio": "STUDIO",
		"cd": "", "ext": ".mkv", "sub": "中字",
	}
	got := Render("{studio}/{number}{cd?}{ext}[ - {sub?}]", fields)
	want := "STUDIO/ABC-123.mkv - 中字"
	if got != want {
		t.Fatalf("render = %q, want %q", got, want)
	}
	delete(fields, "studio")
	got = Render("{studio}/{number}{ext}", fields)
	if got != "Unknown/ABC-123.mkv" {
		t.Fatalf("missing placeholder = %q", got)
	}
}

// 前端路径模板预览用同一套语义（web/src/components/PathTemplates.tsx 的 renderTemplate）。
// 这里锁住两边共用的示例字段与默认模板，避免预览显示的路径与真实落盘不一致。
func TestRenderMatchesTemplatePreview(t *testing.T) {
	fields := map[string]string{
		"number": "ABC-123", "studio": "Prestige", "title": "标题示例",
		"actor": "演员名", "year": "2024", "content_type": "censored",
		"definition": "1080p", "mosaic": "有码", "cd": "cd1", "sub": "中字", "ext": ".mp4",
	}
	cases := []struct{ tpl, want string }{
		{"{studio}/{number}/{number}{cd?}{ext}", "Prestige/ABC-123/ABC-123cd1.mp4"},
		{"{studio}/{number}/{number}.nfo", "Prestige/ABC-123/ABC-123.nfo"},
		{"{studio}/{number}/poster.jpg", "Prestige/ABC-123/poster.jpg"},
		{"{studio}/{number}/fanart.jpg", "Prestige/ABC-123/fanart.jpg"},
		{"{studio}/{number}/thumb.jpg", "Prestige/ABC-123/thumb.jpg"},
		// 可选组：组内变量全空时整段省略，且分隔符一起消失。
		{"{studio}/{number}[ - {sub?}]{ext}", "Prestige/ABC-123 - 中字.mp4"},
	}
	for _, c := range cases {
		if got := Render(c.tpl, fields); got != c.want {
			t.Errorf("Render(%q) = %q, want %q", c.tpl, got, c.want)
		}
	}

	// 预览里的「按缺字段预览」：清空可选来源后，非可选变量退化为 Unknown。
	sparse := map[string]string{"number": "ABC-123", "ext": ".mp4"}
	if got := Render("{studio}/{number}/{number}{cd?}{ext}", sparse); got != "Unknown/ABC-123/ABC-123.mp4" {
		t.Errorf("缺字段 = %q", got)
	}
	if got := Render("{studio}/{number}[ - {sub?}]{ext}", sparse); got != "Unknown/ABC-123.mp4" {
		t.Errorf("缺字段可选组 = %q", got)
	}
	// 组内没有变量时按字面保留，前端预览同此行为。
	if got := Render("a/[b]/c", sparse); got != "a/b/c" {
		t.Errorf("字面可选组 = %q", got)
	}
}

func TestEnsureInside(t *testing.T) {
	root := "/media/library"
	if err := ensureInside(root, "/media/library/ABC/abc.mkv"); err != nil {
		t.Fatal(err)
	}
	if err := ensureInside(root, "/media/other/abc.mkv"); err == nil {
		t.Fatal("escaping path accepted")
	}
}
