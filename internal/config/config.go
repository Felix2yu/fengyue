// Package config 管理冷配置（环境变量）与热配置（数据库 settings 行）。
// 冷配置绑定进程级路径与安全边界；热配置每次任务执行前重新读取，改完立即生效。
package config

import (
	"encoding/json"
	"fmt"
	"github.com/Felix2yu/fengyue/internal/apperr"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"
)

// Source 是一个可配置元数据来源。file 类型读取目录内 JSON，http 类型请求 JSON API。
// 两类来源共享字段映射，因此在 Docker 中无需内置站点爬虫即可保留多源择优行为。
type Source struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Type         string            `json:"type"`
	Enabled      bool              `json:"enabled"`
	ContentTypes []string          `json:"content_types"`
	URLTemplate  string            `json:"url_template,omitempty"`
	BaseURL      string            `json:"base_url,omitempty"`
	Directory    string            `json:"directory,omitempty"`
	Fields       map[string]string `json:"fields"`
	Headers      map[string]string `json:"headers,omitempty"`
	Cookies      map[string]string `json:"cookies,omitempty"`
	APIToken     string            `json:"api_token,omitempty"`
	TimeoutSec   int               `json:"timeout_sec,omitempty"`
}

// DefaultUserAgent 是最终兜底 UA，只在既没有显式配置、也读不到 CDP 浏览器 UA 时使用。
// 它不随容器升级而更新，因此默认行为是「跟随 CDP 浏览器」，而不是长期固定这个版本号。
const DefaultUserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

// UserAgentAuto 是「跟随 CDP 浏览器真实 UA」的显式写法；留空等价于 auto。
const UserAgentAuto = "auto"

var runtimeUserAgent atomic.Pointer[string]

// SetRuntimeUserAgent 记录从 CDP 浏览器实测到的 UA。
// 由刮削层在读取热配置后写入，供资源下载与订阅拉取复用，避免三处各算一套。
func SetRuntimeUserAgent(ua string) {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		runtimeUserAgent.Store(nil)
		return
	}
	runtimeUserAgent.Store(&ua)
}

// RuntimeUserAgent 返回最近一次实测到的浏览器 UA，未知时为空。
func RuntimeUserAgent() string {
	if p := runtimeUserAgent.Load(); p != nil {
		return *p
	}
	return ""
}

// ScrapingSettings 控制刮削与资源下载。
type ScrapingSettings struct {
	DownloadPoster bool   `json:"download_poster"`
	DownloadFanart bool   `json:"download_fanart"`
	UseCache       bool   `json:"use_cache"`
	Concurrency    int    `json:"concurrency"`
	TimeoutSec     int    `json:"timeout_sec"`
	AutoOrganize   bool   `json:"auto_organize"`
	UserAgent      string `json:"user_agent"`
}

// ResolveUserAgent 返回本次出站请求应使用的 UA：
// 显式配置优先；留空或 auto 时跟随 CDP 浏览器实测值；都没有才用内置兜底。
func (s ScrapingSettings) ResolveUserAgent() string {
	ua := strings.TrimSpace(s.UserAgent)
	if ua != "" && !strings.EqualFold(ua, UserAgentAuto) {
		return ua
	}
	if runtime := RuntimeUserAgent(); runtime != "" {
		return runtime
	}
	return DefaultUserAgent
}

// WorkerSettings 控制任务队列消费。
type WorkerSettings struct {
	Concurrency int `json:"concurrency"`
	PollMS      int `json:"poll_ms"`
}

// FeatureTags 按名称锚定的功能标签。
type FeatureTags struct {
	Favorite string `json:"favorite"`
}

// Settings 是可经 PATCH /api/config 热更新的全部行为参数。
type Settings struct {
	Sources          []Source            `json:"sources"`
	ContentRoutes    map[string][]string `json:"content_routes"`
	FieldPriority    map[string][]string `json:"field_priority"`
	FieldBlacklist   map[string][]string `json:"field_blacklist"`
	Scraping         ScrapingSettings    `json:"scraping"`
	Worker           WorkerSettings      `json:"worker"`
	FeatureTags      FeatureTags         `json:"feature_tags"`
	MediaExtensions  []string            `json:"media_extensions"`
	SubtitleExts     []string            `json:"subtitle_extensions"`
	DefaultTemplates map[string]string   `json:"default_templates"`
}

// MaxWorkerConcurrency 限制 worker 并发上限，防止误配置拉起海量 goroutine。
const MaxWorkerConcurrency = 64

