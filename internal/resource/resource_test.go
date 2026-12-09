package resource

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/store"
)

// 图床常用 UA/Referer 拦截脚本下载：javbus 的封面在缺少浏览器头时返回 403。
func TestAcquireImageSendsBrowserHeaders(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "Mozilla/") {
			http.Error(w, "bad ua", http.StatusForbidden)
			return
		}
		if r.Header.Get("Referer") != server.URL+"/" {
			http.Error(w, "bad referer", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("\xff\xd8\xff\xe0fake-jpeg"))
	}))
	defer server.Close()

	dir := t.TempDir()
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	resources := New(st, dir, nil)
	res, err := resources.AcquireImage(context.Background(), server.URL+"/pics/cover/x.jpg")
	if err != nil {
		t.Fatalf("带浏览器头的图片下载应成功: %v", err)
	}
	if res == nil || !strings.HasPrefix(res.MimeType, "image/") {
		t.Fatalf("资源 = %+v", res)
	}
	if _, err := os.Stat(resources.LocalPath(res)); err != nil {
		t.Fatalf("资源文件未落盘: %v", err)
	}
}

// 热配置里的 UA 必须真正作用到下载请求上；留空则回落默认浏览器标识。
func TestAcquireImageUsesConfiguredUserAgent(t *testing.T) {
	tests := []struct {
		name string
		ua   string
		want string
	}{
		{"custom", "custom-agent/9.9", "custom-agent/9.9"},
		{"blank falls back", "   ", config.DefaultUserAgent},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.Header.Get("User-Agent")
				w.Header().Set("Content-Type", "image/jpeg")
				_, _ = w.Write([]byte("\xff\xd8\xff\xe0fake-jpeg"))
			}))
			defer server.Close()

			dir := t.TempDir()
			st, err := store.Open(context.Background(), dir)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			resources := New(st, dir, func(context.Context) string { return tc.ua })
			if _, err := resources.AcquireImage(context.Background(), server.URL+"/x.jpg"); err != nil {
				t.Fatalf("下载失败: %v", err)
			}
			if got != tc.want {
				t.Fatalf("UA = %q, want %q", got, tc.want)
			}
		})
	}
}
