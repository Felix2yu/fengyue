package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/store"
	"github.com/Felix2yu/fengyue/internal/task"
)

func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cfg := config.Config{DataDir: filepath.Join(dir, "data"), Token: "off", TrustedOrigins: []string{}}
	engine := task.New(cfg, st)
	s, err := New(cfg, st, engine)
	if err != nil {
		t.Fatal(err)
	}
	return s, s.Handler()
}

func TestHealthAndAuthExempt(t *testing.T) {
	_, handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["status"] != "ok" {
		t.Fatalf("body = %s", w.Body.String())
	}
}

func TestLibraryAndMetadataRoutes(t *testing.T) {
	_, handler := newTestServer(t)
	createLibrary := `{"name":"movies","root_path":"/media","automation":"register","write_nfo":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/libraries", bytes.NewBufferString(createLibrary))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create library = %d %s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/metadata", bytes.NewBufferString(`{"number":"abc-123"}`))
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create metadata = %d %s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/metadata?search=abc", nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("list = %d %s", w.Code, w.Body.String())
	}
	var page struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Total != 1 {
		t.Fatalf("page = %s", w.Body.String())
	}

	req = httptest.NewRequest(http.MethodPatch, "/api/metadata/1", bytes.NewBufferString(`{"title":"标题"}`))
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("patch = %d %s", w.Code, w.Body.String())
	}
}

func TestTagAdminRoutes(t *testing.T) {
	_, handler := newTestServer(t)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	w := call(http.MethodPost, "/api/tags",
		`{"label_zh":"巨乳","label_en":"Big Tits","scope":"western","aliases":["big-tits"]}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("创建标签 = %d %s", w.Code, w.Body.String())
	}
	var created struct {
		ID      int64    `json:"id"`
		Status  string   `json:"status"`
		Aliases []string `json:"aliases"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.ID == 0 {
		t.Fatalf("创建回执 = %s", w.Body.String())
	}
	// 人工建档即已审核。
	if created.Status != "active" {
		t.Fatalf("新标签状态 = %q", created.Status)
	}
	w = call(http.MethodPost, "/api/tags", `{"label_zh":"大胸","scope":"western"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("创建第二个标签 = %d %s", w.Code, w.Body.String())
	}
	var second struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &second); err != nil || second.ID == 0 {
		t.Fatalf("第二个标签回执 = %s", w.Body.String())
	}
	// 合并：源标签名变成目标别名。
	w = call(http.MethodPost, "/api/tags/"+strconv.FormatInt(second.ID, 10)+"/merge",
		`{"target_id":`+strconv.FormatInt(created.ID, 10)+`}`)
	if w.Code != http.StatusOK {
		t.Fatalf("合并标签 = %d %s", w.Code, w.Body.String())
	}
	w = call(http.MethodGet, "/api/tags/"+strconv.FormatInt(created.ID, 10), "")
	var merged struct {
		Aliases []string `json:"aliases"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &merged); err != nil {
		t.Fatalf("读取标签 = %s", w.Body.String())
	}
	found := false
	for _, alias := range merged.Aliases {
		if alias == "大胸" {
			found = true
		}
	}
	if !found {
		t.Fatalf("合并后别名 = %v", merged.Aliases)
	}
	// 审核状态与别名增删。
	w = call(http.MethodPatch, "/api/tags/"+strconv.FormatInt(created.ID, 10), `{"status":"hidden"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("改状态 = %d %s", w.Code, w.Body.String())
	}
	w = call(http.MethodPost, "/api/tags/"+strconv.FormatInt(created.ID, 10)+"/aliases",
		`{"alias":"huge breasts","action":"attach"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("加别名 = %d %s", w.Code, w.Body.String())
	}
	w = call(http.MethodGet, "/api/tags?q=巨乳", "")
	var page struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Total != 1 {
		t.Fatalf("筛选标签 = %s", w.Body.String())
	}
	if w := call(http.MethodGet, "/api/tags/9999", ""); w.Code != http.StatusNotFound {
		t.Fatalf("不存在的标签 = %d", w.Code)
	}
}

func TestTagAdminValidation(t *testing.T) {
	_, handler := newTestServer(t)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	if w := call(http.MethodPost, "/api/tags", `{"label_zh":"  "}`); w.Code != http.StatusBadRequest {
		t.Fatalf("空中文名 = %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodPost, "/api/tags",
		`{"label_zh":"巨乳","scope":"western","aliases":["big-tits"]}`); w.Code != http.StatusCreated {
		t.Fatalf("创建标签 = %d %s", w.Code, w.Body.String())
	}
	// 同作用域重名与别名占用都要拒绝，避免解析出现二义性。
	if w := call(http.MethodPost, "/api/tags", `{"label_zh":"巨乳","scope":"western"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("重复标签 = %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodPost, "/api/tags",
		`{"label_zh":"丰满","scope":"western","aliases":["Big Tits"]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("别名冲突 = %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodPost, "/api/tags/1/merge", `{"target_id":1}`); w.Code != http.StatusBadRequest {
		t.Fatalf("自身合并 = %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodPatch, "/api/tags/1", `{"status":"whatever"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("非法状态 = %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodPost, "/api/tags/1/aliases", `{"alias":"  ","action":"attach"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("空别名 = %d %s", w.Code, w.Body.String())
	}
	// 删除别名后回执里不再包含它。
	w := call(http.MethodPost, "/api/tags/1/aliases", `{"alias":"big-tits","action":"detach"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("删除别名 = %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Aliases []string `json:"aliases"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("删除别名回执 = %s", w.Body.String())
	}
	for _, alias := range body.Aliases {
		if alias == "big-tits" {
			t.Fatalf("别名未删除: %v", body.Aliases)
		}
	}
	// 人工创建即 active，待审核筛选里不应出现。
	w = call(http.MethodGet, "/api/tags?status=pending", "")
	var page struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Total != 0 {
		t.Fatalf("待审核筛选 = %s", w.Body.String())
	}
}

func TestTokenAuth(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cfg := config.Config{DataDir: filepath.Join(dir, "data"), Token: "secret"}
	s, err := New(cfg, st, task.New(cfg, st))
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/status", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("auth status = %d", w.Code)
	}
	var status map[string]bool
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil || !status["auth_enabled"] {
		t.Fatalf("auth status body = %s", w.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/libraries", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized = %d", w.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/libraries", nil)
	req.Header.Set("Authorization", "Bearer secret")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("authorized = %d %s", w.Code, w.Body.String())
	}
}

func TestFilesListsSafeRootsAndSubdirectories(t *testing.T) {
	s, handler := newTestServer(t)
	rootA, rootB := t.TempDir(), t.TempDir()
	sub := filepath.Join(rootA, "影片")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootA, "note.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.cfg.SafeDirs = []string{rootA, rootB}

	req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("files = %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Path    string      `json:"path"`
		Roots   []string    `json:"roots"`
		Entries []fileEntry `json:"entries"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Roots) != 2 || body.Path != rootA {
		t.Fatalf("roots/path = %v / %s", body.Roots, body.Path)
	}
	dirs := make([]string, 0, 1)
	for _, entry := range body.Entries {
		if entry.IsDir {
			dirs = append(dirs, entry.Name)
		}
	}
	if len(dirs) != 1 || dirs[0] != "影片" {
		t.Fatalf("entries = %+v", body.Entries)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/files?path="+url.QueryEscape(sub), nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("browse subdir = %d %s", w.Code, w.Body.String())
	}
}

func TestLibraryMoveRequiresTargetRoot(t *testing.T) {
	s, handler := newTestServer(t)
	safeRoot := t.TempDir()
	s.cfg.SafeDirs = []string{safeRoot}
	target := filepath.Join(safeRoot, "organized")

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/libraries", bytes.NewBufferString(body))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	if w := post(`{"name":"m","root_path":"/media/in","move_mode":"move"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("missing target = %d %s", w.Code, w.Body.String())
	}
	if w := post(`{"name":"m","root_path":"/media/in","move_mode":"move","target_root":"/elsewhere"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("unsafe target = %d %s", w.Code, w.Body.String())
	}
	w := post(`{"name":"m","root_path":"/media/in","move_mode":"move","target_root":"` + target + `"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("valid target = %d %s", w.Code, w.Body.String())
	}
	var lib struct {
		TargetRoot string `json:"target_root"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &lib); err != nil || lib.TargetRoot != target {
		t.Fatalf("target_root = %q, %v", lib.TargetRoot, err)
	}

	// 复制到库再切回移动且未补目标位置时也必须拒绝。
	if w := post(`{"name":"c","root_path":"/media/copy","move_mode":"copy"}`); w.Code != http.StatusCreated {
		t.Fatalf("copy library = %d %s", w.Code, w.Body.String())
	}
	req := httptest.NewRequest(http.MethodPatch, "/api/libraries/2", bytes.NewBufferString(`{"move_mode":"move"}`))
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("patch to move without target = %d %s", w.Code, w.Body.String())
	}
}

func TestSPAFallbackKeepsDeepLink(t *testing.T) {
	s, handler := newTestServer(t)
	s.static = fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>fengyue</title>")},
	}
	for _, path := range []string{"/libraries", "/media", "/metadata?id=12"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s = %d", path, w.Code)
		}
		if !strings.Contains(w.Body.String(), "fengyue") {
			t.Fatalf("%s 未返回前端入口: %s", path, w.Body.String())
		}
	}
}
