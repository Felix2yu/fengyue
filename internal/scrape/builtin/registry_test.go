package builtin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"testing"
	"time"
)

func TestRegistryCoversAllPortableSites(t *testing.T) {
	want := []string{
		"airav", "avbase", "avsox", "c0930", "caribbeancom", "dahlia", "dmm", "faleno",
		"fc2", "fc2club", "fc2ppvdb", "freejavbt", "getchu", "giga", "h0930", "h4610",
		"heyzo", "iqqtv", "jav321", "javbus", "javdb", "javlibrary", "kin8", "mgstage",
		"muramura", "official", "onepondo", "pacopacomama", "prestige", "tenmusume",
		"theporndb", "xcity",
	}
	sort.Strings(want)
	if got := IDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("内置站点清单不符\nwant=%v\ngot =%v", want, got)
	}
}

func testFetcher(t *testing.T, server *httptest.Server) *Fetcher {
	t.Helper()
	return NewFetcher(NewClient(server.Client(), nil, 5*time.Second))
}

func TestCaribbeanComAdapter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<html><body><div class="movie-info"><h1 itemprop="name">作品标题</h1>
			<span itemprop="duration" content="T01H21M09S"></span>
			<a itemprop="actor"><span itemprop="name">演员A</span></a>
			<a class="spec-item">标签A</a></div><script>movie_id:'051318-665';</script></body></html>`)
	}))
	defer server.Close()
	fields, err := testFetcher(t, server).Fetch(context.Background(), "caribbeancom", Query{
		Number: "051318-665", BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if fields["title"] != "作品标题" || fields["studio"] != "カリビアンコム" {
		t.Fatalf("字段解析错误: %v", fields)
	}
	if fields["poster_url"] != server.URL+"/moviepages/051318-665/images/jacket.jpg" {
		t.Fatalf("海报推导错误: %v", fields["poster_url"])
	}
}

func TestD2PassAdapter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"MovieID":"123456_789","Title":"一本道作品","Release":"2025-01-02","Duration":3720,"ActressesJa":["演员B"],"UCNAME":["标签B"],"ThumbHigh":"https://img.test/cover.jpg"}`)
	}))
	defer server.Close()
	fields, err := testFetcher(t, server).Fetch(context.Background(), "onepondo", Query{
		Number: "123456_789", BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if fields["title"] != "一本道作品" || fields["runtime"] != 62 {
		t.Fatalf("字段解析错误: %v", fields)
	}
	if !reflect.DeepEqual(fields["actors"], []string{"演员B"}) {
		t.Fatalf("演员解析错误: %v", fields["actors"])
	}
}

func TestWordPressWorksAdapter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `[{"slug":"fns257","acf":{"作品名":"作品名 演员C","出演女優":"演员C","発売日（表示用）":"2025/03/04","収録時間":"120分"},"acf_custom_images":{"sub_photo_url":"https://img.test/p.jpg","main_photo_url":"https://img.test/t.jpg"}}]`)
	}))
	defer server.Close()
	fields, err := testFetcher(t, server).Fetch(context.Background(), "dahlia", Query{
		Number: "FNS-257", BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if fields["number"] != "FNS-257" || fields["title"] != "作品名" {
		t.Fatalf("字段解析错误: %v", fields)
	}
	if fields["publisher"] != "DAHLIA" || fields["poster_url"] != "https://img.test/p.jpg" {
		t.Fatalf("默认值或图片错误: %v", fields)
	}
}
