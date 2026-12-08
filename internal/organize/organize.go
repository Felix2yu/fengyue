// Package organize 把元数据 + 路径模板落成 Emby/Jellyfin 可识别的 NFO 与图片。
package organize

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/Felix2yu/fengyue/internal/config"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/resource"
	"github.com/Felix2yu/fengyue/internal/store"
)

type Service struct {
	store     *store.Store
	resources *resource.Store
	safeDirs  []string
}

// New 接收冷配置的安全目录边界；省略参数时不做边界检查（兼容旧调用方）。
func New(st *store.Store, res *resource.Store, safeDirs ...string) *Service {
	return &Service{store: st, resources: res, safeDirs: append([]string(nil), safeDirs...)}
}

var tokenPattern = regexp.MustCompile(`\{([a-z_]+)\??\}`)
var optionalPattern = regexp.MustCompile(`\[([^\[\]]*)\]`)

// Render 渲染路径模板。可选组 [] 内变量全为空时整段丢弃。
// 组内只有字面量（无占位符）时按普通文本保留；这一条与前端预览 renderTemplate 严格一致。
func Render(tpl string, fields map[string]string) string {
	tpl = optionalPattern.ReplaceAllStringFunc(tpl, func(group string) string {
		inner := strings.TrimSuffix(strings.TrimPrefix(group, "["), "]")
		matches := tokenPattern.FindAllStringSubmatch(inner, -1)
		if len(matches) == 0 {
			return inner
		}
		for _, m := range matches {
			if fields[strings.TrimSuffix(m[1], "?")] != "" {
				return inner
			}
		}
		return ""
	})
	return tokenPattern.ReplaceAllStringFunc(tpl, func(token string) string {
		name := tokenPattern.FindStringSubmatch(token)[1]
		name = strings.TrimSuffix(name, "?")
		value := fields[name]
		if value == "" || value == "Unknown" {
			if strings.HasSuffix(token, "?}") {
				return ""
			}
			return "Unknown"
		}
		return value
	})
}

// Organize 整理单个媒体文件，返回本次落盘产物。
func (s *Service) Organize(ctx context.Context, mediaFileID int64, log func(string)) (model.JSONMap, error) {
	result := model.JSONMap{}
	f, err := s.store.GetMediaFile(mediaFileID)
	if err != nil || f == nil {
		return result, fmt.Errorf("媒体文件不存在: %d", mediaFileID)
	}
	m, err := s.store.GetMetadata(f.MetadataID.ID)
	if err != nil || m == nil {
		return result, fmt.Errorf("媒体文件未绑定元数据: %d", f.ID)
	}
	lib, err := s.store.GetLibrary(f.LibraryID)
	if err != nil || lib == nil {
		return result, fmt.Errorf("媒体库不存在: %d", f.LibraryID)
	}
	cfg, err := s.store.GetSettings()
	if err != nil {
		return result, err
	}
	templates := map[string]string{}
	for k, v := range cfg.DefaultTemplates {
		templates[k] = v
	}
	for k, v := range lib.Templates {
		if v != "" {
			templates[k] = v
		}
	}
	fields := map[string]string{
		"number":       m.Number,
		"ext":          filepath.Ext(f.Path),
		"title":        m.Title,
		"actor":        first(m.Actors),
		"studio":       m.Studio,
		"year":         yearOf(m.ReleaseDate),
		"content_type": m.ContentType,
		"definition":   f.Definition,
		"mosaic":       mosaicLabel(f, m),
		"cd":           "",
		"sub":          "",
	}
	if f.HasSubtitle {
		fields["sub"] = "中字"
	}
	if m := regexp.MustCompile(`(?i)(?:cd|part)\s*(\d)`).FindStringSubmatch(f.Path); len(m) > 1 {
		fields["cd"] = "cd" + m[1]
	}
	for k := range fields {
		if k == "number" {
			continue
		}
		fields[k] = sanitize(fields[k])
	}
	root, err := s.targetRoot(lib)
	if err != nil {
		return result, err
	}
	videoRel := safePath(Render(templates["video"], fields))
	target := filepath.Join(root, videoRel)
	if err := ensureInside(root, target); err != nil {
		return result, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return result, fmt.Errorf("创建目标目录失败: %w", err)
	}
	moved, err := placeFile(f.Path, target, lib.MoveMode)
	if err != nil {
		return result, err
	}
	result["video"] = moved
	log(fmt.Sprintf("视频落盘: %s -> %s", f.Path, moved))
	if moved != f.Path && lib.MoveMode == "move" && !samePath(f.Path, moved) {
		if err := os.Remove(f.Path); err != nil && !os.IsNotExist(err) {
			return result, err
		}
	}
	if lib.WriteNFO {
		nfo := filepath.Join(root, safePath(Render(templates["nfo"], fields)))
		if err := os.MkdirAll(filepath.Dir(nfo), 0o755); err != nil {
			return result, err
		}
		if err := os.WriteFile(nfo, []byte(buildNFO(m)), 0o644); err != nil {
			return result, fmt.Errorf("写 NFO 失败: %w", err)
		}
		result["nfo"] = nfo
	}
	if lib.CopyResources {
		poster := firstNonEmpty(m.PosterURL, m.ThumbURL)
		if poster != "" {
			res, err := s.resources.Acquire(ctx, poster)
			if err != nil {
				log(fmt.Sprintf("海报跳过: %v", err))
			} else if res != nil {
				p := filepath.Join(root, safePath(Render(templates["poster"], fields)))
				if err := copyResource(s.resources.LocalPath(res), p); err != nil {
					return result, err
				}
				result["poster"] = p
			}
		}
		if len(m.Fanart) > 0 {
			res, err := s.resources.Acquire(ctx, m.Fanart[0])
			if err != nil {
				log(fmt.Sprintf("剧照跳过: %v", err))
			} else if res != nil {
				p := filepath.Join(root, safePath(Render(templates["fanart"], fields)))
				if err := copyResource(s.resources.LocalPath(res), p); err != nil {
					return result, err
				}
				result["fanart"] = p
			}
		}
	}
	if moved != f.Path {
		if err := s.store.UpdateMediaPath(f.ID, moved); err != nil {
			return result, err
		}
	}
	return result, nil
}

