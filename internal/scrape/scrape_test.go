package scrape

import (
	"testing"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
)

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
