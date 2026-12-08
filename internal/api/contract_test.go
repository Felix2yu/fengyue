package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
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
	taskID, err := s.enqueue("scan_library", map[string]any{"library_id": int64(9)}, 0)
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

func TestDeleteLibraryReportsCascadeCounts(t *testing.T) {
	s, handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/api/libraries",
		bytes.NewBufferString(`{"name":"m","root_path":"/media","move_mode":"copy"}`))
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
	if _, err := s.store.UpsertMediaFile(&model.MediaFile{
		Path: "/media/AAA-111.mp4", LibraryID: lib.ID, Size: 1,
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
