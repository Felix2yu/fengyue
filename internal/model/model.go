// Package model 定义持久层与 API 共用的数据结构。
// JSON 列统一由 Scanner/Valuer 转换，避免业务层散落 json.Unmarshal。
package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
)

// StringList 是 JSON 数组列。
type StringList []string

func (s *StringList) Scan(src any) error {
	if src == nil {
		*s = StringList{}
		return nil
	}
	b, err := jsonBytes(src)
	if err != nil {
		return err
	}
	if len(b) == 0 {
		*s = StringList{}
		return nil
	}
	return json.Unmarshal(b, s)
}

func (s StringList) Value() (driver.Value, error) {
	if s == nil {
		s = StringList{}
	}
	b, err := json.Marshal(s)
	return string(b), err
}

// StringMap 是 {field: site} 形式的 JSON 对象列。
type StringMap map[string]string

func (m *StringMap) Scan(src any) error {
	if src == nil {
		*m = StringMap{}
		return nil
	}
	b, err := jsonBytes(src)
	if err != nil {
		return err
	}
	if len(b) == 0 {
		*m = StringMap{}
		return nil
	}
	return json.Unmarshal(b, m)
}

func (m StringMap) Value() (driver.Value, error) {
	if m == nil {
		m = StringMap{}
	}
	b, err := json.Marshal(m)
	return string(b), err
}

// JSONMap 是通用 JSON 对象列（评分等）。
type JSONMap map[string]any

func (m *JSONMap) Scan(src any) error {
	if src == nil {
		*m = JSONMap{}
		return nil
	}
	b, err := jsonBytes(src)
	if err != nil {
		return err
	}
	if len(b) == 0 {
		*m = JSONMap{}
		return nil
	}
	return json.Unmarshal(b, m)
}

func (m JSONMap) Value() (driver.Value, error) {
	if m == nil {
		m = JSONMap{}
	}
	b, err := json.Marshal(m)
	return string(b), err
}

// RawMap 保存每个来源站点的原始字段快照。
type RawMap map[string]map[string]any

func (m *RawMap) Scan(src any) error {
	if src == nil {
		*m = RawMap{}
		return nil
	}
	b, err := jsonBytes(src)
	if err != nil {
		return err
	}
	if len(b) == 0 {
		*m = RawMap{}
		return nil
	}
	return json.Unmarshal(b, m)
}

func (m RawMap) Value() (driver.Value, error) {
	if m == nil {
		m = RawMap{}
	}
	b, err := json.Marshal(m)
	return string(b), err
}

// OptID 是可空外键。
type OptID struct {
	ID    int64
	Valid bool
}

func SomeID(id int64) OptID { return OptID{ID: id, Valid: true} }
func NoID() OptID           { return OptID{} }
func (o *OptID) Scan(src any) error {
	if src == nil {
		*o = NoID()
		return nil
	}
	switch v := src.(type) {
	case int64:
		*o = SomeID(v)
	case float64:
		*o = SomeID(int64(v))
	case []byte:
		var n int64
		if _, err := fmt.Sscanf(string(v), "%d", &n); err != nil {
			return err
		}
		*o = SomeID(n)
	case string:
		var n int64
		if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
			return err
		}
		*o = SomeID(n)
	default:
		return fmt.Errorf("无法扫描 OptID: %T", src)
	}
	return nil
}
func (o OptID) Value() (driver.Value, error) {
	if !o.Valid {
		return nil, nil
	}
	return o.ID, nil
}
func (o OptID) MarshalJSON() ([]byte, error) {
	if !o.Valid {
		return []byte("null"), nil
	}
	return json.Marshal(o.ID)
}
func (o *OptID) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*o = NoID()
		return nil
	}
	var id int64
	if err := json.Unmarshal(b, &id); err != nil {
		return err
	}
	*o = SomeID(id)
	return nil
}

func jsonBytes(src any) ([]byte, error) {
	switch v := src.(type) {
	case string:
		return []byte(v), nil
	case []byte:
		return v, nil
	default:
		return nil, fmt.Errorf("无法扫描 JSON 列: %T", src)
	}
}

// 影片产地分区。日本按番号刮削，国产按文件名提取，欧美按站点+日期+片名的命名约定刮削。
const (
	RegionJP      = "jp"
	RegionCN      = "cn"
	RegionWestern = "western"
)

