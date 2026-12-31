package task

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Felix2yu/fengyue/internal/libraryscan"
	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/parsing"
	"github.com/Felix2yu/fengyue/internal/scrape"
)

func (e *Engine) handleScan(ctx context.Context, t *model.Task, log func(string)) (model.JSONMap, error) {
	cfg, err := e.store.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	result := model.JSONMap{"files": 0, "new": 0, "queued": 0, "tagged": 0, "skipped": 0, "missing": 0, "errors": []string{}}
	failures := []string{}
	var libs []model.Library
	if id := intField(t.Payload, "library_id"); id > 0 {
		lib, err := e.store.GetLibrary(ctx, id)
		if err != nil || lib == nil {
			return result, fmt.Errorf("媒体库不存在: %d", id)
		}
		libs = []model.Library{*lib}
	} else {
		libs, err = e.store.ListLibraries(ctx)
		if err != nil {
			return result, err
		}
	}
	exts := map[string]bool{}
	for _, ext := range cfg.MediaExtensions {
		exts[strings.ToLower(ext)] = true
	}
	scanned := 0
	for _, lib := range libs {
		root, err := filepath.Abs(lib.RootPath)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: 根目录无法解析 (%v)", lib.Name, err))
			log(fmt.Sprintf("跳过媒体库 %s: %v", lib.Name, err))
			continue
		}
		if stat, err := os.Stat(root); err != nil || !stat.IsDir() {
			failures = append(failures, fmt.Sprintf("%s: 根目录不可读 (%s)", lib.Name, root))
			log(fmt.Sprintf("跳过媒体库 %s: 根目录不可读 %s", lib.Name, root))
			continue
		}
		skips := compilePatterns(lib.SkipPatterns, func(err error) {
			log(fmt.Sprintf("媒体库 %s：%s（该跳过规则失效）", lib.Name, err))
		})
		// 国产库每次扫描都套用关键词库：新增/改名关键词后重扫即可补齐标签。
		var cnKeywords []model.CNKeyword
		if parsing.NormalizeRegion(lib.Region) == model.RegionCN {
			cnKeywords, err = e.store.ListCNKeywords(ctx, true)
			if err != nil {
				failures = append(failures, fmt.Sprintf("%s: 读取国产关键词失败 (%v)", lib.Name, err))
				log(fmt.Sprintf("媒体库 %s：读取国产关键词失败 %v", lib.Name, err))
				cnKeywords = nil
			}
		}
		var trailer *regexp.Regexp
		if tr, trErr := compilePattern(lib.TrailerPattern); trErr != nil {
			log(fmt.Sprintf("媒体库 %s：%s（预告片规则失效）", lib.Name, trErr))
		} else {
			trailer = tr
		}
		log(fmt.Sprintf("扫描媒体库: %s", root))
		present := map[string]bool{}
		truncated := false
		err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err() // 停机/超时时及时中断遍历
			}
			if walkErr != nil {
				// 读不到的子树不会进入 present：必须记为「遍历不完整」，
				// 否则回收逻辑会把仍然存在的文件当成已消失删掉索引。
				truncated = true
				return nil
			}
			if entry.IsDir() {
				if strings.HasPrefix(entry.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !exts[strings.ToLower(filepath.Ext(entry.Name()))] {
				return nil
			}
			// 先登记「磁盘上确实存在」，再做筛选判断：被规则跳过的文件仍应保住索引。
			present[path] = true
			if matchesAny(skips, entry.Name()) || (trailer != nil && trailer.MatchString(entry.Name())) {
				result["skipped"] = result["skipped"].(int) + 1
				return nil
			}
			stat, err := entry.Info()
			if err != nil {
				return nil
			}
			if lib.MinFileSize > 0 && stat.Size() < lib.MinFileSize {
				result["skipped"] = result["skipped"].(int) + 1
				return nil
			}
			info := parsing.ParsePath(path, cfg.SubtitleExts, lib.Region)
			region := info.Region
			if region == "" {
				region = model.RegionJP
			}
			// 日本片必须有番号；国产与欧美片没有番号，靠标题键识别。
			if info.Number == "" && info.TitleKey == "" {
				result["skipped"] = result["skipped"].(int) + 1
				return nil
			}
			var m *model.Metadata
			if info.Number != "" {
				m, err = e.store.GetMetadataByNumber(ctx, info.Number)
			} else {
				m, err = e.store.GetMetadataByTitleKey(ctx, info.TitleKey)
			}
			if err != nil {
				return err
			}
			isNew := m == nil
			if isNew {
				contentType := info.ContentType
				if contentType == "unknown" {
					contentType = parsing.DetectContentType(info.Number, path)
				}
				m = &model.Metadata{
					Number: info.Number, TitleKey: info.TitleKey, Region: region,
					ContentType: contentType, Title: info.Title,
					Actors: info.Actors, Tags: info.Tags,
				}
				// 欧美命名里的站点与日期是刮削锚点，先落到条目上，重新刮削时不必再解析文件名。
				if region == model.RegionWestern {
					m.Studio, m.ReleaseDate = info.Site, info.ReleaseDate
				}
				if _, err := e.store.UpsertMetadata(ctx, m); err != nil {
					return err
				}
			} else if m.Region != region {
				// 片区是媒体库属性：库改了片区后重新扫描，条目跟随对齐。
				if err := e.store.SetMetadataRegion(ctx, m.ID, region); err != nil {
					return err
				}
				m.Region = region
			}
			f := &model.MediaFile{
				Path: path, LibraryID: lib.ID, MetadataID: model.SomeID(m.ID), Size: stat.Size(),
				Definition: info.Definition, Mosaic: info.Mosaic,
				HasSubtitle: info.HasSubtitle, HasSubtitleInName: info.HasSubtitleInName,
			}
			if id, err := e.store.UpsertMediaFile(ctx, f); err != nil {
				return err
			} else {
				f.ID = id
			}
			result["files"] = result["files"].(int) + 1
			if isNew {
				result["new"] = result["new"].(int) + 1
			}
			if len(cnKeywords) > 0 {
				hits := parsing.MatchKeywords(entry.Name(), cnKeywords)
				if len(hits) > 0 {
					changed, err := e.store.ApplyKeywordHits(ctx, m.ID, hits)
					if err != nil {
						failures = append(failures, fmt.Sprintf("%s: 关键词归一失败 (%v)", path, err))
						log(fmt.Sprintf("关键词归一失败 %s: %v", path, err))
					} else if changed {
						result["tagged"] = result["tagged"].(int) + 1
					}
				}
			}
			if lib.Automation != "scrape" || len(m.Raw) > 0 {
				return nil
			}
			// 国产片没有外部元数据源，扫描即完成建档。
			if region == model.RegionCN {
				return nil
			}
			// 欧美片必须能从文件名解析出站点与日期，否则刮削无从下手。
			if region == model.RegionWestern && (info.Site == "" || info.ReleaseDate == "") {
				log(fmt.Sprintf("跳过刮削 %s: 欧美文件名缺少站点或日期", path))
				return nil
			}
			if _, err := e.Enqueue(ctx, "scrape", map[string]any{
				"number": info.Number, "title_key": m.TitleKey, "region": region,
				"content_type": m.ContentType, "site": info.Site,
				"release_date": info.ReleaseDate, "name": info.Name, "media_file_id": f.ID,
			}, 1, model.NoID()); err != nil {
				log(fmt.Sprintf("刮削入队失败 %s: %v", path, err))
			} else {
				result["queued"] = result["queued"].(int) + 1
			}
			return nil
		})
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: 遍历中断 (%v)", lib.Name, err))
			log(fmt.Sprintf("媒体库 %s 遍历中断，跳过回收: %v", lib.Name, err))
			continue
		}
		if truncated {
			failures = append(failures, fmt.Sprintf("%s: 部分目录不可读，已跳过索引回收", lib.Name))
			log(fmt.Sprintf("媒体库 %s 存在不可读目录，跳过本次索引回收与指纹落盘", lib.Name))
			scanned++
			continue
		}
		// 目录遍历完整结束后才回收：半途失败时删除索引会误伤仍然存在的文件。
		rows, err := e.store.ListMediaPathRows(ctx, lib.ID)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: 读取索引失败 (%v)", lib.Name, err))
			log(fmt.Sprintf("媒体库 %s 读取索引失败: %v", lib.Name, err))
			continue
		}
		stale := []int64{}
		for _, row := range rows {
			if present[row.Path] {
				continue
			}
			// 当前配置不认的后缀不动：临时调整 media_extensions 不该顺手清掉索引。
			if !exts[strings.ToLower(filepath.Ext(row.Path))] {
				continue
			}
			stale = append(stale, row.ID)
		}
		if len(stale) > 0 {
			removed, err := e.store.DeleteMediaFiles(ctx, stale)
			if err != nil {
				failures = append(failures, fmt.Sprintf("%s: 回收索引失败 (%v)", lib.Name, err))
				log(fmt.Sprintf("媒体库 %s 回收索引失败: %v", lib.Name, err))
				continue
			}
			result["missing"] = result["missing"].(int) + removed
			log(fmt.Sprintf("回收已消失文件的索引: %d 条", removed))
		}
		// 扫描完成后落指纹；下一次计划任务据此判断目录是否真的变动。
		if sig, err := libraryscan.Signature(root, exts); err == nil {
			if err := e.store.MarkLibraryChecked(ctx, lib.ID, sig); err != nil {
				log(fmt.Sprintf("保存媒体库 %s 指纹失败: %v", lib.Name, err))
			}
		}
		scanned++
	}
	result["errors"] = failures
	if scanned == 0 && len(failures) > 0 {
		return result, fmt.Errorf("%s", strings.Join(failures, "; "))
	}
	return result, nil
}

