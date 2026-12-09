package builtin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/gorilla/websocket"
)

// /json/version 返回的是浏览器真实 UA；headless-shell 的 HeadlessChrome 必须清洗掉。
func TestBrowserUserAgentReadsVersionAndStripsHeadless(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/version" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"User-Agent": "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/140.0.7339.80 Safari/537.36",
		})
	}))
	defer server.Close()

	renderer, err := NewCDPRenderer(server.URL)
	if err != nil || renderer == nil {
		t.Fatalf("创建渲染器失败: err=%v", err)
	}
	ua, err := renderer.BrowserUserAgent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ua, "HeadlessChrome") {
		t.Fatalf("HeadlessChrome 未清洗: %s", ua)
	}
	if !strings.Contains(ua, "Chrome/140.0.7339.80") {
		t.Fatalf("版本号应保留浏览器真实值: %s", ua)
	}
}

// 用一个假 CDP 端点确认：UA 覆盖在导航前下发，且参数与直连 UA 完全一致。
func TestCDPRendererOverridesUserAgentBeforeNavigate(t *testing.T) {
	var (
		mu       sync.Mutex
		commands []map[string]any
	)
	var server *httptest.Server
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/json/new") {
			_ = json.NewEncoder(w).Encode(map[string]string{
				"webSocketDebuggerUrl": "ws" + strings.TrimPrefix(server.URL, "http") + "/cdp",
			})
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var msg map[string]any
			if err := json.Unmarshal(raw, &msg); err != nil {
				return
			}
			mu.Lock()
			commands = append(commands, msg)
			mu.Unlock()

			// 返回错误让渲染器走「页面级端点」分支，避免伪造 Target 会话。
			if msg["method"] == "Target.getTargets" {
				_ = conn.WriteJSON(map[string]any{
					"id": msg["id"], "error": map[string]any{"code": -32601, "message": "not found"},
				})
				continue
			}
			reply := map[string]any{"id": msg["id"], "result": map[string]any{}}
			if msg["method"] == "Runtime.evaluate" {
				params, _ := msg["params"].(map[string]any)
				value := "<html><body>ok</body></html>"
				if params["expression"] == "document.readyState" {
					value = "complete"
				}
				reply["result"] = map[string]any{"result": map[string]any{"value": value}}
			}
			_ = conn.WriteJSON(reply)
		}
	}))
	defer server.Close()

	renderer, err := NewCDPRenderer(server.URL)
	if err != nil || renderer == nil {
		t.Fatalf("创建渲染器失败: err=%v", err)
	}
	renderer.SetUserAgent(config.DefaultUserAgent)
	if _, err := renderer.Render(context.Background(), "https://example.test/detail", nil); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	override, navigate := -1, -1
	for i, cmd := range commands {
		switch cmd["method"] {
		case "Emulation.setUserAgentOverride":
			override = i
			params, _ := cmd["params"].(map[string]any)
			if params["userAgent"] != config.DefaultUserAgent {
				t.Fatalf("userAgent = %v", params["userAgent"])
			}
			if params["platform"] != "Linux x86_64" {
				t.Fatalf("platform = %v", params["platform"])
			}
			if params["acceptLanguage"] != defaultAcceptLanguage {
				t.Fatalf("acceptLanguage = %v", params["acceptLanguage"])
			}
			if _, ok := params["userAgentMetadata"]; !ok {
				t.Fatal("缺少 userAgentMetadata，navigator.userAgentData 会与 UA 矛盾")
			}
		case "Page.navigate":
			navigate = i
		}
	}
	if override < 0 || navigate < 0 || override > navigate {
		t.Fatalf("UA 覆盖应在导航前，override=%d navigate=%d", override, navigate)
	}
}