// Metadata 是番号级一等条目。内容类型在首次发现时落定，不随文件增删漂移。
// 国产与部分欧美片没有番号，改用 TitleKey 作为稳定去重键。
type Metadata struct {
	ID           int64      `json:"id"`
	Number       string     `json:"number"`
	TitleKey     string     `json:"title_key"`
	Region       string     `json:"region"`
	ContentType  string     `json:"content_type"`
	Title        string     `json:"title"`
	ReleaseDate  string     `json:"release_date"`
	Studio       string     `json:"studio"`
	Publisher    string     `json:"publisher"`
	Series       string     `json:"series"`
	Director     string     `json:"director"`
	Actors       StringList `json:"actors"`
	Tags         StringList `json:"tags"`
	Plot         string     `json:"plot"`
	PosterURL    string     `json:"poster_url"`
	ThumbURL     string     `json:"thumb_url"`
	Fanart       StringList `json:"fanart"`
	Scores       JSONMap    `json:"scores"`
	Raw          RawMap     `json:"raw,omitempty"`
	FieldSources StringMap  `json:"field_sources,omitempty"`
	LockedFields StringList `json:"locked_fields"`
	CreatedAt    string     `json:"created_at"`
	UpdatedAt    string     `json:"updated_at"`
}

// 标签状态：pending 是自动建档待审核，active 进入分类导航，hidden 只保留关联不导航。
const (
	TagStatusPending = "pending"
	TagStatusActive  = "active"
	TagStatusHidden  = "hidden"
)

// 关键词命中类型：tag 写入标签体系，studio/actor 写入条目的厂牌与演员字段。
const (
	KeywordKindTag    = "tag"
	KeywordKindStudio = "studio"
	KeywordKindActor  = "actor"
)

// Tag 是标签体系的规范词。别名不在这里落库，只在需要展示时带回。
type Tag struct {
	ID        int64      `json:"id"`
	Key       string     `json:"key"`
	LabelZH   string     `json:"label_zh"`
	LabelEN   string     `json:"label_en"`
	Scope     string     `json:"scope"`
	Status    string     `json:"status"`
	Aliases   StringList `json:"aliases"`
	Count     int        `json:"count"`
	CreatedAt string     `json:"created_at"`
	UpdatedAt string     `json:"updated_at"`
}

// KeywordHit 是一次文件名关键词命中的归一结果：Add 是统一后的写法，
// Remove 是应清掉的历史别名标签，避免同一语义挂多条。
type KeywordHit struct {
	Kind   string
	Add    string
	Remove []string
}

// CNKeyword 是国产文件名关键词归一表。
// 文件名命中 Keyword 或任一 Synonyms 时，按 Kind 写入标签、厂牌或演员。
type CNKeyword struct {
	ID        int64      `json:"id"`
	Keyword   string     `json:"keyword"`
	Kind      string     `json:"kind"`
	Synonyms  StringList `json:"synonyms"`
	Enabled   bool       `json:"enabled"`
	CreatedAt string     `json:"created_at"`
	UpdatedAt string     `json:"updated_at"`
}

// NormalizeKeywordKind 把外部输入收敛到三种命中类型，未知值按标签处理。
func NormalizeKeywordKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case KeywordKindStudio:
		return KeywordKindStudio
	case KeywordKindActor:
		return KeywordKindActor
	default:
		return KeywordKindTag
	}
}

// Actor 是从影片演员名单沉淀出的独立实体；作品通过 metadata_actors 关联。
type Actor struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Aliases      StringList `json:"aliases"`
	PosterURL    string     `json:"poster_url"`
	Bio          string     `json:"bio"`
	BirthDate    string     `json:"birth_date"`
	Gender       string     `json:"gender"`
	Raw          RawMap     `json:"raw,omitempty"`
	FieldSources StringMap  `json:"field_sources,omitempty"`
	LockedFields StringList `json:"locked_fields"`
	WorkCount    int        `json:"work_count"`
	UserTags     []UserTag  `json:"user_tags"`
	CreatedAt    string     `json:"created_at"`
	UpdatedAt    string     `json:"updated_at"`
	ScrapedAt    string     `json:"scraped_at"`
}

// Library 是一个根目录 + 一组整理模板 + 自动化级别。
// Region 在建库时指定，扫描与刮削都按它走，不再根据文件名猜产地。
type Library struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	RootPath       string     `json:"root_path"`
	TargetRoot     string     `json:"target_root"`
	Region         string     `json:"region"`
	Templates      StringMap  `json:"templates"`
	MoveMode       string     `json:"move_mode"`
	Automation     string     `json:"automation"`
	AutoOrganize   bool       `json:"auto_organize"`
	WriteNFO       bool       `json:"write_nfo"`
	CopyResources  bool       `json:"copy_resources"`
	SkipPatterns   StringList `json:"skip_patterns"`
	TrailerPattern string     `json:"trailer_pattern"`
	MinFileSize    int64      `json:"min_file_size"`
	SubtitleExts   StringList `json:"subtitle_extensions"`
	CreatedAt      string     `json:"created_at"`
	UpdatedAt      string     `json:"updated_at"`
	// FileCount / MetadataCount 只由列表接口填充，用于卡片展示库体量。
	FileCount     int `json:"file_count"`
	MetadataCount int `json:"metadata_count"`
}