func (e *Engine) handleScrape(ctx context.Context, t *model.Task, log func(string)) (model.JSONMap, error) {
	cfg, err := e.store.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	req := scrape.Request{
		Number:      stringField(t.Payload, "number"),
		Region:      stringField(t.Payload, "region"),
		ContentType: stringField(t.Payload, "content_type"),
		TitleKey:    stringField(t.Payload, "title_key"),
		Site:        stringField(t.Payload, "site"),
		ReleaseDate: stringField(t.Payload, "release_date"),
		Name:        stringField(t.Payload, "name"),
	}
	mediaFileID := intField(t.Payload, "media_file_id")
	if (req.Number == "" && req.TitleKey == "") && mediaFileID > 0 {
		f, err := e.store.GetMediaFile(ctx, mediaFileID)
		if err != nil || f == nil {
			return nil, fmt.Errorf("媒体文件不存在: %d", mediaFileID)
		}
		m, err := e.store.GetMetadata(ctx, f.MetadataID.ID)
		if err == nil && m != nil {
			req.Number, req.TitleKey = m.Number, m.TitleKey
			if req.Region == "" {
				req.Region = m.Region
			}
			if req.Name == "" {
				req.Name = m.Title
			}
		}
	}
	if req.Number == "" && req.TitleKey == "" {
		return nil, fmt.Errorf("刮削任务缺少番号或标题键")
	}
	var m *model.Metadata
	if req.Number != "" {
		m, err = e.store.GetMetadataByNumber(ctx, req.Number)
	} else {
		m, err = e.store.GetMetadataByTitleKey(ctx, req.TitleKey)
	}
	if err != nil {
		return nil, err
	}
	if m != nil {
		if req.Region == "" {
			req.Region = m.Region
		}
		if req.Number == "" {
			req.Number = m.Number
		}
	} else {
		// 产地由媒体库给出；老任务没有携带时按日本处理，不再从文件名猜。
		if req.Region == "" {
			req.Region = model.RegionJP
		}
		if req.ContentType == "" {
			req.ContentType = parsing.DetectContentType(req.Number, "")
		}
	}
	if req.Region == "" {
		req.Region = model.RegionJP
	}
	// 国产片没有外部元数据来源：文件名已经给出演员与关键词，这里视为无需刮削。
	if req.Region == model.RegionCN {
		log("国产条目无需外部刮削")
		return model.JSONMap{
			"number": req.Number, "title_key": req.TitleKey, "region": model.RegionCN,
			"sites": 0, "fields": 0, "sources_ok": 0, "sources_missed": 0, "sources_failed": 0,
			"complete": true, "missing": []string{},
		}, nil
	}
	if m == nil {
		m = &model.Metadata{
			Number: req.Number, TitleKey: req.TitleKey, Region: req.Region,
			ContentType: req.ContentType, Title: req.Name,
		}
	}
	if req.Name == "" {
		req.Name = m.Title
	}
	// 欧美刮削依赖站点与日期；重刮时优先用条目上已有的值补齐。
	if req.Region == model.RegionWestern {
		if req.Site == "" {
			req.Site = m.Studio
		}
		if req.ReleaseDate == "" {
			req.ReleaseDate = m.ReleaseDate
		}
	}
	useCache := cfg.Scraping.UseCache
	if _, exists := t.Payload["use_cache"]; exists {
		useCache = boolField(t.Payload, "use_cache")
	}
	label := req.Number
	if label == "" {
		label = m.Title
	}
	if label == "" {
		label = req.TitleKey
	}
	log(fmt.Sprintf("刮削 %s（产地=%s 缓存=%t）", label, req.Region, useCache))
	// 缓存判定必须在合并本轮 raw 之前完成，否则「本轮有产出」会掩盖「本轮其实没抓到字段」。
	hadCache := useCache && len(m.Raw) > 0
	results := e.scraper.FetchAll(ctx, req, useCache, m.Raw)
	fields, sources, raw, scores := scrape.Aggregate(results, cfg, req.Region, m.ContentType)
	for site, data := range raw {
		if m.Raw == nil {
			m.Raw = model.RawMap{}
		}
		m.Raw[site] = data
	}
	m.ApplyFields(fields, sources, false)
	// 评分按站点分别落库；人工改过（字段已锁）时保留 primary，不让重新刮削抹掉。
	if len(scores) > 0 {
		preserved, keep := m.Scores["primary"], m.IsLocked(model.FieldScore)
		m.Scores = scores
		if keep && !model.Empty(preserved) {
			m.Scores["primary"] = preserved
		}
	}
	if _, err := e.store.UpsertMetadata(ctx, m); err != nil {
		return nil, err
	}
	for _, r := range results {
		if r.Err != nil {
			log(fmt.Sprintf("来源 %s 失败: %v", r.SiteID, r.Err))
		}
	}
	if cfg.Scraping.DownloadPoster && m.PosterURL != "" {
		if _, err := e.resources.Acquire(ctx, m.PosterURL); err != nil {
			log(fmt.Sprintf("海报本地化失败: %v", err))
		}
	}
	// 片库网格用的是 thumb_url；它不落本地就等于断图，这里与海报同等对待。
	if cfg.Scraping.DownloadPoster && m.ThumbURL != "" && m.ThumbURL != m.PosterURL {
		if _, err := e.resources.AcquireImage(ctx, m.ThumbURL); err != nil {
			log(fmt.Sprintf("缩略图本地化失败: %v", err))
		}
	}
	if cfg.Scraping.DownloadFanart {
		for _, u := range m.Fanart {
			if _, err := e.resources.Acquire(ctx, u); err != nil {
				log(fmt.Sprintf("剧照本地化失败: %v", err))
			}
		}
	}
	if cfg.Scraping.AutoOrganize && mediaFileID > 0 {
		f, err := e.store.GetMediaFile(ctx, mediaFileID)
		if err == nil && f != nil {
			lib, err := e.store.GetLibrary(ctx, f.LibraryID)
			if err == nil && lib != nil && lib.AutoOrganize {
				if _, err := e.Enqueue(ctx, "organize", map[string]any{"media_file_id": mediaFileID}, 1, model.SomeID(t.ID)); err != nil {
					log(fmt.Sprintf("自动整理入队失败: %v", err))
				}
			}
		}
	}
	errs := []string{}
	sourcesOK, sourcesMissed := 0, 0
	for _, r := range results {
		switch {
		case r.Err != nil:
			errs = append(errs, r.SiteID+": "+r.Err.Error())
		case len(r.Fields) > 0:
			sourcesOK++
		default:
			sourcesMissed++
		}
	}
	quality := scrape.AssessCompleteness(m)
	summary := model.JSONMap{
		"number": req.Number, "title_key": m.TitleKey, "region": req.Region,
		"sites": len(results), "fields": len(fields),
		"metadata_id": m.ID, "errors": errs,
		// 把来源成败与字段完整度都写进结果：仅凭 errors 为空无法判断这轮到底抓到了什么。
		"sources_ok": sourcesOK, "sources_missed": sourcesMissed, "sources_failed": len(errs),
		"complete": quality.Complete, "missing": quality.Missing,
	}
	// 来源全部报错时本轮没有任何产出，必须记失败，不能让旧数据把它伪装成成功。
	if len(results) > 0 && len(errs) == len(results) {
		return summary, fmt.Errorf("全部 %d 个来源抓取失败: %s", len(errs), strings.Join(errs, "; "))
	}
	// 缓存命中时本轮可以跳过全部来源；没有缓存兜底却一个字段都没拿到，同样算失败。
	if len(fields) == 0 && !hadCache {
		if len(results) == 0 {
			return summary, fmt.Errorf("没有可用的启用来源")
		}
		return summary, fmt.Errorf("全部 %d 个来源均未取得 %s 的元数据", len(results), label)
	}
	// 拿到数据但关键字段（标题/封面等）不全时，落为「不完整」而不是成功。
	if !quality.Complete {
		return summary, &incompleteError{Missing: quality.Missing}
	}
	return summary, nil
}

