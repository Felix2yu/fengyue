// Package thumbnail 把封面压成小尺寸 WebP 存到数据目录。
// 读取片库列表时只需访问应用自己的数据盘，不再唤醒媒体库休眠盘。
package thumbnail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
	"github.com/deepteams/webp"
	"golang.org/x/image/draw"
)

const (
	maxWidth  = 320
	maxHeight = 480
	// maxSourceBytes 限制参与解码的源图大小，避免超大文件把内存打爆。
	maxSourceBytes = 32 << 20
)

type Service struct {
	store   *store.Store
	dataDir string
}

func New(st *store.Store, dataDir string) *Service {
	return &Service{store: st, dataDir: dataDir}
}

// SourceKey 只取-stable 的封面来源：远程 URL、关联文件路径与条目更新时间。
// 不能用 media_files.updated_at：每次扫描都会刷新它，会让缓存无谓失效。
func (s *Service) SourceKey(ctx context.Context, m *model.Metadata) string {
	files, _, err := s.store.ListMediaFiles(ctx, store.MediaFilter{MetadataID: m.ID, Limit: 200})
	if err != nil {
		// 查不到关联文件时按空集合参与指纹：缓存会失效重建，但不能静默吞错。
		log.Printf("读取条目 %d 的关联文件失败: %v", m.ID, err)
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	sort.Strings(paths)
	parts := []string{m.ThumbURL, m.PosterURL, strings.Join(m.Fanart, "\x00"), m.UpdatedAt,
		strings.Join(paths, "\x00")}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// Ensure 在缓存有效时直接返回；否则把第一个成功解码的源图压成 WebP 落盘。
// sourcePaths 由调用方按优先级给出，且必须已经通过安全目录校验。
func (s *Service) Ensure(ctx context.Context, m *model.Metadata, sourcePaths []string) (*store.Thumbnail, error) {
	key := s.SourceKey(ctx, m)
	if cached, err := s.store.GetThumbnail(ctx, m.ID); err != nil {
		return nil, err
	} else if cached != nil && cached.SourceKey == key {
		if _, err := os.Stat(s.path(cached.FilePath)); err == nil {
			return cached, nil
		}
	}

	for _, path := range sourcePaths {
		if path == "" {
			continue
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		// 先按大小过滤：封面图不会这么大，超限视为坏图/炸弹图直接跳过。
		if info, err := os.Stat(path); err != nil || info.Size() > maxSourceBytes {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		img, err := decode(data)
		if err != nil {
			continue
		}
		thumb, err := s.save(ctx, m.ID, key, resize(img))
		if err != nil {
			return nil, err
		}
		return thumb, nil
	}
	return nil, fmt.Errorf("没有可生成缩略图的本地图片")
}

func (s *Service) Refresh(ctx context.Context, m *model.Metadata, sourcePaths []string) (*store.Thumbnail, error) {
	if err := s.store.DeleteThumbnail(ctx, m.ID); err != nil {
		return nil, err
	}
	return s.Ensure(ctx, m, sourcePaths)
}

func (s *Service) path(name string) string {
	return filepath.Join(s.dataDir, "thumbs", name)
}

func (s *Service) save(ctx context.Context, metadataID int64, key string, img image.Image) (*store.Thumbnail, error) {
	dir := filepath.Join(s.dataDir, "thumbs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name := key[:2] + "/" + key[2:4] + "/" + key + ".webp"
	abs := s.path(name)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := webp.Encode(&buf, img, &webp.EncoderOptions{Quality: 72, Method: 4}); err != nil {
		return nil, err
	}
	tmp := abs + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, abs); err != nil {
		return nil, err
	}
	bounds := img.Bounds()
	th := &store.Thumbnail{
		MetadataID: metadataID, SourceKey: key, FilePath: name,
		MimeType: "image/webp", Width: bounds.Dx(), Height: bounds.Dy(),
	}
	if err := s.store.SaveThumbnail(ctx, th); err != nil {
		return nil, err
	}
	return th, nil
}

func decode(data []byte) (image.Image, error) {
	if len(data) > 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		img, err := webp.Decode(bytes.NewReader(data))
		return img, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

func resize(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	scale := float64(maxWidth) / float64(w)
	if hScale := float64(maxHeight) / float64(h); hScale < scale {
		scale = hScale
	}
	if scale >= 1 {
		return src
	}
	nw, nh := int(float64(w)*scale), int(float64(h)*scale)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

func init() {
	image.RegisterFormat("jpeg", "ÿØÿ", jpeg.Decode, jpeg.DecodeConfig)
	image.RegisterFormat("png", "\x89PNG\r\n\x1a\n", png.Decode, png.DecodeConfig)
	image.RegisterFormat("gif", "GIF8", gif.Decode, gif.DecodeConfig)
}
