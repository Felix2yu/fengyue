package builtin

import (
	"context"
	"net/url"
	"regexp"
	"strings"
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
	return Profile{ID: "theporndb", Name: "ThePornDB", DefaultURL: "https://api.theporndb.net"}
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
	}, nil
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