// incompleteError 表示刮削有产出但关键字段缺失。它不是硬失败：
// 任务终态应落为 partial，让界面能直接提示「不完整」而不是笼统地显示成功。
type incompleteError struct {
	Missing []string
}

func (e *incompleteError) Error() string {
	return "刮削结果不完整，缺少: " + strings.Join(e.Missing, "、")
}

func (e *Engine) handleOrganize(ctx context.Context, t *model.Task, log func(string)) (model.JSONMap, error) {
	id := intField(t.Payload, "media_file_id")
	if id <= 0 {
		return nil, fmt.Errorf("整理任务缺少 media_file_id")
	}
	return e.organizer.Organize(ctx, id, log)
}

func (e *Engine) handleActorScrape(ctx context.Context, t *model.Task, log func(string)) (model.JSONMap, error) {
	id := intField(t.Payload, "actor_id")
	if id <= 0 {
		return nil, fmt.Errorf("演员刮削任务缺少 actor_id")
	}
	a, err := e.store.GetActor(ctx, id)
	if err != nil || a == nil {
		return nil, fmt.Errorf("演员不存在: %d", id)
	}
	cfg, err := e.store.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	log(fmt.Sprintf("刮削演员 %s", a.Name))
	results := e.scraper.FetchActor(ctx, a.Name)
	raw := model.RawMap{}
	fields := map[string]any{}
	sources := model.StringMap{}
	order := append([]string{}, cfg.FieldPriority["actors"]...)
	scores := map[string]int{}
	for _, r := range results {
		if r.Err == nil && r.Fields != nil {
			raw[r.SiteID] = r.Fields
		}
	}
	for _, r := range results {
		if r.Err != nil || r.Fields == nil {
			continue
		}
		scores[r.SiteID] = len(r.Fields)
		for key, value := range r.Fields {
			if key == "aliases" || key == "poster_url" || key == "bio" ||
				key == "birth_date" || key == "gender" {
				if _, exists := fields[key]; !exists {
					fields[key] = value
					sources[key] = r.SiteID
				}
			}
		}
	}
	if len(order) == 0 {
		for site := range scores {
			order = append(order, site)
		}
		sort.Slice(order, func(i, j int) bool { return scores[order[i]] > scores[order[j]] })
	}
	// 按配置的站点顺序覆盖：后写的站点优先级更高。
	for _, site := range order {
		r, ok := findResult(results, site)
		if !ok || r.Fields == nil {
			continue
		}
		for key, value := range r.Fields {
			if key == "aliases" || key == "poster_url" || key == "bio" ||
				key == "birth_date" || key == "gender" {
				fields[key] = value
				sources[key] = site
			}
		}
	}
	for _, r := range results {
		if r.Err != nil {
			log(fmt.Sprintf("来源 %s 失败: %v", r.SiteID, r.Err))
		}
	}
	// 名字是 actor 表的唯一键，刮削不得改名，否则会落出新行而不是更新当前演员。
	if v, ok := fields["aliases"]; ok {
		a.Aliases = model.List(v)
	}
	if v, ok := fields["poster_url"]; ok {
		a.PosterURL = model.String(v)
	}
	if v, ok := fields["bio"]; ok {
		a.Bio = model.String(v)
	}
	if v, ok := fields["birth_date"]; ok {
		a.BirthDate = model.String(v)
	}
	if v, ok := fields["gender"]; ok {
		a.Gender = model.String(v)
	}
	a.Raw = raw
	a.FieldSources = sources
	a.ScrapedAt = time.Now().UTC().Format(time.RFC3339)
	if err := e.store.UpsertActor(ctx, a, fields, sources); err != nil {
		return nil, err
	}
	if a.PosterURL != "" {
		if _, err := e.resources.AcquireImage(ctx, a.PosterURL); err != nil {
			log(fmt.Sprintf("演员海报本地化失败: %v", err))
		}
	}
	return model.JSONMap{
		"actor_id": a.ID, "name": a.Name, "sites": len(results),
		"fields": len(fields),
	}, nil
}

