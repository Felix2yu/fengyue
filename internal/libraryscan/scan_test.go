package libraryscan

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

func TestDueRequiresActivityAndChange(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	root := filepath.Join(dir, "media")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(root, "ABC-123.mp4")
	if err := os.WriteFile(video, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	libID, err := st.CreateLibrary(context.Background(), &model.Library{Name: "movies", RootPath: root})
	if err != nil {
		t.Fatal(err)
	}
	lib, err := st.GetLibrary(context.Background(), libID)
	if err != nil {
		t.Fatal(err)
	}
	exts := map[string]bool{".mp4": true}

	// 没有活动标记时绝不检查目录，休眠盘保持休眠。
	if due, err := Due(context.Background(), st, *lib, exts); err != nil || due {
		t.Fatalf("无活动应跳过: due=%t err=%v", due, err)
	}

	if err := st.MarkLibraryActivity(context.Background(), libID); err != nil {
		t.Fatal(err)
	}
	if due, err := Due(context.Background(), st, *lib, exts); err != nil || !due {
		t.Fatalf("有活动且目录变化应放行: due=%t err=%v", due, err)
	}
	sig, err := Signature(root, exts)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.MarkLibraryChecked(context.Background(), libID, sig); err != nil {
		t.Fatal(err)
	}

	// 有活动但目录没变：只刷新检查时刻，不重复扫描。
	if err := st.MarkLibraryActivity(context.Background(), libID); err != nil {
		t.Fatal(err)
	}
	if due, err := Due(context.Background(), st, *lib, exts); err != nil || due {
		t.Fatalf("目录未变应跳过: due=%t err=%v", due, err)
	}

	if err := os.Remove(video); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkLibraryActivity(context.Background(), libID); err != nil {
		t.Fatal(err)
	}
	if due, err := Due(context.Background(), st, *lib, exts); err != nil || !due {
		t.Fatalf("文件删除后应放行: due=%t err=%v", due, err)
	}
}
