package model

const (
	FieldTitle       = "title"
	FieldReleaseDate = "release_date"
	FieldStudio      = "studio"
	FieldPublisher   = "publisher"
	FieldSeries      = "series"
	FieldDirector    = "director"
	FieldActors      = "actors"
	FieldTags        = "tags"
	FieldPlot        = "plot"
	FieldPoster      = "poster_url"
	FieldThumb       = "thumb_url"
	FieldFanart      = "fanart"
	FieldScore       = "score"
)

// EditableFields 是可锁、可手动编辑的字段全集。
var EditableFields = []string{
	FieldTitle, FieldReleaseDate, FieldStudio, FieldPublisher, FieldSeries,
	FieldDirector, FieldActors, FieldTags, FieldPlot, FieldPoster, FieldThumb,
	FieldFanart, FieldScore,
}

func (m *Metadata) IsLocked(field string) bool {
	for _, locked := range m.LockedFields {
		if locked == field {
			return true
		}
	}
	return false
}

func (m *Metadata) lockField(field string) {
	for _, locked := range m.LockedFields {
		if locked == field {
			return
		}
	}
	m.LockedFields = append(m.LockedFields, field)
}

// ApplyFields 把聚合结果写入条目。
// manual=true 时忽略锁并把本次写入的字段加锁；auto 写入跳过锁定字段。
// sources 是字段名到站点 ID 的映射，只记录单源字段的出处。
func (m *Metadata) ApplyFields(fields map[string]any, sources StringMap, manual bool) []string {
	changed := make([]string, 0, len(fields))
	for _, field := range EditableFields {
		value, exists := fields[field]
		if !exists {
			continue
		}
		// 自动聚合不写空值（没抓到 ≠ 清空）；manual 编辑必须允许显式清空，
		// 否则用户把输入框清掉保存会静默无效、原值原样回来。
		if !manual && Empty(value) {
			continue
		}
		if !manual && m.IsLocked(field) {
			continue
		}
		setField(m, field, value)
		if sources != nil {
			if site := sources[field]; site != "" {
				if m.FieldSources == nil {
					m.FieldSources = StringMap{}
				}
				m.FieldSources[field] = site
			}
		}
		if manual {
			m.lockField(field)
		}
		changed = append(changed, field)
	}
	return changed
}

func setField(m *Metadata, field string, value any) {
	switch field {
	case FieldTitle:
		m.Title = String(value)
	case FieldReleaseDate:
		m.ReleaseDate = String(value)
	case FieldStudio:
		m.Studio = String(value)
	case FieldPublisher:
		m.Publisher = String(value)
	case FieldSeries:
		m.Series = String(value)
	case FieldDirector:
		m.Director = String(value)
	case FieldActors:
		m.Actors = List(value)
	case FieldTags:
		m.Tags = List(value)
	case FieldPlot:
		m.Plot = String(value)
	case FieldPoster:
		m.PosterURL = String(value)
	case FieldThumb:
		m.ThumbURL = String(value)
	case FieldFanart:
		m.Fanart = List(value)
	case FieldScore:
		if m.Scores == nil {
			m.Scores = JSONMap{}
		}
		m.Scores["primary"] = value
	}
}

// SetLocks 整体替换锁定字段集合。
func (m *Metadata) SetLocks(fields []string) {
	m.LockedFields = append(StringList{}, fields...)
}
