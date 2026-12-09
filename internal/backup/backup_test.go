package backup

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Felix2yu/fengyue/internal/store"
)

func TestBackupSnapshot(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	st, err := store.Open(context.Background(), dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO metadata(number,content_type,title,created_at,updated_at) VALUES('ABC-123','censored','title','now','now')`); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Run(context.Background(), filepath.Join(dataDir, "fengyue.db"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "SQLite format 3\x00") {
		t.Fatalf("invalid snapshot header: %q", out.Bytes()[:16])
	}
	if !bytes.Contains(out.Bytes(), []byte("ABC-123")) {
		t.Fatal("snapshot missing record")
	}
}
