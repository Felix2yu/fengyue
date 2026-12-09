package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/gorilla/websocket"
)

func TestNormalize(t *testing.T) {
	fields := Normalize(map[string]any{
		"score":        4.5,
		"score_max":    5.0,
		"release_date": "2025/05/06",
		"actors":       []string{"演员A", "演员A", ""},
		"plot":         "  简单简介  ",
	})
	if got := toFloat(fields["score"]); got != 9 {
		t.Fatalf("评分应归一为 9，实际 %v", got)
	}
	if _, ok := fields["score_max"]; ok {
		t.Fatal("score_max 应被移除")
	}
	requireField(t, fields, "release_date", "2025-05-06")
	requireField(t, fields, "plot", "简单简介")
	requireCount(t, fields, "actors", 1)
}

func TestNumberHelpers(t *testing.T) {
	if got := selectNumberIndex([]string{"XYZ-999", "ABC-123"}, "ABC-123"); got != 1 {
		t.Fatalf("精确匹配应返回下标 1，实际 %d", got)
	}
	if got := selectNumberIndex([]string{"1ABC-123", "2ABC-123"}, "ABC-123"); got != -1 {
		t.Fatalf("两个同尾号候选应判未命中，实际 %d", got)
	}
	variants := numberVariants("123ABC-456")
	if len(variants) != 2 || variants[1] != "ABC-456" {
		t.Fatalf("番号变体错误: %v", variants)
	}
}

func TestNewClientRejectsTypedNilRenderer(t *testing.T) {
	var renderer Renderer = (*CDPRenderer)(nil)
	client := NewClient(http.DefaultClient, renderer, time.Second)
	if client.Renderer() != nil {
		t.Fatal("typed nil 渲染器应被归一为 nil")
	}
}

// CDP 渲染时覆盖的 UA 必须与直连一致，platform 也要跟着 UA 走，
// 否则浏览器侧会同时暴露「被改过的 userAgent」和「真实的 navigator.platform」。
func TestUAProfileMatchesUserAgent(t *testing.T) {
	tests := []struct {
		ua               string
		platform         string
		metadataPlatform string
		major            string
	}{
		{config.DefaultUserAgent, "Linux x86_64", "Linux", "131"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36", "Win32", "Windows", "124"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36", "MacIntel", "macOS", "130"},
		{"curl/8.0", "Linux x86_64", "Linux", ""},
	}
	for _, tc := range tests {
		platform, metadataPlatform, major := uaProfile(tc.ua)
		if platform != tc.platform || metadataPlatform != tc.metadataPlatform || major != tc.major {
			t.Fatalf("uaProfile(%q) = (%q,%q,%q), want (%q,%q,%q)",
				tc.ua, platform, metadataPlatform, major, tc.platform, tc.metadataPlatform, tc.major)
		}
	}
}

func TestUAMetadataFollowsMajorVersion(t *testing.T) {
	metadata := uaMetadata(config.DefaultUserAgent)
	if metadata == nil {
		t.Fatal("Chrome UA 应生成 UA-CH metadata")
	}
	if metadata["fullVersion"] != "131.0.0.0" {
		t.Fatalf("fullVersion = %v", metadata["fullVersion"])
	}
	brands, ok := metadata["brands"].([]map[string]string)
	if !ok || len(brands) != 3 {
		t.Fatalf("brands = %v", metadata["brands"])
	}
	if brands[1]["brand"] != "Chromium" || brands[1]["version"] != "131" {
		t.Fatalf("brands 版本应与 UA 一致，实际 %v", brands)
	}
	if got := uaMetadata("curl/8.0"); got != nil {
		t.Fatalf("无法解析版本时不应伪造 metadata，实际 %v", got)
	}
}

// 内置来源的 UA 必须来自热配置，清空时回落默认值而不是沿用旧值。
func TestClientUsesConfiguredUserAgent(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte("<html><body>ok</body></html>"))
	}))
	defer server.Close()

	client := NewClient(http.DefaultClient, nil, time.Second)
	client.SetUserAgent("custom-agent/1.0")
	if _, err := client.GetText(context.Background(), server.URL, nil, nil, false); err != nil {
		t.Fatal(err)
	}
	if got != "custom-agent/1.0" {
		t.Fatalf("UA = %q, want custom-agent/1.0", got)
	}

	client.SetUserAgent("  ")
	if _, err := client.GetText(context.Background(), server.URL, nil, nil, false); err != nil {
		t.Fatal(err)
	}
	if got != config.DefaultUserAgent {
		t.Fatalf("空 UA 应回落默认值，实际 %q", got)
	}
}

func TestIsBlocked(t *testing.T) {
	for _, body := range []string{
		"<html><body>Just a moment...</body></html>",
		`<form class="auth-view"><input type="password"></form>`,
	} {
		if !isBlocked(body) {
			t.Fatalf("应识别为拦截页: %s", body)
		}
	}
	if isBlocked("<html><body>普通详情页</body></html>") {
		t.Fatal("普通页面不应判为拦截")
	}
}

func TestNormalizeDebuggerURL(t *testing.T) {
	endpoint := "http://192.0.2.10:3000"
	got := normalizeDebuggerURL("ws://0.0.0.0:3000/devtools/page/ABC", endpoint)
	if want := "ws://192.0.2.10:3000/devtools/page/ABC"; got != want {
		t.Fatalf("容器内地址应重写为暴露地址，得到 %q", got)
	}
	direct := "ws://192.0.2.10:9222/devtools/page/ABC"
	if got := normalizeDebuggerURL(direct, endpoint); got != direct {
		t.Fatalf("合法地址不应被改写，得到 %q", got)
	}
}

func TestCDPRenderer(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/new" {
			wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"webSocketDebuggerUrl":%q}`, wsURL)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var request struct {
				ID     int    `json:"id"`
				Method string `json:"method"`
			}
			if json.Unmarshal(message, &request) != nil {
				continue
			}
			// 模拟页面级 target：浏览器域命令不可用。
			if request.Method == "Target.getTargets" {
				reply, _ := json.Marshal(map[string]any{
					"id": request.ID, "error": map[string]any{"message": "not found"},
				})
				_ = conn.WriteMessage(websocket.TextMessage, reply)
				continue
			}
			result := map[string]any{}
			if request.Method == "Runtime.evaluate" {
				value := "<html><body>rendered</body></html>"
				if strings.Contains(string(message), "readyState") {
					value = "complete"
				}
				result = map[string]any{"result": map[string]any{"value": value}}
			}
			reply, _ := json.Marshal(map[string]any{"id": request.ID, "result": result})
			if err := conn.WriteMessage(websocket.TextMessage, reply); err != nil {
				return
			}
		}
	}))
	defer server.Close()

	renderer, err := NewCDPRenderer(server.URL)
	if err != nil {
		t.Fatalf("创建 CDP 渲染器失败: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got, err := renderer.Render(ctx, "https://example.test/detail", map[string]string{"sid": "1"})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if got != "<html><body>rendered</body></html>" {
		t.Fatalf("渲染结果错误: %q", got)
	}
}
