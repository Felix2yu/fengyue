package store

import (
	"path/filepath"
	"testing"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestMetadataUpsertAndLocks(t *testing.T) {
	s := newTestStore(t)
	m := &model.Metadata{Number: "ABC-123", ContentType: "censored", Title: "first"}
	id, err := s.UpsertMetadata(m)
	if err != nil || id == 0 {
		t.Fatalf("upsert = %d, %v", id, err)
	}
	m.Title = "second"
	fields := map[string]any{"title": "third", "studio": "studio-x"}
	m.ApplyFields(fields, model.StringMap{"title": "a", "studio": "b"}, false)
	m.SetLocks([]string{"title"})
	if _, err := s.UpsertMetadata(m); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetMetadataByNumber("abc-123")
	if err != nil || got == nil {
		t.Fatalf("get = %v, %v", got, err)
	}
	if got.Title != "third" || got.Studio != "studio-x" {
		t.Fatalf("fields = %q / %q", got.Title, got.Studio)
	}
	if got.FieldSources["title"] != "a" || got.Raw == nil {
		t.Fatalf("sources/raw = %v / %v", got.FieldSources, got.Raw)
	}
	if len(got.LockedFields) != 1 || got.LockedFields[0] != "title" {
		t.Fatalf("locks = %v", got.LockedFields)
	}
	got.ApplyFields(map[string]any{"title": "ignored", "plot": "auto"}, nil, false)
	if got.Title != "third" || got.Plot != "auto" {
		t.Fatalf("auto merge = %q / %q", got.Title, got.Plot)
	}
}

func TestLibraryMediaCascade(t *testing.T) {
	s := newTestStore(t)
	lib := &model.Library{Name: "test", RootPath: "/media", MoveMode: "copy", WriteNFO: true}
	libID, err := s.CreateLibrary(lib)
	if err != nil {
		t.Fatal(err)
	}
	m := &model.Metadata{Number: "ABC-123", ContentType: "censored"}
	metaID, err := s.UpsertMetadata(m)
	if err != nil {
		t.Fatal(err)
	}
	f := &model.MediaFile{Path: "/media/ABC-123.mkv", LibraryID: libID, MetadataID: model.SomeID(metaID)}
	if _, err := s.UpsertMediaFile(f); err != nil {
		t.Fatal(err)
	}
	items, total, err := s.ListMediaFiles(MediaFilter{LibraryID: libID})
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("list = %d, %v", total, err)
	}
	if items[0].MetadataID.ID != metaID {
		t.Fatalf("metadata id = %d", items[0].MetadataID.ID)
	}
	if err := s.DeleteLibrary(libID); err != nil {
		t.Fatal(err)
	}
	_, total, err = s.ListMediaFiles(MediaFilter{})
	if err != nil || total != 0 {
		t.Fatalf("cascade = %d, %v", total, err)
	}
	got, _ := s.GetMetadata(metaID)
	if got == nil {
		t.Fatal("metadata should survive media file deletion")
	}
}

func TestTaskLifecycle(t *testing.T) {
	s := newTestStore(t)
	id, err := s.EnqueueTask("scrape", map[string]any{"number": "ABC-123"}, 5, model.NoID(), "")
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := s.ClaimTask()
	if err != nil || claimed == nil || claimed.ID != id {
		t.Fatalf("claim = %v, %v", claimed, err)
	}
	if claimed.Payload["number"] != "ABC-123" {
		t.Fatalf("payload = %v", claimed.Payload)
	}
	if next, _ := s.ClaimTask(); next != nil {
		t.Fatal("task claimed twice")
	}
	if err := s.AppendTaskLog(id, "info", "hello"); err != nil {
		t.Fatal(err)
	}
	logs, _ := s.ListTaskLogs(id, 10)
	if len(logs) != 1 {
		t.Fatalf("logs = %d", len(logs))
	}
	if err := s.FinishTask(id, "success", map[string]any{"ok": true}, ""); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTask(id)
	if got.Status != "success" || got.Result["ok"] != true {
		t.Fatalf("task = %+v", got)
	}
}

func TestSettingsPatch(t *testing.T) {
	s := newTestStore(t)
	cfg, err := s.PatchSettings(map[string]any{
		"feature_tags": map[string]any{"favorite": "收藏"},
		"worker":       map[string]any{"concurrency": 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FeatureTags.Favorite != "收藏" || cfg.Worker.Concurrency != 3 {
		t.Fatalf("cfg = %+v", cfg)
	}
	if cfg.Scraping.Concurrency != config.DefaultSettings().Scraping.Concurrency {
		t.Fatal("defaults lost after patch")
	}
}
