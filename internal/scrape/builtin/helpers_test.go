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
	endpoint := "http://192.168.0.100:3210"
	got := normalizeDebuggerURL("ws://0.0.0.0:3000/devtools/page/ABC", endpoint)
	if want := "ws://192.168.0.100:3210/devtools/page/ABC"; got != want {
		t.Fatalf("容器内地址应重写为暴露地址，得到 %q", got)
	}
	direct := "ws://192.168.0.100:3211/devtools/page/ABC"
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
