// Package backup 提供 SQLite 事务级一致快照，供 docker-db-auto-backup 调用。
package backup

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// Run 只读打开数据库，VACUUM INTO 临时文件后流式写到 stdout。
// 不初始化 schema、不创建数据文件；失败一律非 0 退出。
func Run(ctx context.Context, dbPath string, out io.Writer) error {
	if _, err := os.Stat(dbPath); err != nil {
		return fmt.Errorf("数据库不存在: %w", err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?mode=ro")
	if err != nil {
		return fmt.Errorf("只读打开数据库失败: %w", err)
	}
	defer db.Close()
	tmp, err := os.CreateTemp("", "fengyue-backup-*.db")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时备份文件失败: %w", err)
	}
	defer os.Remove(tmpPath)
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, tmpPath); err != nil {
		// 部分 SQLite 版本不接受参数化的 VACUUM INTO 目标，退回避错的字符串。
		escaped := strings.ReplaceAll(tmpPath, "'", "''")
		if _, err2 := db.ExecContext(ctx, `VACUUM INTO '`+escaped+`'`); err2 != nil {
			return fmt.Errorf("生成一致性快照失败: %w", err)
		}
	}
	f, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(out, f)
	return err
}