// DefaultSettings 返回带内置本地文件来源的默认热配置。
func DefaultSettings() Settings {
	return Settings{
		Sources: []Source{
			{
				ID:      "local",
				Name:    "本地 JSON 来源",
				Type:    "file",
				Enabled: true,
				Fields: map[string]string{
					"title":        "title",
					"release_date": "release_date",
					"studio":       "studio",
					"publisher":    "publisher",
					"series":       "series",
					"director":     "director",
					"actors":       "actors",
					"tags":         "tags",
					"plot":         "plot",
					"poster_url":   "poster_url",
					"thumb_url":    "thumb_url",
					"fanart":       "fanart",
					"score":        "score",
				},
				Directory: "sources",
			},
			{ID: "javbus", Name: "JavBus", Type: "builtin", Enabled: true},
			{ID: "javdb", Name: "JavDB", Type: "builtin", Enabled: true},
			{ID: "dmm", Name: "DMM", Type: "builtin", Enabled: true},
			{ID: "mgstage", Name: "MGStage", Type: "builtin", Enabled: true},
			{ID: "theporndb", Name: "ThePornDB", Type: "builtin", Enabled: false},
			{ID: "airav", Name: "Airav", Type: "builtin", Enabled: true},
			{ID: "avbase", Name: "AVBase", Type: "builtin", Enabled: true},
			{ID: "avsox", Name: "AVSOX", Type: "builtin", Enabled: true},
			{ID: "caribbeancom", Name: "CaribbeanCom", Type: "builtin", Enabled: true},
			{ID: "c0930", Name: "C0930", Type: "builtin", Enabled: true},
			{ID: "dahlia", Name: "DAHLIA", Type: "builtin", Enabled: true},
			{ID: "faleno", Name: "FALENO", Type: "builtin", Enabled: true},
			{ID: "fc2", Name: "FC2", Type: "builtin", Enabled: true},
			{ID: "fc2club", Name: "FC2Club", Type: "builtin", Enabled: true},
			{ID: "fc2ppvdb", Name: "FC2PPVDB", Type: "builtin", Enabled: true},
			{ID: "freejavbt", Name: "FreeJavBT", Type: "builtin", Enabled: true},
			{ID: "getchu", Name: "Getchu", Type: "builtin", Enabled: true},
			{ID: "giga", Name: "GIGA", Type: "builtin", Enabled: true},
			{ID: "h0930", Name: "H0930", Type: "builtin", Enabled: true},
			{ID: "h4610", Name: "H4610", Type: "builtin", Enabled: true},
			{ID: "heyzo", Name: "HEYZO", Type: "builtin", Enabled: true},
			{ID: "iqqtv", Name: "IQQTV", Type: "builtin", Enabled: true},
			{ID: "jav321", Name: "JAV321", Type: "builtin", Enabled: true},
			{ID: "javlibrary", Name: "JAVLibrary", Type: "builtin", Enabled: true},
			{ID: "kin8", Name: "KIN8", Type: "builtin", Enabled: true},
			{ID: "muramura", Name: "Muramura", Type: "builtin", Enabled: true},
			{ID: "official", Name: "Official", Type: "builtin", Enabled: true},
			{ID: "onepondo", Name: "1Pondo", Type: "builtin", Enabled: true},
			{ID: "pacopacomama", Name: "PacoPacoMama", Type: "builtin", Enabled: true},
			{ID: "prestige", Name: "PRESTIGE", Type: "builtin", Enabled: true},
			{ID: "tenmusume", Name: "10musume", Type: "builtin", Enabled: true},
			{ID: "xcity", Name: "XCity", Type: "builtin", Enabled: true},
		},
		ContentRoutes:  map[string][]string{},
		FieldPriority:  map[string][]string{},
		FieldBlacklist: map[string][]string{},
		Scraping: ScrapingSettings{
			DownloadPoster: true,
			DownloadFanart: true,
			UseCache:       true,
			Concurrency:    4,
			TimeoutSec:     20,
			UserAgent:      "", // 留空 = 跟随 CDP 浏览器真实 UA
		},
		Worker:          WorkerSettings{Concurrency: 2, PollMS: 300},
		FeatureTags:     FeatureTags{Favorite: "favorite"},
		MediaExtensions: []string{".mp4", ".mkv", ".avi", ".mov", ".m4v", ".ts", ".wmv", ".flv"},
		SubtitleExts:    []string{".srt", ".ass", ".ssa", ".sub", ".vtt"},
		DefaultTemplates: map[string]string{
			"video":  "{studio}/{number}/{number}{cd?}{ext}",
			"nfo":    "{studio}/{number}/{number}.nfo",
			"poster": "{studio}/{number}/poster.jpg",
			"fanart": "{studio}/{number}/fanart.jpg",
			"thumb":  "{studio}/{number}/thumb.jpg",
		},
	}
}

