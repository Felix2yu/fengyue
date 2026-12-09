package task

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

func TestScanScrapeAndOrganize(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	mediaDir := filepath.Join(dir, "media")
	if err := os.MkdirAll(filepath.Join(dataDir, "sources"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := `{"title":"测试标题","release_date":"2025-01-02","studio":"STUDIO","actors":["演员A"],"tags":["标签"],"plot":"简介","thumb_url":"http://example.test/cover.jpg"}`
	if err := os.WriteFile(filepath.Join(dataDir, "sources", "ABC-123.json"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(mediaDir, "ABC-123 [1080p].mkv")
	if err := os.WriteFile(video, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// 只保留本地 JSON 来源：内置站点默认启用，测试不应发真实网络请求。
	settings, err := st.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	local := make([]config.Source, 0, 1)
	for _, source := range settings.Sources {
		if source.ID == "local" {
			local = append(local, source)
		}
	}
	settings.Sources = local
	// 测试不下载远程图片：封面字段用于完整度判定即可，不必真的联网。
	settings.Scraping.DownloadPoster = false
	settings.Scraping.DownloadFanart = false
	if err := st.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{DataDir: dataDir}
	e := New(cfg, st)
	log := func(string) {}

	lib := &model.Library{
		Name: "test", RootPath: mediaDir, MoveMode: "copy", Automation: "scrape",
		WriteNFO: true, CopyResources: false, Templates: model.StringMap{},
	}
	libID, err := st.CreateLibrary(context.Background(), lib)
	if err != nil {
		t.Fatal(err)
	}
	scanTask := &model.Task{ID: 1, Type: "scan_library", Payload: model.JSONMap{"library_id": float64(libID)}}
	scanResult, err := e.handleScan(context.Background(), scanTask, log)
	if err != nil || scanResult["files"] != 1 {
		t.Fatalf("scan = %v, %v", scanResult, err)
	}
	files, _, err := st.ListMediaFiles(context.Background(), store.MediaFilter{LibraryID: libID})
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %d, %v", len(files), err)
	}
	if files[0].Definition != "1080p" {
		t.Fatalf("definition = %s", files[0].Definition)
	}
	m, err := st.GetMetadataByNumber(context.Background(), "ABC-123")
	if err != nil || m == nil {
		t.Fatalf("metadata = %v, %v", m, err)
	}

	scrapeTask := &model.Task{
		ID: 2, Type: "scrape",
		Payload: model.JSONMap{"number": m.Number, "media_file_id": float64(files[0].ID), "use_cache": false},
	}
	scrapeResult, err := e.handleScrape(context.Background(), scrapeTask, log)
	if err != nil {
		t.Fatal(err)
	}
	if scrapeResult["fields"] == 0 {
		t.Fatalf("scrape result = %v", scrapeResult)
	}
	m, _ = st.GetMetadataByNumber(context.Background(), "ABC-123")
	if m.Title != "测试标题" || len(m.Actors) != 1 || m.Actors[0] != "演员A" {
		t.Fatalf("metadata = %+v", m)
	}
	if _, ok := m.Raw["local"]; !ok {
		t.Fatalf("raw = %v", m.Raw)
	}

	// 字段锁定后重新刮削不应覆盖。
	m.SetLocks([]string{model.FieldTitle})
	if err := st.UpdateMetadata(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "sources", "ABC-123.json"), []byte(`{"title":"不应覆盖"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := e.handleScrape(context.Background(), scrapeTask, log); err != nil {
		t.Fatal(err)
	}
	m, _ = st.GetMetadataByNumber(context.Background(), "ABC-123")
	if m.Title != "测试标题" {
		t.Fatalf("locked field overwritten: %s", m.Title)
	}

	orgTask := &model.Task{ID: 3, Type: "organize", Payload: model.JSONMap{"media_file_id": float64(files[0].ID)}}
	result, err := e.handleOrganize(context.Background(), orgTask, log)
	if err != nil {
		t.Fatal(err)
	}
	nfo := filepath.Join(mediaDir, "STUDIO", "ABC-123", "ABC-123.nfo")
	if _, err := os.Stat(nfo); err != nil {
		t.Fatalf("NFO 未生成: %v, result=%v", err, result)
	}
	target := filepath.Join(mediaDir, "STUDIO", "ABC-123", "ABC-123.mkv")
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("视频未落盘: %v", err)
	}
}

func TestMoveUsesTargetRoot(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	mediaDir := filepath.Join(dir, "media")
	targetDir := filepath.Join(dir, "organized")
	for _, p := range []string{filepath.Join(dataDir, "sources"), mediaDir, targetDir} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dataDir, "sources", "ABC-124.json"),
		[]byte(`{"title":"目标位置测试","release_date":"2025-01-02","studio":"STUDIO","actors":["演员A"],"thumb_url":"http://example.test/cover2.jpg"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(mediaDir, "ABC-124 [1080p].mkv")
	if err := os.WriteFile(video, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	settings, err := st.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	local := make([]config.Source, 0, 1)
	for _, source := range settings.Sources {
		if source.ID == "local" {
			local = append(local, source)
		}
	}
	settings.Sources = local
	settings.Scraping.DownloadPoster = false
	settings.Scraping.DownloadFanart = false
	if err := st.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{DataDir: dataDir}
	e := New(cfg, st)
	lib := &model.Library{
		Name: "move", RootPath: mediaDir, TargetRoot: targetDir, MoveMode: "move",
		Automation: "scrape", WriteNFO: true, Templates: model.StringMap{},
	}
	libID, err := st.CreateLibrary(context.Background(), lib)
	if err != nil {
		t.Fatal(err)
	}
	log := func(string) {}
	if _, err := e.handleScan(context.Background(),
		&model.Task{ID: 1, Type: "scan_library", Payload: model.JSONMap{"library_id": float64(libID)}}, log); err != nil {
		t.Fatal(err)
	}
	files, _, err := st.ListMediaFiles(context.Background(), store.MediaFilter{LibraryID: libID})
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %d, %v", len(files), err)
	}
	if _, err := e.handleScrape(context.Background(), &model.Task{
		ID: 2, Type: "scrape", Payload: model.JSONMap{"number": "ABC-124", "media_file_id": float64(files[0].ID)},
	}, log); err != nil {
		t.Fatal(err)
	}
	if _, err := e.handleOrganize(context.Background(),
		&model.Task{ID: 3, Type: "organize", Payload: model.JSONMap{"media_file_id": float64(files[0].ID)}}, log); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(targetDir, "STUDIO", "ABC-124", "ABC-124.mkv")
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("文件未移动到目标位置: %v", err)
	}
	if _, err := os.Stat(video); !os.IsNotExist(err) {
		t.Fatalf("源文件仍在: %v", err)
	}

	// 移动模式缺少目标位置时，实际整理必须拒绝。
	lib.ID = libID
	lib.TargetRoot = ""
	if err := st.UpdateLibrary(context.Background(), lib); err != nil {
		t.Fatal(err)
	}
	if _, err := e.organizer.Organize(context.Background(), files[0].ID, log); err == nil {
		t.Fatal("move 模式缺少目标位置时仍完成整理")
	}
}

func TestScrapeMarksIncompleteWhenKeyFieldsMissing(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "sources"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "sources", "INC-001.json"),
		[]byte(`{"title":"只有标题"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	settings, err := st.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	local := make([]config.Source, 0, 1)
	for _, source := range settings.Sources {
		if source.ID == "local" {
			local = append(local, source)
		}
	}
	settings.Sources = local
	settings.Scraping.DownloadPoster = false
	settings.Scraping.DownloadFanart = false
	if err := st.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	e := New(config.Config{DataDir: dataDir}, st)
	result, err := e.handleScrape(context.Background(), &model.Task{
		ID: 1, Type: "scrape", Payload: model.JSONMap{"number": "INC-001"},
	}, func(string) {})
	var incomplete *incompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("缺少封面等关键字段时应判为不完整，实际 err = %v", err)
	}
	if complete, _ := result["complete"].(bool); complete {
		t.Fatalf("complete 应为 false, result = %v", result)
	}
	missing, _ := result["missing"].([]string)
	if len(missing) != 4 {
		t.Fatalf("应缺少封面/发行日期/片商/演员，实际 = %v", missing)
	}
}

func TestFeedFeedFetch(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	feedID, err := st.CreateFeed(context.Background(), &model.Feed{
		Name: "local", URL: "file:///not-used", AutoScrape: false, ContentType: "unknown", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 直接验证条目去重与入队回调，不依赖网络。
	item := &model.FeedItem{FeedID: feedID, ItemKey: "guid-1", Number: "ABC-123", Title: "title"}
	new1, err := st.InsertFeedItem(context.Background(), item)
	new2, err := st.InsertFeedItem(context.Background(), item)
	if err != nil || !new1 || new2 {
		t.Fatalf("dedupe = %t/%t, %v", new1, new2, err)
	}
	items, _ := st.ListFeedItems(context.Background(), feedID, 10)
	if len(items) != 1 {
		t.Fatalf("items = %d", len(items))
	}
}

func TestScanPrunesMissingFilesAndToleratesBadRoot(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	mediaDir := filepath.Join(dir, "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(mediaDir, "XYZ-777.mp4")
	if err := os.WriteFile(video, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := New(config.Config{DataDir: dataDir}, st)
	log := func(string) {}

	lib := &model.Library{
		Name: "prune", RootPath: mediaDir, MoveMode: "copy", Automation: "register",
		WriteNFO: false, CopyResources: false, Templates: model.StringMap{},
	}
	libID, err := st.CreateLibrary(context.Background(), lib)
	if err != nil {
		t.Fatal(err)
	}
	scan := func() model.JSONMap {
		t.Helper()
		result, err := e.handleScan(context.Background(),
			&model.Task{Type: "scan_library", Payload: model.JSONMap{"library_id": float64(libID)}}, log)
		if err != nil {
			t.Fatalf("scan: %v", err)
		}
		return result
	}
	if result := scan(); result["files"] != 1 {
		t.Fatalf("首次扫描 files = %v", result["files"])
	}
	if err := os.Remove(video); err != nil {
		t.Fatal(err)
	}
	// 文件消失后再次扫描必须回收索引，否则索引里会长期留着幽灵文件。
	if result := scan(); result["missing"] != 1 {
		t.Fatalf("回收数 = %v, result = %v", result["missing"], result)
	}
	files, _, err := st.ListMediaFiles(context.Background(), store.MediaFilter{LibraryID: libID})
	if err != nil || len(files) != 0 {
		t.Fatalf("幽灵索引仍在: %d, %v", len(files), err)
	}

	// 一个库根目录不可读不应中断整批扫描。
	broken := &model.Library{
		Name: "broken", RootPath: filepath.Join(dir, "not-exist"), MoveMode: "copy",
		Automation: "register", WriteNFO: false, CopyResources: false, Templates: model.StringMap{},
	}
	if _, err := st.CreateLibrary(context.Background(), broken); err != nil {
		t.Fatal(err)
	}
	result, err := e.handleScan(context.Background(), &model.Task{Type: "scan_library", Payload: model.JSONMap{}}, log)
	if err != nil {
		t.Fatalf("部分库不可读时不应整体失败: %v", err)
	}
	errs, _ := result["errors"].([]string)
	if len(errs) != 1 {
		t.Fatalf("应记录 1 条库级错误, got %v", result["errors"])
	}
}