// MediaFile 是磁盘视频的索引行。Number/Title 来自关联条目，便于文件页直接定位番号。
type MediaFile struct {
	ID                int64  `json:"id"`
	Path              string `json:"path"`
	LibraryID         int64  `json:"library_id"`
	MetadataID        OptID  `json:"metadata_id"`
	Number            string `json:"number"`
	TitleKey          string `json:"title_key"`
	Region            string `json:"region"`
	Title             string `json:"title"`
	Size              int64  `json:"size"`
	Definition        string `json:"definition"`
	Mosaic            string `json:"mosaic"`
	HasSubtitle       bool   `json:"has_subtitle"`
	HasSubtitleInName bool   `json:"has_subtitle_in_name"`
	Censored          bool   `json:"censored"`
	Uncensored        bool   `json:"uncensored"`
	CreatedAt         string `json:"created_at"`
	UpdatedAt         string `json:"updated_at"`
}

// Resource 是 URL 到本地文件的一等存储（按引用回收，不是 LRU）。
type Resource struct {
	URL         string  `json:"url"`
	FilePath    string  `json:"file_path"`
	MimeType    string  `json:"mime_type"`
	ContentHash string  `json:"content_hash"`
	Meta        JSONMap `json:"meta"`
	CreatedAt   string  `json:"created_at"`
}

// Task 是持久化任务队列中的一行。
type Task struct {
	ID         int64   `json:"id"`
	Type       string  `json:"type"`
	Status     string  `json:"status"`
	Priority   int     `json:"priority"`
	Attempts   int     `json:"attempts"`
	Payload    JSONMap `json:"payload,omitempty"`
	Result     JSONMap `json:"result,omitempty"`
	Error      string  `json:"error,omitempty"`
	ParentID   OptID   `json:"parent_id"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
	StartedAt  string  `json:"started_at,omitempty"`
	FinishedAt string  `json:"finished_at,omitempty"`
}

// TaskLog 是单任务叙事日志。
type TaskLog struct {
	ID     int64  `json:"id"`
	TaskID int64  `json:"task_id"`
	Level  string `json:"level"`
	Text   string `json:"text"`
	At     string `json:"at"`
}

// Feed 是远程 RSS/Atom 发现源。
type Feed struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	IntervalMin int    `json:"interval_min"`
	AutoScrape  bool   `json:"auto_scrape"`
	ContentType string `json:"content_type"`
	Enabled     bool   `json:"enabled"`
	LastFetch   string `json:"last_fetch,omitempty"`
	CreatedAt   string `json:"created_at"`
}

// FeedItem 记录某源曾见过的条目，供去重与历史检索。
type FeedItem struct {
	ID        int64  `json:"id"`
	FeedID    int64  `json:"feed_id"`
	ItemKey   string `json:"item_key"`
	Number    string `json:"number"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Published string `json:"published"`
	Scraped   bool   `json:"scraped"`
	CreatedAt string `json:"created_at"`
}

// Schedule 是 cron 触发器。
type Schedule struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Cron      string  `json:"cron"`
	TaskType  string  `json:"task_type"`
	Payload   JSONMap `json:"payload"`
	Enabled   bool    `json:"enabled"`
	NextRun   string  `json:"next_run,omitempty"`
	LastRun   string  `json:"last_run,omitempty"`
	CreatedAt string  `json:"created_at"`
}

// Comment 是用户对条目的 Markdown 评论。
type Comment struct {
	ID         int64  `json:"id"`
	MetadataID int64  `json:"metadata_id"`
	Body       string `json:"body"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// UserTag 是挂到演员上的规范标签摘要：ID 是标签 id，Name 是中文规范名。
type UserTag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Studio 是厂牌规范名与别名注册表；条目上的 studio 字段存规范名。
type Studio struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Aliases   StringList `json:"aliases"`
	Count     int        `json:"count"`
	CreatedAt string     `json:"created_at"`
	UpdatedAt string     `json:"updated_at"`
}

// Page 是统一的分页响应外壳。
type Page[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
}