// DecodeSettings 以默认值为底解析热配置，缺字段回退默认。
func DecodeSettings(b []byte) (Settings, error) {
	s := DefaultSettings()
	if len(b) > 0 {
		if err := json.Unmarshal(b, &s); err != nil {
			return Settings{}, apperr.New("设置项格式不正确，请检查后重试")
		}
	}
	s.Normalize()
	return s, nil
}

// Normalize 修正缺省值与越界值。
func (s *Settings) Normalize() {
	if s.ContentRoutes == nil {
		s.ContentRoutes = map[string][]string{}
	}
	if s.FieldPriority == nil {
		s.FieldPriority = map[string][]string{}
	}
	if s.FieldBlacklist == nil {
		s.FieldBlacklist = map[string][]string{}
	}
	if s.DefaultTemplates == nil {
		s.DefaultTemplates = DefaultSettings().DefaultTemplates
	}
	if s.MediaExtensions == nil || len(s.MediaExtensions) == 0 {
		s.MediaExtensions = DefaultSettings().MediaExtensions
	}
	if s.SubtitleExts == nil {
		s.SubtitleExts = DefaultSettings().SubtitleExts
	}
	if s.FeatureTags.Favorite == "" {
		s.FeatureTags.Favorite = "favorite"
	}
	if s.Scraping.Concurrency < 1 {
		s.Scraping.Concurrency = 4
	}
	if s.Scraping.TimeoutSec < 1 {
		s.Scraping.TimeoutSec = 20
	}
	// 老配置没有 user_agent 字段时保持为空，语义是「跟随 CDP 浏览器」；
	// 直接填默认值会把旧版本号永久固化，浏览器容器升级后反而不一致。
	if s.Worker.Concurrency < 1 {
		s.Worker.Concurrency = 2
	}
	if s.Worker.Concurrency > MaxWorkerConcurrency {
		s.Worker.Concurrency = MaxWorkerConcurrency
	}
	if s.Worker.PollMS < 50 {
		s.Worker.PollMS = 300
	}
	for i := range s.Sources {
		if s.Sources[i].Fields == nil {
			s.Sources[i].Fields = map[string]string{}
		}
		if s.Sources[i].ID == "" {
			s.Sources[i].ID = fmt.Sprintf("source%d", i+1)
		}
		if s.Sources[i].TimeoutSec <= 0 {
			s.Sources[i].TimeoutSec = s.Scraping.TimeoutSec
		}
	}
}

// Config 是进程级冷配置。
type Config struct {
	Addr           string
	DataDir        string
	Token          string
	ImageToken     string
	SafeDirs       []string
	LogLevel       string
	TrustedOrigins []string
	CDPURL         string
}

// Load 从 FENGYUE_* 环境变量读取冷配置。
func Load() (Config, error) {
	dataDir := os.Getenv("FENGYUE_DATA_DIR")
	if dataDir == "" {
		dataDir = filepath.Join(".", "data")
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return Config{}, fmt.Errorf("解析数据目录失败: %w", err)
	}
	c := Config{
		Addr:       envOr("FENGYUE_ADDR", ":8787"),
		DataDir:    abs,
		Token:      os.Getenv("FENGYUE_TOKEN"),
		ImageToken: os.Getenv("FENGYUE_IMAGE_TOKEN"),
		LogLevel:   envOr("FENGYUE_LOG_LEVEL", "info"),
		CDPURL:     strings.TrimSpace(os.Getenv("FENGYUE_CDP_URL")),
	}
	c.SafeDirs = splitList(envOr("FENGYUE_SAFE_DIRS", abs))
	c.TrustedOrigins = splitList(envOr("FENGYUE_TRUSTED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173"))
	if _, err := strconv.Atoi(c.Addr); err == nil {
		c.Addr = ":" + c.Addr
	}
	return c, nil
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func splitList(v string) []string {
	// FENGYUE_SAFE_DIRS 约定用空格或逗号分隔（见 .env.example / README），
	// 只按逗号切会把 "/app/data /media" 当成单个不存在的路径。
	parts := strings.FieldsFunc(v, func(r rune) bool {
		return r == ',' || unicode.IsSpace(r)
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// IsPathAllowed 判断绝对路径是否落在安全目录内。ALLOW_ALL 关闭边界；
// 空列表视为无边界，供尚未注入冷配置的测试与内嵌调用方使用。
func IsPathAllowed(safeDirs []string, abs string) bool {
	if len(safeDirs) == 0 {
		return true
	}
	if len(safeDirs) == 1 && safeDirs[0] == "ALLOW_ALL" {
		return true
	}
	for _, dir := range safeDirs {
		if dir == "ALLOW_ALL" {
			continue
		}
		root, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(root, abs)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
