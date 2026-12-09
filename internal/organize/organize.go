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
var cdPartPattern = regexp.MustCompile(`(?i)(?:cd|part)\s*(\d)`)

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
	f, err := s.store.GetMediaFile(ctx, mediaFileID)
	if err != nil || f == nil {
		return result, fmt.Errorf("媒体文件不存在: %d", mediaFileID)
	}
	m, err := s.store.GetMetadata(ctx, f.MetadataID.ID)
	if err != nil || m == nil {
		return result, fmt.Errorf("媒体文件未绑定元数据: %d", f.ID)
	}
	lib, err := s.store.GetLibrary(ctx, f.LibraryID)
	if err != nil || lib == nil {
		return result, fmt.Errorf("媒体库不存在: %d", f.LibraryID)
	}
	cfg, err := s.store.GetSettings(ctx)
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
	// 无番号条目（国产/欧美）用标题兜底，否则默认模板会落到 Unknown 目录。
	number := m.Number
	if number == "" {
		number = sanitize(m.Title)
	}
	fields := map[string]string{
		"number":       number,
		"region":       m.Region,
		"title_key":    m.TitleKey,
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
	if mm := cdPartPattern.FindStringSubmatch(f.Path); len(mm) > 1 {
		fields["cd"] = "cd" + mm[1]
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
	target, err := renderTarget(root, templates["video"], fields)
	if err != nil {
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
	// 文件落盘成功后立刻更新索引路径：NFO/海报写失败时也不能让 DB 停在旧路径，
	// 否则下次扫描会把已搬走的文件当「消失」回收掉索引。
	if moved != f.Path {
		if err := s.store.UpdateMediaPath(ctx, f.ID, moved); err != nil {
			return result, fmt.Errorf("更新媒体路径失败: %w", err)
		}
	}
	if lib.WriteNFO {
		nfo, err := renderTarget(root, templates["nfo"], fields)
		if err != nil {
			return result, err
		}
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
				p, err := renderTarget(root, templates["poster"], fields)
				if err != nil {
					return result, err
				}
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
				p, err := renderTarget(root, templates["fanart"], fields)
				if err != nil {
					return result, err
				}
				if err := copyResource(s.resources.LocalPath(res), p); err != nil {
					return result, err
				}
				result["fanart"] = p
			}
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
	// 同名目标一律不覆盖：两个文件渲染到同一路径时宁可报错，
	// 也不能让 os.Rename / os.Create 悄悄抹掉已落盘的文件字节。
	if _, err := os.Stat(dst); err == nil {
		if _, srcErr := os.Stat(src); os.IsNotExist(srcErr) {
			return dst, nil // 源已不存在：视为此前已落盘（崩溃后重跑），保持幂等
		}
		return "", fmt.Errorf("目标已存在，拒绝覆盖: %s", dst)
	} else if !os.IsNotExist(err) {
		return "", err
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
	// 先写临时文件再改名：中途失败不留半截目标，重试不会被「目标已存在」挡住。
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		return errors.Join(err, out.Close())
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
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

// renderTarget 渲染路径模板并解析为 root 下的绝对目标，视频/NFO/海报/剧照
// 四类产物统一经过逃逸校验，避免只有视频路径有兜底。
func renderTarget(root, tpl string, fields map[string]string) (string, error) {
	target := filepath.Join(root, safePath(Render(tpl, fields)))
	if target == filepath.Clean(root) {
		return "", fmt.Errorf("路径模板渲染为空: %q", tpl)
	}
	if err := ensureInside(root, target); err != nil {
		return "", err
	}
	return target, nil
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
		// 先裁掉尾部空格再判「..」，防止 ".. " 绕过后被 Join 清成上级目录。
		parts[i] = strings.TrimRight(parts[i], " ")
		if parts[i] == "." || parts[i] == ".." {
			parts[i] = "Unknown"
		}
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
	writeTag(&b, "originaltitle", firstNonEmpty(m.Number, m.Title))
	writeTag(&b, "id", firstNonEmpty(m.Number, m.TitleKey))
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
