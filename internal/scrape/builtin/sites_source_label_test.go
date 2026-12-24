package builtin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const airavEmptyPage = `<html><body><div class="no-result">0</div></body></html>`

const airavHitPage = `<html><body>
<div class="oneVideo"><a href="/video?hid=99-27-06494"></a><h5>caribbeancom121723-001 标题</h5></div>
</body></html>`

const airavWrongLabelPage = `<html><body>
<div class="oneVideo"><a href="/video?hid=99-27-06494"></a><h5>1pondo_121723-001 标题</h5></div>
</body></html>`

const airavDetailPage = `<html><body>
<li>番号 <span>caribbeancom_121723-001</span></li>
<div class="video-title"><h1>caribbeancom_121723-001 标题</h1></div>
<meta property="og:image" content="https://img.test/cover.jpg">
</body></html>`

func TestAiravSourceLabelSearch(t *testing.T) {
	cases := []struct {
		name      string
		query     string
		pages     map[string]string
		wantHit   bool
		wantTerms []string
	}{
		{
			name:      "裸番号匹配带来源名候选",
			query:     "121723-001",
			pages:     map[string]string{"121723-001": airavHitPage},
			wantHit:   true,
			wantTerms: []string{"121723-001"},
		},
		{
			name:      "前导下划线来源名候选",
			query:     "050815-076",
			pages:     map[string]string{"050815-076": `<html><body><div class="oneVideo"><a href="/video?hid=1"></a><h5>_1pondo_050815_076 标题</h5></div><div class="oneVideo"><a href="/video?hid=2"></a><h5>10musume_061126_01 标题</h5></div></body></html>`},
			wantHit:   true,
			wantTerms: []string{"050815-076"},
		},
		{
			name:      "带来源名入参原样空结果后回落裸番号",
			query:     "caribbeancom_121723-001",
			pages:     map[string]string{"caribbeancom_121723-001": airavEmptyPage, "121723-001": airavHitPage},
			wantHit:   true,
			wantTerms: []string{"caribbeancom_121723-001", "121723-001"},
		},
		{
			name:      "来源名不一致不命中",
			query:     "caribbeancom121723-001",
			pages:     map[string]string{"caribbeancom121723-001": airavWrongLabelPage, "121723-001": airavWrongLabelPage},
			wantHit:   false,
			wantTerms: []string{"caribbeancom121723-001", "121723-001"},
		},
		{
			name:      "不可识别的来源名不改写检索词",
			query:     "HEYZO-3607",
			pages:     map[string]string{"HEYZO-3607": airavEmptyPage},
			wantHit:   false,
			wantTerms: []string{"HEYZO-3607"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var terms []string
			var detailPath string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				if r.URL.Path == "/search_result" {
					kw := r.URL.Query().Get("kw")
					terms = append(terms, kw)
					page, ok := tc.pages[kw]
					if !ok {
						page = airavEmptyPage
					}
					_, _ = fmt.Fprint(w, page)
					return
				}
				detailPath = r.URL.RequestURI()
				_, _ = fmt.Fprint(w, airavDetailPage)
			}))
			defer server.Close()

			fields, err := testFetcher(t, server).Fetch(context.Background(), "airav", Query{Number: tc.query, BaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(terms, tc.wantTerms) {
				t.Fatalf("检索词顺序错误: want %v, got %v", tc.wantTerms, terms)
			}
			if !tc.wantHit {
				if fields != nil {
					t.Fatalf("不应命中，实际 %v", fields)
				}
				return
			}
			if detailPath != "/video?hid=99-27-06494" && detailPath != "/video?hid=1" {
				t.Fatalf("详情地址错误: %s", detailPath)
			}
			requireField(t, fields, "number", "121723-001")
			requireField(t, fields, "title", "标题")
		})
	}
}

func TestIqqtvSourceLabelSearchAndParse(t *testing.T) {
	searchPage := `<html><body>
<span class="title"><a href="/cn/player.php?uuid=u1" title="错误来源 1pondo_121723-001">1</a></span>
<span class="title"><a href="/cn/player.php?uuid=u2" title="作品标题 caribbeancom121723-001">2</a></span>
</body></html>`
	detailPage := `<html><body>
<h1 class="h4 b">作品标题 caribbeancom121723-001</h1>
<div class="number">caribbeancom_121723-001</div>
<div class="date">2025/05/06</div>
<a href="/cn/fac/9"><div itemprop="name">厂商</div></a>
<meta property="og:image" content="https://img.test/cover.jpg">
</body></html>`

	var detailUUID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/cn/search.php" {
			_, _ = fmt.Fprint(w, searchPage)
			return
		}
		detailUUID = r.URL.Query().Get("uuid")
		_, _ = fmt.Fprint(w, detailPage)
	}))
	defer server.Close()

	fields, err := testFetcher(t, server).Fetch(context.Background(), "iqqtv", Query{Number: "caribbeancom121723-001", BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if fields == nil {
		t.Fatal("应命中来源名一致的候选")
	}
	if detailUUID != "u2" {
		t.Fatalf("应跳过来源名不一致的候选，实际详情 uuid=%q", detailUUID)
	}
	requireField(t, fields, "number", "121723-001")
}

func TestIqqtvNumberFromTitle(t *testing.T) {
	cases := map[string]string{
		"标题 _1pondo_050815_076":      "050815_076",
		"标题 1pondo_050815_076":       "050815_076",
		"标题 10musume_061126_01":      "061126_01",
		"标题 pacopacomama_062320_320": "062320_320",
		"标题 caribbeancom121723-001":  "121723-001",
		"标题 SOE-896":                 "SOE-896",
		"标题 FC2-PPV-1234567":         "FC2-1234567",
	}
	for title, want := range cases {
		if got := iqqtvNumberFromTitle(title); got != want {
			t.Errorf("iqqtvNumberFromTitle(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestIqqtvDetailFallsBackToTitleNumber(t *testing.T) {
	searchPage := `<html><body>
<span class="title"><a href="/cn/player.php?uuid=u1" title="标题 _1pondo_050815_076">1</a></span>
</body></html>`
	detailPage := `<html><body>
<h1 class="h4 b">标题 _1pondo_050815_076</h1>
</body></html>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/cn/search.php" {
			_, _ = fmt.Fprint(w, searchPage)
			return
		}
		_, _ = fmt.Fprint(w, detailPage)
	}))
	defer server.Close()

	fields, err := testFetcher(t, server).Fetch(context.Background(), "iqqtv", Query{Number: "050815-076", BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if fields == nil {
		t.Fatal("应命中带前导下划线的来源名候选")
	}
	requireField(t, fields, "number", "050815_076")
}

func TestAvsoxDefaultURL(t *testing.T) {
	profile, ok := ProfileFor("avsox")
	if !ok {
		t.Fatal("avsox 未注册")
	}
	if !strings.HasPrefix(profile.DefaultURL, "https://avsox.shop") {
		t.Fatalf("avsox 默认地址应为 avsox.shop，实际 %q", profile.DefaultURL)
	}
}