// targetRoot 返回本次整理真正落盘的根目录：优先使用库中登记的整理目标位置。
func (s *Service) targetRoot(lib *model.Library) (string, error) {
	raw := strings.TrimSpace(lib.TargetRoot)
	if raw == "" {
		if lib.MoveMode == "move" {
			return "", fmt.Errorf("媒体库「%s」未配置移动目标位置，无法整理", lib.Name)
		}
		raw = lib.RootPath
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	if len(s.safeDirs) > 0 && !config.IsPathAllowed(s.safeDirs, abs) {
		return "", fmt.Errorf("整理目标位置不在安全目录内: %s", abs)
	}
	return abs, nil
}

func placeFile(src, dst, mode string) (string, error) {
	if samePath(src, dst) {
		return src, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	switch mode {
	case "copy":
		return dst, copyFile(src, dst)
	case "hardlink":
		return dst, os.Link(src, dst)
	case "symlink":
		return dst, os.Symlink(src, dst)
	default:
		// move：目标常位于另一个挂载点，跨设备时退化为复制 + 删除源文件。
		if err := os.Rename(src, dst); err != nil {
			if !errors.Is(err, syscall.EXDEV) {
				return "", err
			}
			if err := copyFile(src, dst); err != nil {
				return "", err
			}
		}
		return dst, nil
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func copyResource(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return copyFile(src, dst)
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	return err1 == nil && err2 == nil && aa == bb
}

func ensureInside(root, target string) error {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("整理路径逃逸出媒体库: %s", target)
	}
	return nil
}

func safePath(p string) string {
	parts := strings.Split(filepath.ToSlash(p), "/")
	for i := range parts {
		if parts[i] == "." || parts[i] == ".." {
			parts[i] = "Unknown"
			continue
		}
		parts[i] = strings.TrimRight(parts[i], " ")
	}
	return filepath.FromSlash(strings.Join(parts, "/"))
}

func sanitize(v string) string {
	v = strings.NewReplacer("/", "_", "\\", "_", "\x00", "").Replace(v)
	return strings.TrimSpace(v)
}

func first(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func yearOf(date string) string {
	if len(date) >= 4 {
		return date[:4]
	}
	return ""
}

func mosaicLabel(f *model.MediaFile, m *model.Metadata) string {
	switch f.Mosaic {
	case "crack":
		return "破解"
	case "leak":
		return "流出"
	case "uncensored":
		return "无码"
	case "censored":
		return "有码"
	}
	switch m.ContentType {
	case "uncensored":
		return "无码"
	case "censored":
		return "有码"
	default:
		return ""
	}
}

func buildNFO(m *model.Metadata) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<movie>\n")
	writeTag(&b, "title", m.Title)
	writeTag(&b, "originaltitle", m.Number)
	writeTag(&b, "id", m.Number)
	writeTag(&b, "releasedate", m.ReleaseDate)
	writeTag(&b, "studio", m.Studio)
	writeTag(&b, "plot", m.Plot)
	writeTag(&b, "mpaa", "")
	for _, a := range m.Actors {
		b.WriteString(fmt.Sprintf("  <actor><name>%s</name></actor>\n", html.EscapeString(a)))
	}
	for _, t := range m.Tags {
		b.WriteString(fmt.Sprintf("  <tag>%s</tag>\n", html.EscapeString(t)))
	}
	if m.PosterURL != "" {
		b.WriteString(fmt.Sprintf("  <thumb aspect=\"poster\">%s</thumb>\n", html.EscapeString(m.PosterURL)))
	}
	for _, fanart := range m.Fanart {
		b.WriteString(fmt.Sprintf("  <thumb aspect=\"fanart\">%s</thumb>\n", html.EscapeString(fanart)))
	}
	b.WriteString("</movie>\n")
	return b.String()
}

func writeTag(b *strings.Builder, name, value string) {
	if value != "" {
		fmt.Fprintf(b, "  <%s>%s</%s>\n", name, html.EscapeString(value), name)
	}
}
