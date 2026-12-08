package builtin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func siteFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("读取夹具失败: %v", err)
	}
	return string(b)
}

func siteClient(s *httptest.Server) *Client {
	return NewClient(s.Client(), nil, 5*time.Second)
}

func requireField(t *testing.T, fields map[string]any, key, want string) {
	t.Helper()
	if got := anyToString(fields[key]); got != want {
		t.Fatalf("字段 %s: 期望 %q，实际 %q", key, want, got)
	}
}

func requireCount(t *testing.T, fields map[string]any, key string, want int) {
	t.Helper()
	if got := len(toStrings(fields[key])); got != want {
		t.Fatalf("字段 %s: 期望 %d 项，实际 %d 项 (%v)", key, want, got, fields[key])
	}
}

func TestJavBusAdapter(t *testing.T) {
	detail := siteFixture(t, "javbus_detail.html")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ABC-123" {
			_, _ = w.Write([]byte(detail))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	scraper := javBusScraper{}
	raw, err := scraper.Fetch(context.Background(), Query{Number: "ABC-123", BaseURL: server.URL}, siteClient(server))
	if err != nil {
		t.Fatalf("抓取失败: %v", err)
	}
	fields := Normalize(raw)
	requireField(t, fields, "title", "样例作品 ABC-123")
	requireField(t, fields, "number", "ABC-123")
	requireField(t, fields, "release_date", "2025-05-06")
	requireField(t, fields, "studio", "片商J")
	requireField(t, fields, "poster_url", server.URL+"/pics/thumb/abc123.jpg")
	requireCount(t, fields, "actors", 2)
	requireCount(t, fields, "tags", 2)
	requireCount(t, fields, "fanart", 2)
}

func TestJavDBAdapter(t *testing.T) {
	search := siteFixture(t, "javdb_search.html")
	detail := siteFixture(t, "javdb_detail.html")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/search"):
			_, _ = w.Write([]byte(search))
		case r.URL.Path == "/v/abc123":
			_, _ = w.Write([]byte(detail))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	raw, err := javDBScraper{}.Fetch(context.Background(), Query{Number: "ABC-123", BaseURL: server.URL}, siteClient(server))
	if err != nil {
		t.Fatalf("抓取失败: %v", err)
	}
	fields := Normalize(raw)
	requireField(t, fields, "title", "JavDB 样例作品")
	requireField(t, fields, "release_date", "2025-05-07")
	requireField(t, fields, "studio", "片商D")
	requireField(t, fields, "series", "系列D")
	requireField(t, fields, "poster_url", "")
	requireCount(t, fields, "actors", 2)
	if got := toFloat(fields["score"]); got != 9 {
		t.Fatalf("评分应归一为十分制 9，实际 %v", got)
	}
	if got := anyToString(fields["thumb_url"]); !strings.HasSuffix(got, "/cover/abc.jpg") {
		t.Fatalf("缩略图地址错误: %q", got)
	}
}

func TestDMMAdapter(t *testing.T) {
	search := siteFixture(t, "dmm_search.html")
	detail := siteFixture(t, "dmm_digital.json")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/graphql":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(detail))
		case strings.HasPrefix(r.URL.Path, "/search"):
			_, _ = w.Write([]byte(search))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	raw, err := dmmScraper{}.Fetch(context.Background(), Query{Number: "ABC-123", BaseURL: server.URL}, siteClient(server))
	if err != nil {
		t.Fatalf("抓取失败: %v", err)
	}
	fields := Normalize(raw)
	requireField(t, fields, "title", "DMM 样例作品")
	requireField(t, fields, "release_date", "2025-05-06")
	requireField(t, fields, "studio", "片商X")
	requireField(t, fields, "publisher", "发行Y")
	requireField(t, fields, "poster_url", "https://pics.dmm.co.jp/digital/video/abc00123/abc00123ps.jpg")
	requireCount(t, fields, "actors", 1)
	requireCount(t, fields, "fanart", 1)
	if got := toFloat(fields["score"]); got != 8.4 {
		t.Fatalf("评分应归一为十分制 8.4，实际 %v", got)
	}
}

func TestThePornDBAdapter(t *testing.T) {
	payload := siteFixture(t, "theporndb.json")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer server.Close()

	raw, err := thePornDBScraper{}.Fetch(context.Background(), Query{
		Number: "ABC-123", ContentType: "censored", APIToken: "test", BaseURL: server.URL,
	}, siteClient(server))
	if err != nil {
		t.Fatalf("抓取失败: %v", err)
	}
	fields := Normalize(raw)
	requireField(t, fields, "title", "TPDB 样例作品")
	requireField(t, fields, "release_date", "2025-05-08")
	requireField(t, fields, "studio", "片商T")
	requireField(t, fields, "poster_url", "https://img.test/poster.jpg")
	requireField(t, fields, "thumb_url", "https://img.test/thumb.jpg")
	requireCount(t, fields, "actors", 1)
	if got := toFloat(fields["score"]); got != 8 {
		t.Fatalf("评分应归一为十分制 8，实际 %v", got)
	}
}

func TestMGStageAdapter(t *testing.T) {
	detail := siteFixture(t, "mgstage_detail.html")
	sitemap := siteFixture(t, "mgstage_sitemap.xml")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "product_detail_sitemap"):
			_, _ = w.Write([]byte(sitemap))
		case strings.HasPrefix(r.URL.Path, "/product/product_detail/ABC-123"):
			_, _ = w.Write([]byte(detail))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	raw, err := mgStageScraper{}.Fetch(context.Background(), Query{Number: "ABC-123", BaseURL: server.URL}, siteClient(server))
	if err != nil {
		t.Fatalf("抓取失败: %v", err)
	}
	fields := Normalize(raw)
	requireField(t, fields, "title", "MGStage 样例作品 ABC-123")
	requireField(t, fields, "release_date", "2025-05-09")
	requireField(t, fields, "studio", "片商M")
	requireField(t, fields, "poster_url", "https://img.test/pf_e_abc123.jpg")
	requireField(t, fields, "plot", "MGStage 剧情简介")
	requireCount(t, fields, "actors", 1)
	requireCount(t, fields, "fanart", 1)
}
