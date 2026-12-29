package mcp

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerPrompts 提供三个工作流提示词：缺失字段补刮、标签归一、媒体库整理。
func (d *Deps) registerPrompts(s *sdkmcp.Server) {
	s.AddPrompt(&sdkmcp.Prompt{
		Name:        "scrape_missing",
		Title:       "补齐缺失字段",
		Description: "找出缺少关键字段的条目并批量加入刮削队列（先列出清单确认，再入队）",
	}, func(_ context.Context, _ *sdkmcp.GetPromptRequest) (*sdkmcp.GetPromptResult, error) {
		return promptResult("补齐缺失字段", `请先调用 metadata_list 分页浏览条目，找出标题、发行日期、演员或标签等关键字段缺失的条目。
把候选清单（id、番号、缺失字段）列给用户确认，不要猜测不存在的 ID。
用户确认后调用 metadata_scrape 把这批条目录入重新刮削队列（国产条目会被自动跳过）；需要时可调用 stats_get 查看全局任务计数。`)
	})

	s.AddPrompt(&sdkmcp.Prompt{
		Name:        "tag_normalize",
		Title:       "标签归一",
		Description: "列出相近或重复的标签，说明合并影响面，用户确认后再合并",
		Arguments: []*sdkmcp.PromptArgument{{
			Name:        "keyword",
			Description: "可选：限定要检查的标签关键词；不填则全局巡检",
		}},
	}, func(_ context.Context, req *sdkmcp.GetPromptRequest) (*sdkmcp.GetPromptResult, error) {
		kw := promptArg(req, "keyword")
		target := "全部标签"
		if kw != "" {
			target = "包含「" + kw + "」的标签"
		}
		return promptResult("标签归一", `请先调用 tags_list 查看`+target+`（含别名与挂载数），找出写法相近、互为别名或明显重复的规范词。
对每一组候选，说明：源标签与目标标签、各自挂载条目数与别名、合并后的影响面。
合并不可撤销：必须先调用 tag_merge（不传 confirm）拿到预览并把影响面告诉用户，只有用户明确点名确认后才传 confirm=true 真正合并。`)
	})

	s.AddPrompt(&sdkmcp.Prompt{
		Name:        "organize_library",
		Title:       "整理媒体库",
		Description: "扫描媒体库并把待归档文件按模板整理落盘",
	}, func(_ context.Context, _ *sdkmcp.GetPromptRequest) (*sdkmcp.GetPromptResult, error) {
		return promptResult("整理媒体库", `请先调用 libraries_list 列出媒体库并与用户确认目标库。
然后：1) 调用 library_scan 触发扫描并返回任务 ID；2) 调用 tasks_list 或 task_logs 查看扫描任务进度；
3) 扫描结束后调用 library_organize 把媒体文件加入整理队列，向用户报告 queued 与 skipped 数量。
整理会移动磁盘文件，执行前先向用户说明目标库与影响范围。`)
	})
}

func promptArg(req *sdkmcp.GetPromptRequest, name string) string {
	if req == nil || req.Params == nil {
		return ""
	}
	return req.Params.Arguments[name]
}

func promptResult(desc, text string) (*sdkmcp.GetPromptResult, error) {
	return &sdkmcp.GetPromptResult{
		Description: desc,
		Messages: []*sdkmcp.PromptMessage{{
			Role:    "user",
			Content: &sdkmcp.TextContent{Text: text},
		}},
	}, nil
}
