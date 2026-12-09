package feed

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

// 订阅拉取与刮削共用同一个 UA 配置，不再固定自报 fengyue/1.0。
func TestFetchUsesConfiguredUserAgent(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?>
<rss version="2.0"><channel><title>t</title>
<item><title>ABC-123</title><guid>g1</guid></item>
</channel></rss>`))
	}))
	defer server.Close()

	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	settings, err := st.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Scraping.UserAgent = "custom-agent/2.0"
	if err := st.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}

	id, err := st.CreateFeed(ctx, &model.Feed{Name: "t", URL: server.URL, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(st).Fetch(ctx, id, func(string, string) error { return nil }, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if got != "custom-agent/2.0" {
		t.Fatalf("UA = %q, want custom-agent/2.0", got)
	}
}
