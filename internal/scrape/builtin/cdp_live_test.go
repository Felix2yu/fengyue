package builtin

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestCDPRendererLive 只在显式配置 FENGYUE_CDP_LIVE=1 与 FENGYUE_CDP_URL 时执行。
// 用于验证真实浏览器容器，CI 默认跳过，不发外部请求。
func TestCDPRendererLive(t *testing.T) {
	if os.Getenv("FENGYUE_CDP_LIVE") != "1" {
		t.Skip("未启用真实 CDP 验证")
	}
	endpoint := strings.TrimSpace(os.Getenv("FENGYUE_CDP_URL"))
	if endpoint == "" {
		t.Fatal("FENGYUE_CDP_URL 不能为空")
	}
	renderer, err := NewCDPRenderer(endpoint)
	if err != nil || renderer == nil {
		t.Fatalf("创建渲染器失败: err=%v nil=%v", err, renderer == nil)
	}

	page := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<html><body><div id="target">pending</div><script>setTimeout(function(){document.getElementById('target').textContent='rendered by js';},100)</script></body></html>`)
	}))
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("监听测试端口失败: %v", err)
	}
	_ = page.Listener.Close()
	page.Listener = listener
	page.Start()
	defer page.Close()

	host := strings.TrimSpace(os.Getenv("FENGYUE_CDP_TEST_HOST"))
	if host == "" {
		host = "127.0.0.1"
	}
	pageURL := fmt.Sprintf("http://%s:%d/", host, listener.Addr().(*net.TCPAddr).Port)

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	got, err := renderer.Render(ctx, pageURL, nil)
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(got, "rendered by js") {
		t.Fatalf("未取到 JS 渲染结果: %s", got)
	}
}