func findResult(results []scrape.Result, site string) (scrape.Result, bool) {
	for _, r := range results {
		if r.SiteID == site {
			return r, true
		}
	}
	return scrape.Result{}, false
}

func (e *Engine) handleFeedFetch(ctx context.Context, t *model.Task, log func(string)) (model.JSONMap, error) {
	total := model.JSONMap{"new": 0, "duplicate": 0, "queued": 0, "skipped": 0, "feeds": 0}
	var feeds []model.Feed
	if id := intField(t.Payload, "feed_id"); id > 0 {
		f, err := e.store.GetFeed(ctx, id)
		if err != nil || f == nil {
			return total, fmt.Errorf("订阅源不存在: %d", id)
		}
		feeds = []model.Feed{*f}
	} else {
		all, err := e.store.ListFeeds(ctx)
		if err != nil {
			return total, err
		}
		for _, f := range all {
			if f.Enabled {
				feeds = append(feeds, f)
			}
		}
	}
	enqueue := func(number, contentType string) error {
		_, err := e.Enqueue(ctx, "scrape", map[string]any{"number": number, "content_type": contentType}, 1, model.NoID())
		return err
	}
	for _, f := range feeds {
		log(fmt.Sprintf("拉取订阅: %s", f.Name))
		res, err := e.feeds.Fetch(ctx, f.ID, enqueue, log)
		if err != nil {
			log(fmt.Sprintf("订阅 %s 失败: %v", f.Name, err))
			continue
		}
		total["feeds"] = total["feeds"].(int) + 1
		for _, k := range []string{"new", "duplicate", "queued", "skipped"} {
			if v, ok := res[k].(int); ok {
				total[k] = total[k].(int) + v
			}
		}
	}
	return total, nil
}

