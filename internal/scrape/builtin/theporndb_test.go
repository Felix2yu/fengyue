package builtin

import (
	"encoding/json"
	"testing"
)

func decodeTPDBRecords(t *testing.T, raw string) []tpdbRecord {
	t.Helper()
	var records []tpdbRecord
	if err := json.Unmarshal([]byte(raw), &records); err != nil {
		t.Fatal(err)
	}
	return records
}

func TestWesternParse(t *testing.T) {
	q := Query{Region: "western", Site: "Blacked", ReleaseDate: "2024-01-30", Name: "Some Name"}
	if got := westernParse(q); got != "Blacked.2024.01.30.Some Name" {
		t.Fatalf("parse = %q", got)
	}
	if got := westernParse(Query{Region: "western", Name: "Some Name"}); got != "Some Name" {
		t.Fatalf("无站点日期 parse = %q", got)
	}
	if got := westernParse(Query{Region: "western"}); got != "" {
		t.Fatalf("无片名 parse = %q", got)
	}
}

func TestPickTPDBWestern(t *testing.T) {
	records := decodeTPDBRecords(t, `[
		{"title":"Some Other Scene","date":"2024-01-29","site":{"name":"Blacked"},"performers":[{"name":"Jane Doe"}]},
		{"title":"Some Name","date":"2024-01-30","site":{"name":"Blacked"},"performers":[{"name":"Jane Doe"}]},
		{"title":"Some Name","date":"2024-01-30","site":{"name":"Tushy"}}
	]`)
	q := Query{Region: "western", Site: "Blacked", ReleaseDate: "2024-01-30", Name: "Some Name"}
	got := pickTPDBWestern(records, q)
	if got == nil || got.Site.Name != "Blacked" || got.Title != "Some Name" {
		t.Fatalf("选中 = %+v", got)
	}

	// 站点对不上、片名也不像时不能随便认领。
	q = Query{Region: "western", Site: "Vixen", ReleaseDate: "2024-03-01", Name: "Completely Different"}
	if got := pickTPDBWestern(records, q); got != nil {
		t.Fatalf("不应命中 = %+v", got)
	}
}

func TestProfileSupportsRegion(t *testing.T) {
	western := Profile{ID: "theporndb", Regions: []string{"western", "jp"}}
	if !western.SupportsRegion("western") || !western.SupportsRegion("jp") {
		t.Fatal("ThePornDB 应同时服务欧美与日本")
	}
	jpOnly := Profile{ID: "javbus"}
	if !jpOnly.SupportsRegion("") || !jpOnly.SupportsRegion("jp") {
		t.Fatal("未声明产地的站点默认只服务日本")
	}
	if jpOnly.SupportsRegion("western") || jpOnly.SupportsRegion("cn") {
		t.Fatal("日本站点不应服务其他产地")
	}
}

func TestSimilarity(t *testing.T) {
	if got := similarity("abc", "abc"); got != 1 {
		t.Fatalf("相同串 = %v", got)
	}
	if got := similarity("abc", "abd"); got < 0.6 || got >= 1 {
		t.Fatalf("近似串 = %v", got)
	}
	if got := similarity("", "abc"); got != 0 {
		t.Fatalf("空串 = %v", got)
	}
}
