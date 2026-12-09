package scrape

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

// 浏览器容器升级后 UA 会变；留空或 auto 时 Go 直连必须跟着浏览器走。
func TestResolveUserAgentFollowsCDPBrowser(t *testing.T) {
	const headlessUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/140.0.7339.80 Safari/537.36"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/version" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"User-Agent":` + strconv.Quote(headlessUA) + `}`))
	}))

	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(st, t.TempDir())
	if err := s.ConfigureCDP(server.URL); err != nil {
		t.Fatal(err)
	}

	want := strings.ReplaceAll(headlessUA, "HeadlessChrome/", "Chrome/")
	if got := s.resolveUserAgent(ctx, ""); got != want {
		t.Fatalf("auto UA = %q, want %q", got, want)
	}
	// 命中缓存：CDP 关掉后仍应返回同一 UA，不回落默认值。
	server.Close()
	if got := s.resolveUserAgent(ctx, ""); got != want {
		t.Fatalf("缓存 UA = %q, want %q", got, want)
	}
	// 显式配置优先，且不依赖 CDP。
	if got := s.resolveUserAgent(ctx, "custom/1.0"); got != "custom/1.0" {
		t.Fatalf("显式 UA = %q", got)
	}
}

func TestFetchOneHTTPUsesConfiguredUserAgent(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{"title":"标题"}`))
	}))
	defer server.Close()

	s := &Service{client: &http.Client{Timeout: 5 * time.Second}}
	ctx := context.Background()

	// 未配置来源级 UA 时使用热配置值。
	if _, err := s.fetchOne(ctx,
		config.Source{ID: "demo", Type: "http", URLTemplate: server.URL + "/{{.Number}}"},
		templateData{Number: "ABC-123", ContentType: "censored", UserAgent: "custom-ua/1.0"}); err != nil {
		t.Fatal(err)
	}
	if got != "custom-ua/1.0" {
		t.Fatalf("UA = %q, want custom-ua/1.0", got)
	}

	// 来源自己配了 User-Agent 时以来源配置为准。
	if _, err := s.fetchOne(ctx,
		config.Source{ID: "demo", Type: "http", URLTemplate: server.URL + "/{{.Number}}",
			Headers: map[string]string{"User-Agent": "explicit/2.0"}},
		templateData{Number: "ABC-123", ContentType: "censored", UserAgent: "custom-ua/1.0"}); err != nil {
		t.Fatal(err)
	}
	if got != "explicit/2.0" {
		t.Fatalf("来源级 UA 应优先，实际 %q", got)
	}
}

func TestLookup(t *testing.T) {
	doc := map[string]any{
		"data": map[string]any{
			"title": "hello",
			"cast":  []any{map[string]any{"name": "A"}, map[string]any{"name": "B"}},
		},
	}
	if got := lookup(doc, "data.title"); got != "hello" {
		t.Fatalf("lookup = %v", got)
	}
	if got := lookup(doc, "data.cast.1.name"); got != "B" {
		t.Fatalf("lookup = %v", got)
	}
	if got := lookup(doc, "data.cast.9.name"); got != nil {
		t.Fatalf("lookup = %v", got)
	}
}

func TestAggregatePriorityAndBlacklist(t *testing.T) {
	cfg := config.DefaultSettings()
	cfg.ContentRoutes = map[string][]string{"censored": {"a", "b"}}
	cfg.FieldPriority = map[string][]string{"title": {"b"}}
	cfg.FieldBlacklist = map[string][]string{"title": {"a"}}
	results := []Result{
		{SiteID: "a", Fields: map[string]any{"title": "from-a", "studio": "studio-a"}},
		{SiteID: "b", Fields: map[string]any{"title": "from-b", "fanart": []any{"u1"}}},
		{SiteID: "c", Fields: map[string]any{"fanart": []any{"u2"}}},
	}
	fields, sources, raw, _ := Aggregate(results, cfg, "censored")
	if fields["title"] != "from-b" || sources["title"] != "b" {
		t.Fatalf("title = %v / %s", fields["title"], sources["title"])
	}
	if fields["studio"] != "studio-a" {
		t.Fatalf("studio = %v", fields["studio"])
	}
	if _, ok := fields["title"]; ok && sources["title"] == "a" {
		t.Fatal("blacklisted site used")
	}
	fanart := model.List(fields["fanart"])
	if len(fanart) != 1 || fanart[0] != "u1" {
		t.Fatalf("fanart = %v", fanart)
	}
	if len(raw) != 3 {
		t.Fatalf("raw sites = %d", len(raw))
	}
}

func TestAssessCompleteness(t *testing.T) {
	complete := &model.Metadata{
		Title: "标题", ReleaseDate: "2025-01-02", Studio: "片商",
		Actors: model.StringList{"演员A"}, ThumbURL: "http://example.test/cover.jpg",
	}
	if got := AssessCompleteness(complete); !got.Complete || len(got.Missing) != 0 {
		t.Fatalf("完整条目被误判: %+v", got)
	}
	// 海报缺失但缩略图存在时仍算有封面。
	complete.PosterURL = ""
	complete.ThumbURL = "http://example.test/thumb.jpg"
	if got := AssessCompleteness(complete); !got.Complete {
		t.Fatalf("有缩略图仍应算有封面: %+v", got)
	}
	incomplete := &model.Metadata{Title: "只有标题"}
	got := AssessCompleteness(incomplete)
	if got.Complete {
		t.Fatal("缺封面/发行日期/片商/演员应判为不完整")
	}
	want := map[string]bool{"封面": true, "发行日期": true, "片商": true, "演员": true}
	if len(got.Missing) != len(want) {
		t.Fatalf("missing = %v", got.Missing)
	}
	for _, label := range got.Missing {
		if !want[label] {
			t.Fatalf("多余的缺失项: %s", label)
		}
	}
	if got := AssessCompleteness(nil); got.Complete || len(got.Missing) == 0 {
		t.Fatalf("nil 条目应判为不完整: %+v", got)
	}
}

func TestAggregateFanartMergesAllSites(t *testing.T) {
	cfg := config.DefaultSettings()
	cfg.ContentRoutes = map[string][]string{"uncensored": {"a", "b"}}
	results := []Result{
		{SiteID: "a", Fields: map[string]any{"fanart": []any{"u1", "u2"}}},
		{SiteID: "b", Fields: map[string]any{"fanart": []any{"u2", "u3"}}},
	}
	fields, sources, _, _ := Aggregate(results, cfg, "uncensored")
	got := model.List(fields["fanart"])
	if len(got) != 3 || got[2] != "u3" {
		t.Fatalf("fanart = %v", got)
	}
	if sources["fanart"] != "a" {
		t.Fatalf("source = %s", sources["fanart"])
	}
}
