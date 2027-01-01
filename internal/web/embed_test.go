package web

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// 样式表按内容 hash 命名，当前文件名只写在 index.html 里。SvelteKit 把产物放在 _app/immutable/ 下。
var cssAsset = regexp.MustCompile(`/_app/immutable/assets/[^"']+\.css`)

func TestFSMatchesHasBuild(t *testing.T) {
	built := HasBuild()
	sub, err := FS()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	err = fs.WalkDir(sub, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "index.html" {
			found = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found != built {
		t.Fatalf("HasBuild()=%t but index.html found=%t", built, found)
	}
	if !built {
		return
	}
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil || len(data) == 0 {
		t.Fatalf("index.html unreadable: %v", err)
	}
}

// TestDistServesTheBuiltFrontend 断言内嵌产物确实是 SvelteKit 构建：
// 入口 HTML、样式表、_app/immutable 资产目录与首屏主题引导的先后顺序。
func TestDistServesTheBuiltFrontend(t *testing.T) {
	if !HasBuild() {
		t.Skip("未构建前端产物（PLACEHOLDER 阶段），跳过内嵌测试")
	}
	sub, err := FS()
	if err != nil {
		t.Fatal(err)
	}
	page, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		t.Fatalf("index.html: %v", err)
	}
	if len(page) == 0 {
		t.Fatal("embedded index.html is empty")
	}
	html := string(page)

	// 服务器把整个 FS 直接交给 http.FileServer，缺资产目录只会在浏览器里暴露。
	entries, err := fs.ReadDir(sub, "_app/immutable/assets")
	if err != nil {
		t.Fatalf("_app/immutable/assets: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("no embedded assets")
	}

	// 样式表路径写在 index.html 里，读得出来才算真的内嵌了 CSS。
	name := cssAsset.FindString(html)
	if name == "" {
		t.Fatal("index.html names no stylesheet")
	}
	if _, err := fs.ReadFile(sub, strings.TrimPrefix(name, "/")); err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	// Kit 3 的引导是普通 <script> + 动态 import()，不再出现 type="module"；
	// 模块预加载链接与运行时引导都以这个前缀开头，它就是「bundle 已挂上」的标记。
	bundle := strings.Index(html, "/_app/immutable/entry/")
	if bundle < 0 {
		t.Fatal("index.html loads no bundle")
	}
	// 首屏主题由内联脚本决定，必须排在 bundle 之前，否则浅色访客会先看到暗色再翻回来。
	booted := strings.Index(html, "fengyue-theme")
	if booted < 0 {
		t.Fatal("index.html decides no theme of its own, so the theme arrives a repaint late")
	}
	if booted > bundle {
		t.Fatalf("the theme bootstrap sits after the bundle (%d > %d)", booted, bundle)
	}
}

// TestPwaShellShipsWithItsManifestAndSw 是浏览器只会在「安装」时才做的检查：
// manifest 缺了装不上主屏幕，sw 缺了离线与自动更新整个失效。
func TestPwaShellShipsWithItsManifestAndSw(t *testing.T) {
	if !HasBuild() {
		t.Skip("未构建前端产物（PLACEHOLDER 阶段），跳过内嵌测试")
	}
	sub, err := FS()
	if err != nil {
		t.Fatal(err)
	}

	page, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "/brand/site.webmanifest") {
		t.Fatal("index.html never links the manifest, so no browser will install")
	}

	raw, err := fs.ReadFile(sub, "brand/site.webmanifest")
	if err != nil {
		t.Fatalf("site.webmanifest: %v", err)
	}
	var m struct {
		Name     string `json:"name"`
		StartURL string `json:"start_url"`
		Display  string `json:"display"`
		Icons    []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("site.webmanifest is not JSON: %v", err)
	}
	if m.Name == "" || m.StartURL != "/" || m.Display != "standalone" {
		t.Fatalf("manifest looks wrong: %+v", m)
	}
	if len(m.Icons) == 0 {
		t.Fatal("no icons in the manifest")
	}
	for _, icon := range m.Icons {
		if _, err := fs.Stat(sub, strings.TrimPrefix(icon.Src, "/")); err != nil {
			t.Errorf("manifest points at %s: %v", icon.Src, err)
		}
	}

	sw, err := fs.ReadFile(sub, "sw.js")
	if err != nil {
		t.Fatalf("sw.js: %v", err)
	}
	// adapter-static 产出的 index.html 不在 client 产物目录里，靠 additionalManifestEntries
	// 补进预缓存；漏了这一步 SW 顶层的 createHandlerBoundToURL 会抛 non-precached-url。
	if !strings.Contains(string(sw), "index.html") {
		t.Fatal("sw.js does not precache index.html, so offline navigation cannot work")
	}
}