func (e *Engine) handleCleanup(ctx context.Context, t *model.Task, log func(string)) (model.JSONMap, error) {
	resources, err := e.store.ListResources(ctx)
	if err != nil {
		return nil, err
	}
	removed := 0
	for _, r := range resources {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		used, err := e.store.CountResourceRefs(ctx, r.URL)
		if err != nil {
			return nil, err
		}
		if used > 0 {
			continue
		}
		if err := e.store.DeleteResource(ctx, r.URL); err != nil {
			return nil, err
		}
		if err := e.resources.RemoveFile(&r); err != nil {
			log(fmt.Sprintf("删除资源文件失败: %v", err))
		}
		removed++
	}
	return model.JSONMap{"removed_resources": removed}, nil
}

type compiledPattern struct {
	re  *regexp.Regexp
	err error
}

var (
	patternCacheMu sync.Mutex
	patternCache   = map[string]compiledPattern{}
)

const patternCacheLimit = 256

func compilePattern(expr string) (*regexp.Regexp, error) {
	if strings.TrimSpace(expr) == "" {
		return nil, nil
	}
	patternCacheMu.Lock()
	if cached, ok := patternCache[expr]; ok {
		patternCacheMu.Unlock()
		return cached.re, cached.err
	}
	patternCacheMu.Unlock()
	re, err := regexp.Compile(expr)
	if err != nil {
		err = fmt.Errorf("非法正则 %q: %w", expr, err)
	}
	patternCacheMu.Lock()
	if len(patternCache) >= patternCacheLimit {
		clear(patternCache)
	}
	patternCache[expr] = compiledPattern{re: re, err: err}
	patternCacheMu.Unlock()
	return re, err
}

// compilePatterns 编译一组规则；非法正则通过 onErr 如实上报，不再静默忽略，
// 否则用户的 skip_patterns / trailer_pattern 失效了也没有任何线索。
func compilePatterns(exprs []string, onErr func(error)) []*regexp.Regexp {
	out := []*regexp.Regexp{}
	for _, expr := range exprs {
		re, err := compilePattern(expr)
		if err != nil {
			onErr(err)
			continue
		}
		if re != nil {
			out = append(out, re)
		}
	}
	return out
}

func matchesAny(patterns []*regexp.Regexp, text string) bool {
	for _, re := range patterns {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}
