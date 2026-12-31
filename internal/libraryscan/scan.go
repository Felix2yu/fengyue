// Package libraryscan 提供低开销的目录指纹与活动判定。
// 只有应用先访问过媒体库磁盘（活动标记）且目录内容确实变化时才放行扫描，
// 定时器本身绝不读媒体库目录，避免唤醒休眠盘。
package libraryscan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
)

// Signature 只统计路径、大小与修改时间，不读文件内容。
// 隐藏目录不参与；媒体扩展名之外的文件跳过，避免字幕/封面改动误触发全库扫描。
func Signature(root string, exts map[string]bool) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	entries := []string{}
	err = filepath.WalkDir(abs, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if path != abs && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !exts[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(abs, path)
		if err != nil {
			return nil
		}
		entries = append(entries, fmt.Sprintf("%s|%d|%d", filepath.ToSlash(rel), info.Size(), info.ModTime().UnixNano()))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(entries)
	// 逐条写入哈希：省掉 Join 出的整串与转 []byte 的两份全量拷贝。
	h := sha256.New()
	for _, e := range entries {
		_, _ = io.WriteString(h, e)
		_, _ = io.WriteString(h, "\n")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Due 判断某个库是否「有活动且目录变化」。无活动标记时直接返回 false，
// 不访问文件系统；有标记但目录未变时只更新检查时刻。
func Due(ctx context.Context, st *store.Store, lib model.Library, exts map[string]bool) (bool, error) {
	state, err := st.GetLibraryScanState(ctx, lib.ID)
	if err != nil {
		return false, err
	}
	active, err := parse(state.LastActivityAt)
	if err != nil {
		return false, nil
	}
	checked, err := parse(state.LastCheckAt)
	if err != nil {
		checked = time.Time{}
	}
	if !active.After(checked) {
		return false, nil
	}
	signature, err := Signature(lib.RootPath, exts)
	if err != nil {
		return false, err
	}
	if signature == state.Signature {
		return false, st.MarkLibraryChecked(ctx, lib.ID, "")
	}
	// 指纹变化时先不改状态：由扫描任务成功后落新指纹，失败/入队失败不会被吞掉。
	return true, nil
}

func parse(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, fmt.Errorf("empty")
	}
	return time.Parse(time.RFC3339Nano, raw)
}
