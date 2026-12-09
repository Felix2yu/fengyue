// Package web 内嵌前端构建产物。dist/.gitkeep 保证新克隆也能编译。
package web

import (
	"embed"
	"io/fs"
	"log"
)

//go:embed all:dist
var embedded embed.FS

// FS 返回以 dist 为根的只读文件系统。
func FS() (fs.FS, error) {
	return fs.Sub(embedded, "dist")
}

// HasBuild 判断是否已同步前端产物（只有占位文件时为 false）。
func HasBuild() bool {
	f, err := embedded.Open("dist/index.html")
	if err != nil {
		return false
	}
	if err := f.Close(); err != nil {
		log.Printf("关闭前端入口失败: %v", err)
	}
	return true
}
