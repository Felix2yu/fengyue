package builtin

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type thePornDBScraper struct{}

func init() { Register(thePornDBScraper{}) }

type tpdbMedia struct {
	Full   string `json:"full"`
	Large  string `json:"large"`
	Medium string `json:"medium"`
	Small  string `json:"small"`
}

func (m *tpdbMedia) best() string {
	if m == nil {
		return ""
	}
	return firstNonEmpty(m.Full, m.Large, m.Medium, m.Small)
}

type tpdbRecord struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Type        string  `json:"type"`
	Slug        string  `json:"slug"`
	ExternalID  string  `json:"external_id"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
	Rating      float64 `json:"rating"`
	Image       string  `json:"image"`
	Poster      string  `json:"poster"`
	Site        struct {
		Name string `json:"name"`
	} `json:"site"`
	Performers []struct {
		Name string `json:"name"`
	} `json:"performers"`
	Tags []struct {
		Name string `json:"name"`
	} `json:"tags"`
	Directors []struct {
		Name string `json:"name"`
	} `json:"directors"`
	Posters    *tpdbMedia `json:"posters"`
	Background *tpdbMedia `json:"background"`
}

var tpdbDateRE = regexp.MustCompile(`(\d{4})-?(\d{2})-?(\d{2})`)

func (thePornDBScraper) Profile() Profile {
	return Profile{
		ID: "theporndb", Name: "ThePornDB", DefaultURL: "https://api.theporndb.net",
		Regions: []string{"western", "jp"},
	}
}

func (s thePornDBScraper) Fetch(ctx context.Context, q Query, c *Client) (map[string]any, error) {
	token := strings.TrimSpace(q.APIToken)
	if token == "" {
		return nil, nil // 未配置凭据不是失败，该来源只是未启用。
	}
	base := strings.TrimRight(firstNonEmpty(q.BaseURL, s.Profile().DefaultURL), "/")
	headers := map[string]string{
		"Authorization": "Bearer " + token,
		"Accept":        "application/json",
	}
	if q.Region == "western" {
		return fetchTPDBWestern(ctx, q, base, headers, c)
	}

	records := make([]tpdbRecord, 0)
	for _, endpoint := range tpdbEndpoints(q.ContentType) {
		target := base + "/" + endpoint + "?parse=" + url.QueryEscape(q.Number) + "&per_page=25"
		var response struct {
			Data []tpdbRecord `json:"data"`
		}
		if err := c.GetJSON(ctx, target, headers, &response); err != nil {
			return nil, err
		}
		records = append(records, response.Data...)
	}
	record := pickTPDB(records, q.Number)
	if record == nil {
		return nil, nil
	}
	return tpdbFields(record), nil
}

// fetchTPDBWestern 按 namer 的做法用 site.date.name 作为 parse 检索，
// 再按站点/日期/片名相似度在候选里挑最匹配的一部。
func fetchTPDBWestern(ctx context.Context, q Query, base string, headers map[string]string, c *Client) (map[string]any, error) {
	parse := westernParse(q)
	if parse == "" {
		return nil, nil
	}
	records := make([]tpdbRecord, 0)
	for _, endpoint := range []string{"scenes", "movies"} {
		target := base + "/" + endpoint + "?parse=" + url.QueryEscape(parse) + "&per_page=25"
		var response struct {
			Data []tpdbRecord `json:"data"`
		}
		if err := c.GetJSON(ctx, target, headers, &response); err != nil {
			return nil, err
		}
		records = append(records, response.Data...)
	}
	record := pickTPDBWestern(records, q)
	if record == nil {
		return nil, nil
	}
	return tpdbFields(record), nil
}

// westernParse 拼出站点 API 的检索串：site.YYYY.MM.DD.name。
func westernParse(q Query) string {
	name := strings.TrimSpace(firstNonEmpty(q.Name, q.Title))
	if name == "" {
		return ""
	}
	date := strings.ReplaceAll(strings.TrimSpace(q.ReleaseDate), "-", ".")
	site := strings.TrimSpace(q.Site)
	if site == "" && date == "" {
		return name
	}
	if site == "" {
		return date + "." + name
	}
	if date == "" {
		return site + "." + name
	}
	return site + "." + date + "." + name
}

func tpdbFields(record *tpdbRecord) map[string]any {
	actors := make([]string, 0, len(record.Performers))
	for _, p := range record.Performers {
		if strings.TrimSpace(p.Name) != "" {
			actors = append(actors, strings.TrimSpace(p.Name))
		}
	}
	tags := make([]string, 0, len(record.Tags))
	for _, t := range record.Tags {
		if strings.TrimSpace(t.Name) != "" {
			tags = append(tags, strings.TrimSpace(t.Name))
		}
	}
	directors := make([]string, 0, len(record.Directors))
	for _, d := range record.Directors {
		if strings.TrimSpace(d.Name) != "" {
			directors = append(directors, strings.TrimSpace(d.Name))
		}
	}

	poster := firstNonEmpty(record.Posters.best(), record.Poster, record.Image)
	thumb := ""
	if record.Background != nil {
		thumb = record.Background.Small
	}
	return map[string]any{
		"title":        record.Title,
		"release_date": record.Date,
		"studio":       record.Site.Name,
		"actors":       actors,
		"tags":         tags,
		"director":     directors,
		"plot":         record.Description,
		"poster_url":   poster,
		"thumb_url":    thumb,
		"score":        record.Rating,
		"score_max":    5.0,
	}
}

func tpdbEndpoints(contentType string) []string {
	switch contentType {
	case "censored", "amateur", "hentai":
		return []string{"jav"}
	case "uncensored", "chinese", "fc2":
		return []string{"scenes"}
	case "western":
		return []string{"movies", "scenes"}
	default:
		return []string{"scenes"}
	}
}

func pickTPDB(records []tpdbRecord, number string) *tpdbRecord {
	for i := range records {
		if records[i].ExternalID != "" && foldNumber(records[i].ExternalID) == foldNumber(number) {
			return &records[i]
		}
	}
	// 欧美日期号在站内用自己的键：按日期筛，只有唯一候选才认领。
	var matched *tpdbRecord
	for i := range records {
		m := tpdbDateRE.FindStringSubmatch(number)
		if len(m) == 4 {
			want := m[1] + "-" + m[2] + "-" + m[3]
			if records[i].Date == want {
				if matched != nil {
					return nil
				}
				matched = &records[i]
			}
		}
	}
	if matched != nil {
		return matched
	}
	if len(records) == 1 && numberMatch(records[0].ExternalID, number) > 0 {
		return &records[0]
	}
	return nil
}

// pickTPDBWestern 在候选里按站点、日期、片名相似度加权，最高分且过阈值才认领。
// 站点 API 的 parse 已是模糊检索，这里必须自己判重，否则会把同站同日另一部片认错。
func pickTPDBWestern(records []tpdbRecord, q Query) *tpdbRecord {
	wantSite := foldNumber(q.Site)
	wantDate := strings.TrimSpace(q.ReleaseDate)
	wantName := foldNumber(firstNonEmpty(q.Name, q.Title))
	best, bestScore := -1, 0.0
	for i := range records {
		record := &records[i]
		score := 0.0
		if wantSite != "" {
			site := foldNumber(record.Site.Name)
			if site != "" && (strings.Contains(site, wantSite) || strings.Contains(wantSite, site)) {
				score += 0.35
			}
		}
		switch dayGap(wantDate, record.Date) {
		case 0:
			score += 0.35
		case 1:
			score += 0.15
		}
		if wantName != "" {
			sim := 0.0
			targets := []string{foldNumber(record.Title)}
			for _, p := range record.Performers {
				targets = append(targets, foldNumber(p.Name))
			}
			combined := foldNumber(record.Title + " " + performerNames(record))
			targets = append(targets, combined)
			for _, target := range targets {
				if target == "" {
					continue
				}
				if r := similarity(wantName, target); r > sim {
					sim = r
				}
			}
			score += 0.6 * sim
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 || bestScore < 0.6 {
		return nil
	}
	return &records[best]
}

func performerNames(record *tpdbRecord) string {
	names := make([]string, 0, len(record.Performers))
	for _, p := range record.Performers {
		names = append(names, p.Name)
	}
	return strings.Join(names, " ")
}

// dayGap 返回两个 YYYY-MM-DD 日期相差的天数；任一侧不可解析时返回 -1。
func dayGap(a, b string) int {
	if a == "" || b == "" {
		return -1
	}
	x, err := time.Parse("2006-01-02", a)
	if err != nil {
		return -1
	}
	y, err := time.Parse("2006-01-02", b)
	if err != nil {
		return -1
	}
	diff := int(x.Sub(y).Hours() / 24)
	if diff < 0 {
		diff = -diff
	}
	return diff
}

// similarity 是 1 - 归一化编辑距离；两侧都为空时按 0 处理。
func similarity(a, b string) float64 {
	if a == "" || b == "" {
		return 0
	}
	if a == b {
		return 1
	}
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			curr[j] = minInt(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	dist := prev[len(rb)]
	maxLen := len(ra)
	if len(rb) > maxLen {
		maxLen = len(rb)
	}
	if maxLen == 0 {
		return 0
	}
	return 1 - float64(dist)/float64(maxLen)
}

func minInt(values ...int) int {
	best := values[0]
	for _, v := range values[1:] {
		if v < best {
			best = v
		}
	}
	return best
}
