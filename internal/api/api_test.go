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
