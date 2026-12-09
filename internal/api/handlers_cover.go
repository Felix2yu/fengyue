package api

import (
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Felix2yu/fengyue/internal/store"
)

// handleMetadataCover 优先返回已经落到本地的封面：资源缓存里的 URL，
// 或媒体文件旁边的 poster/thumb/folder 图。只有都没有时才重定向到远程代理，
// 避免「图片明明下载了，页面还在请求原站」导致断图。
func (s *Server) handleMetadataCover(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m, err := s.store.GetMetadata(r.Context(), id)
	if err != nil || m == nil {
		writeError(w, http.StatusNotFound, "条目不存在")
		return
	}

	thumbsDir, err := filepath.Abs(filepath.Join(s.cfg.DataDir, "thumbs"))
	if err != nil {
		// 解析失败时置空：coverPathAllowed 不会命中空目录，只会拒绝服务，不放大权限。
		log.Printf("解析缩略图目录失败: %v", err)
		thumbsDir = ""
	}
	// 缓存命中时只读数据盘，不触碰媒体库硬盘。
	if cached, err := s.store.GetThumbnail(r.Context(), m.ID); err == nil && cached != nil && cached.SourceKey == s.thumbnails.SourceKey(r.Context(), m) {
		if s.serveLocalImage(w, r, filepath.Join(s.cfg.DataDir, "thumbs", cached.FilePath), []string{thumbsDir}) {
			return
		}
	}

	urls := []string{}
	for _, candidate := range []string{m.ThumbURL, m.PosterURL} {
		if candidate != "" {
			urls = append(urls, candidate)
		}
	}
	if len(m.Fanart) > 0 && m.Fanart[0] != "" {
		urls = append(urls, m.Fanart[0])
	}
	resourceDir, err := filepath.Abs(filepath.Join(s.cfg.DataDir, "resources"))
	if err != nil {
		log.Printf("解析资源目录失败: %v", err)
		resourceDir = ""
	}
	sourcePaths := []string{}
	for _, raw := range urls {
		res, err := s.store.GetResource(r.Context(), raw)
		if err != nil || res == nil {
			continue
		}
		p := s.resources.LocalPath(res)
		if s.coverPathAllowed(p, []string{resourceDir}) {
			sourcePaths = append(sourcePaths, p)
		}
	}

	files, _, err := s.store.ListMediaFiles(r.Context(), store.MediaFilter{MetadataID: id, Limit: 50})
	if err == nil {
		// 媒体库可以在 SAFE_DIRS 之外；索引里的视频所在目录本身已是可信边界。
		mediaDirs := make([]string, 0, len(files))
		for _, f := range files {
			if abs, err := filepath.Abs(filepath.Dir(f.Path)); err == nil {
				mediaDirs = append(mediaDirs, abs)
			}
		}
		for _, f := range files {
			dir := filepath.Dir(f.Path)
			for _, name := range []string{
				"poster.jpg", "poster.jpeg", "poster.png", "poster.webp",
				"thumb.jpg", "thumb.jpeg", "thumb.png", "thumb.webp",
				"folder.jpg", "folder.png", "cover.jpg", "cover.png",
				"fanart.jpg", "fanart.png",
			} {
				p := filepath.Join(dir, name)
				if abs, err := filepath.Abs(p); err == nil && s.coverPathAllowed(abs, mediaDirs) {
					sourcePaths = append(sourcePaths, p)
				}
			}
			if err := s.store.MarkLibraryActivity(r.Context(), f.LibraryID); err != nil {
				log.Printf("标记媒体库 %d 活动失败: %v", f.LibraryID, err)
			}
		}
	}

	// 首次访问本地图片时生成 WebP 小图；之后所有请求都只命中数据盘。
	if len(sourcePaths) > 0 {
		th, err := s.thumbnails.Ensure(r.Context(), m, sourcePaths)
		if err == nil && s.serveLocalImage(w, r, filepath.Join(s.cfg.DataDir, "thumbs", th.FilePath), []string{thumbsDir}) {
			return
		}
	}

	// 远程兜底：带上原 URL，沿用 /api/proxy 的图片校验与按需缓存。
	if len(urls) > 0 {
		http.Redirect(w, r, "/api/proxy?url="+url.QueryEscape(urls[0]), http.StatusFound)
		return
	}
	writeError(w, http.StatusNotFound, "没有可用的封面")
}

// serveLocalImage 只在路径通过安全目录校验且确实是图片时输出文件。
func (s *Server) serveLocalImage(w http.ResponseWriter, r *http.Request, path string, trustedDirs []string) bool {
	abs, err := filepath.Abs(path)
	if err != nil || !s.coverPathAllowed(abs, trustedDirs) {
		return false
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	contentType := imageContentType(abs)
	if contentType == "" {
		return false
	}
	f, err := os.Open(abs)
	if err != nil {
		return false
	}
	defer f.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=300")
	http.ServeContent(w, r, filepath.Base(abs), info.ModTime(), f)
	return true
}

func (s *Server) coverPathAllowed(abs string, trustedDirs []string) bool {
	if s.pathAllowed(abs) {
		return true
	}
	for _, dir := range trustedDirs {
		if filepath.Clean(dir) == filepath.Dir(abs) {
			return true
		}
	}
	return false
}

func imageContentType(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	if c := mime.TypeByExtension(ext); strings.HasPrefix(c, "image/") {
		return c
	}
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	default:
		return ""
	}
}

func (s *Server) handleRefreshCover(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m, err := s.store.GetMetadata(r.Context(), id)
	if err != nil || m == nil {
		writeError(w, http.StatusNotFound, "条目不存在")
		return
	}
	if err := s.store.DeleteThumbnail(r.Context(), id); err != nil {
		s.internalError(w, "handleRefreshCover", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
