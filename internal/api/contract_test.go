package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
)

func TestImportValidatesNumbersAndReportsPerLine(t *testing.T) {
	_, handler := newTestServer(t)
	post := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	// abc123 与 abc-123 归一后重复，只算一次；### 无法识别要单独回报。
	w := post("/api/metadata/import",
		`{"text":"abc-123\ndef-456\nabc123\n###\n","scrape":false}`)
	if w.Code != http.StatusOK {
		t.Fatalf("import = %d %s", w.Code, w.Body.String())
	}
	var res struct {
		Created []struct {
			Number string `json:"number"`
		} `json:"created"`
		Existed []struct {
			Number string `json:"number"`
		} `json:"existed"`
		Invalid []struct {
			Line   string `json:"line"`
			Reason string `json:"reason"`
		} `json:"invalid"`
		Queued int `json:"queued"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 2 || res.Created[0].Number != "ABC-123" {
		t.Fatalf("created = %+v", res.Created)
	}
	if len(res.Invalid) != 1 || res.Invalid[0].Line != "###" {
		t.Fatalf("invalid = %+v", res.Invalid)
	}
	if res.Queued != 0 {
		t.Fatalf("scrape=false 不应入队, queued = %d", res.Queued)
	}

	// 再导入一次：全部落入已存在，且不重复建档。
	w = post("/api/metadata/import", `{"text":"ABC-123\nDEF-456\n","scrape":false}`)
	var again struct {
		Created []json.RawMessage `json:"created"`
		Existed []json.RawMessage `json:"existed"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &again); err != nil {
		t.Fatal(err)
	}
	if len(again.Created) != 0 || len(again.Existed) != 2 {
		t.Fatalf("重复导入 = %s", w.Body.String())
	}

	// 单条建档同样拒绝无法识别的番号。
	if w := post("/api/metadata", `{"number":"!!!"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("无效番号 = %d %s", w.Code, w.Body.String())
	}
}

func TestStatsAggregatesCounts(t *testing.T) {
	_, handler := newTestServer(t)
	post := func(path, body string) {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
	post("/api/metadata/import", `{"text":"AAA-111\nBBB-222\n","scrape":false}`)
	post("/api/metadata/batch", `{"ids":[1],"action":"favorite"}`)

	req := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("stats = %d %s", w.Code, w.Body.String())
	}
	var stats struct {
		Metadata  int `json:"metadata"`
		Favorites int `json:"favorites"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Metadata != 2 || stats.Favorites != 1 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestTaskListCarriesPayloadAndCancelReportsSkipped(t *testing.T) {
	s, handler := newTestServer(t)
	taskID, err := s.enqueue(context.Background(), "scan_library", map[string]any{"library_id": int64(9)}, 0)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	var page struct {
		Items []struct {
			ID      int64          `json:"id"`
			Payload map[string]any `json:"payload"`
			Result  map[string]any `json:"result"`
		} `json:"items"`
		Counts map[string]int `json:"counts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Payload["library_id"] != float64(9) {
		t.Fatalf("列表应下发 payload: %s", w.Body.String())
	}
	if page.Items[0].Result != nil {
		t.Fatalf("列表不应下发 result: %s", w.Body.String())
	}
	if page.Counts["pending"] != 1 {
		t.Fatalf("列表应下发状态分布: %s", w.Body.String())
	}

	// 取消排队中的任务成功；不存在的任务计入 skipped 而不是静默成功。
	req = httptest.NewRequest(http.MethodPost, "/api/tasks/batch",
		bytes.NewBufferString(`{"task_ids":[`+"9"+`],"action":"cancel"}`))
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	var batch struct {
		Affected int `json:"affected"`
		Skipped  int `json:"skipped"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &batch); err != nil {
		t.Fatal(err)
	}
	if batch.Affected != 0 || batch.Skipped != 1 {
		t.Fatalf("batch = %+v, taskID=%d", batch, taskID)
	}
}

// 目录告警只应取决于这个路径此刻是否存在，不能依赖 /media 这类在部分系统上真实存在的约定路径。
// 这条用例就是为了防止再次写出「在本机能过、在 Linux runner 上不过」的断言。
func TestLibraryWarningsFollowActualFilesystem(t *testing.T) {
	s, _ := newTestServer(t)
	dir := t.TempDir()
	if got := s.libraryWarnings(dir); strings.Contains(strings.Join(got, "；"), "不存在") {
		t.Fatalf("已存在的目录不应报不存在: %v", got)
	}
	missing := filepath.Join(dir, "gone")
	if got := s.libraryWarnings(missing); !strings.Contains(strings.Join(got, "；"), "不存在") {
		t.Fatalf("缺失目录应报不存在: %v", got)
	}
}

func TestDeleteLibraryReportsCascadeCounts(t *testing.T) {
	s, handler := newTestServer(t)
	// 用必然不存在的临时路径，不能写死 /media —— Linux 上 /media 真实存在，断言会随环境漂移。
	root := filepath.Join(t.TempDir(), "missing-root")
	req := httptest.NewRequest(http.MethodPost, "/api/libraries",
		bytes.NewBufferString(`{"name":"m","root_path":"`+root+`","move_mode":"copy"}`))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	var lib struct {
		ID       int64    `json:"id"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &lib); err != nil {
		t.Fatal(err)
	}
	if len(lib.Warnings) == 0 {
		t.Fatalf("根目录不存在时应给出提示: %s", w.Body.String())
	}
	if !strings.Contains(strings.Join(lib.Warnings, "；"), "不存在") {
		t.Fatalf("提示应说明根目录不存在: %v", lib.Warnings)
	}
	if _, err := s.store.UpsertMediaFile(context.Background(), &model.MediaFile{
		Path: filepath.Join(root, "AAA-111.mp4"), LibraryID: lib.ID, Size: 1,
	}); err != nil {
		t.Fatal(err)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/libraries/"+strconv.FormatInt(lib.ID, 10), nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("delete = %d %s", w.Code, w.Body.String())
	}
	var res struct {
		DeletedFiles int `json:"deleted_media_files"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.DeletedFiles != 1 {
		t.Fatalf("deleted_media_files = %d", res.DeletedFiles)
	}
}

func TestOrganizeLibraryEnqueuesEachFileOnce(t *testing.T) {
	s, handler := newTestServer(t)
	lib := &model.Library{Name: "movies", RootPath: "/media", MoveMode: "copy"}
	libID, err := s.store.CreateLibrary(context.Background(), lib)
	if err != nil {
		t.Fatal(err)
	}
	metaID, err := s.store.UpsertMetadata(context.Background(), &model.Metadata{Number: "ABC-123"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.UpsertMediaFile(context.Background(), &model.MediaFile{
		Path: "/media/ABC-123.mp4", LibraryID: libID,
		MetadataID: model.SomeID(metaID), Size: 1,
	}); err != nil {
		t.Fatal(err)
	}

	post := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost,
			"/api/libraries/"+strconv.FormatInt(libID, 10)+"/organize", nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	w := post()
	if w.Code != http.StatusAccepted {
		t.Fatalf("organize = %d %s", w.Code, w.Body.String())
	}
	var first struct {
		Queued  int `json:"queued"`
		Skipped int `json:"skipped"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if first.Queued != 1 || first.Skipped != 0 {
		t.Fatalf("first = %+v", first)
	}
	// 连点不该为同一文件重复入队整理任务。
	w = post()
	var second struct {
		Queued  int `json:"queued"`
		Skipped int `json:"skipped"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &second); err != nil {
		t.Fatal(err)
	}
	if second.Queued != 0 || second.Skipped != 1 {
		t.Fatalf("second = %+v", second)
	}
}

func TestAdoptSourceAndManualSource(t *testing.T) {
	s, handler := newTestServer(t)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	postJSON := func(path, body string) *httptest.ResponseRecorder {
		return request(http.MethodPost, path, body)
	}
	m := &model.Metadata{
		Number: "ABC-123", Title: "原始标题",
		Raw: model.RawMap{
			"site-a": {"title": "原名", "score": 8.5},
			"site-b": {"title": "翻译名"},
		},
		FieldSources: model.StringMap{"title": "site-a"},
	}
	id, err := s.store.UpsertMetadata(context.Background(), m)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/metadata/" + strconv.FormatInt(id, 10)

	w := postJSON(base+"/adopt-source", `{"field":"title","site":"site-b"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("adopt = %d %s", w.Code, w.Body.String())
	}
	got, err := s.store.GetMetadata(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "翻译名" || got.FieldSources["title"] != "site-b" || !got.IsLocked("title") {
		t.Fatalf("adopt 结果 = %q, %v, %v", got.Title, got.FieldSources, got.LockedFields)
	}

	// 采用不存在的来源字段应被拒绝，不能污染现有值。
	w = postJSON(base+"/adopt-source", `{"field":"title","site":"missing"}`)
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing site = %d %s", w.Code, w.Body.String())
	}
	w = postJSON(base+"/adopt-source", `{"field":"plot","site":"site-a"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing field value = %d %s", w.Code, w.Body.String())
	}

	// 手工编辑标记来源，避免「采用来源」列继续显示上一次刮削的站点。
	w = request(http.MethodPatch, base, `{"title":"我改的标题"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("patch = %d %s", w.Code, w.Body.String())
	}
	got, err = s.store.GetMetadata(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "我改的标题" || got.FieldSources["title"] != "manual" {
		t.Fatalf("手工编辑结果 = %q, %v", got.Title, got.FieldSources)
	}
}

func TestMetadataCoverPrefersLocalFiles(t *testing.T) {
	s, handler := newTestServer(t)
	libID, err := s.store.CreateLibrary(context.Background(), &model.Library{Name: "movies", RootPath: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	poster := filepath.Join(dir, "poster.jpg")
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 600, 900))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(poster, img.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &model.Metadata{
		Number: "ABC-123", PosterURL: "https://example.invalid/poster.jpg",
		ThumbURL: "https://example.invalid/thumb.jpg",
	}
	id, err := s.store.UpsertMetadata(context.Background(), m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.UpsertMediaFile(context.Background(), &model.MediaFile{
		Path: filepath.Join(dir, "ABC-123.mp4"), LibraryID: libID,
		MetadataID: model.SomeID(id), Size: 1,
	}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet,
		"/api/metadata/"+strconv.FormatInt(id, 10)+"/cover", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("cover = %d %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/") {
		t.Fatalf("content type = %q", ct)
	}
	if !bytes.HasPrefix(w.Body.Bytes(), []byte("RIFF")) || !bytes.Contains(w.Body.Bytes()[:12], []byte("WEBP")) {
		t.Fatalf("cover 应为 WebP，前 12 字节 = %q", w.Body.Bytes()[:12])
	}

	// 第二次请求应命中缓存，不再读取媒体目录：删掉原图后仍能出图。
	if err := os.Remove(poster); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet,
		"/api/metadata/"+strconv.FormatInt(id, 10)+"/cover", nil))
	if w.Code != http.StatusOK || !bytes.HasPrefix(w.Body.Bytes(), []byte("RIFF")) {
		t.Fatalf("cached cover = %d %s", w.Code, w.Body.String())
	}
}

func TestCreateMetadataDuplicateReturnsConflict(t *testing.T) {
	_, handler := newTestServer(t)
	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/metadata", bytes.NewBufferString(body))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	w := post(`{"number":"ABC-123"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body.String())
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	// 同番号（归一化后）再建：创建语义下重复是冲突，不是成功。
	w = post(`{"number":"abc-123"}`)
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate create = %d %s", w.Code, w.Body.String())
	}
	var dup struct {
		Detail string `json:"detail"`
		ID     int64  `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &dup); err != nil {
		t.Fatal(err)
	}
	if dup.ID != created.ID || dup.Detail == "" {
		t.Fatalf("duplicate body = %+v, want id %d", dup, created.ID)
	}
}

func TestFavoriteSplitAndStudioEndpoints(t *testing.T) {
	s, handler := newTestServer(t)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	id, err := s.store.UpsertMetadata(context.Background(), &model.Metadata{
		Number: "API-001", Studio: "Prestige", Tags: model.StringList{"大胸"},
	})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/metadata/" + strconv.FormatInt(id, 10)

	// 收藏写进统一标签体系，详情用 favorite 布尔表达。
	if w := call(http.MethodPost, "/api/metadata/batch",
		`{"ids":[`+strconv.FormatInt(id, 10)+`],"action":"favorite"}`); w.Code != http.StatusOK {
		t.Fatalf("batch favorite = %d %s", w.Code, w.Body.String())
	}
	var detail struct {
		Item     model.Metadata `json:"item"`
		Favorite bool           `json:"favorite"`
	}
	w := call(http.MethodGet, base, "")
	if w.Code != http.StatusOK {
		t.Fatalf("detail = %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if !detail.Favorite {
		t.Fatalf("详情未返回收藏状态: %s", w.Body.String())
	}
	hasFavoriteTag := false
	for _, label := range detail.Item.Tags {
		if label == "favorite" {
			hasFavoriteTag = true
		}
	}
	if !hasFavoriteTag {
		t.Fatalf("收藏应作为普通标签返回: %v", detail.Item.Tags)
	}

	// 拆分：从源标签迁走别名与指定条目。
	var tagsPage struct {
		Items []model.Tag `json:"items"`
	}
	w = call(http.MethodGet, "/api/tags?q=%E5%A4%A7%E8%83%B8", "")
	if err := json.Unmarshal(w.Body.Bytes(), &tagsPage); err != nil || len(tagsPage.Items) == 0 {
		t.Fatalf("tag list = %s", w.Body.String())
	}
	sourceID := tagsPage.Items[0].ID
	w = call(http.MethodPost, "/api/tags/"+strconv.FormatInt(sourceID, 10)+"/split",
		`{"label_zh":"丰满","aliases":["大胸"],"metadata_ids":[`+strconv.FormatInt(id, 10)+`]}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("split = %d %s", w.Code, w.Body.String())
	}
	w = call(http.MethodGet, base, "")
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	hasSplit := false
	for _, label := range detail.Item.Tags {
		if label == "丰满" {
			hasSplit = true
		}
	}
	if !hasSplit {
		t.Fatalf("拆分后条目应带上新标签: %v", detail.Item.Tags)
	}

	// 厂牌注册表：条目写入时自动登记，列表带挂载数。
	var studios model.Page[model.Studio]
	w = call(http.MethodGet, "/api/studios", "")
	if w.Code != http.StatusOK {
		t.Fatalf("studios = %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &studios); err != nil {
		t.Fatal(err)
	}
	if studios.Total != 1 || len(studios.Items) != 1 || studios.Items[0].Name != "Prestige" {
		t.Fatalf("studios = %+v", studios)
	}
}

func TestBatchEndpointsRejectOversizedInput(t *testing.T) {
	_, handler := newTestServer(t)
	ids := make([]int64, maxBatchItems+1)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	for path, body := range map[string]string{
		"/api/metadata/batch":     `{"ids":` + mustJSON(t, ids) + `,"action":"favorite"}`,
		"/api/tasks/batch":        `{"task_ids":` + mustJSON(t, ids) + `,"action":"retry"}`,
		"/api/media/batch/delete": `{"ids":` + mustJSON(t, ids) + `}`,
	} {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s oversized = %d %s", path, w.Code, w.Body.String())
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
