package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/store"
	"github.com/Felix2yu/fengyue/internal/task"
)

func newTestServer(t *testing.T) (*Server, http.Handler) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "data"))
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
	st, err := store.Open(filepath.Join(dir, "data"))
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
