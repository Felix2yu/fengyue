package mcp

import (
	"context"
	"encoding/json"

	"github.com/Felix2yu/fengyue/internal/store"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerResources 暴露接入说明原文、全局计数与失败任务摘要。
func (d *Deps) registerResources(s *sdkmcp.Server) {
	s.AddResource(&sdkmcp.Resource{
		URI:         "fengyue://agent-guide",
		Name:        "agent_guide",
		Title:       "接入说明",
		Description: "风月 REST API 接入说明原文（GET /api/agent-guide 同源）",
		MIMEType:    "text/plain",
	}, func(_ context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
		return &sdkmcp.ReadResourceResult{
			Contents: []*sdkmcp.ResourceContents{{
				URI: req.Params.URI, MIMEType: "text/plain", Text: AgentGuide,
			}},
		}, nil
	})

	s.AddResource(&sdkmcp.Resource{
		URI:         "fengyue://stats",
		Name:        "stats",
		Title:       "全局计数",
		Description: "片库条目、收藏、媒体文件、媒体库、订阅、排程与各状态任务数",
		MIMEType:    "application/json",
	}, func(_ context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
		st, err := d.Store.GetStats(context.Background())
		if err != nil {
			return nil, err
		}
		return jsonResource(req.Params.URI, st)
	})

	s.AddResource(&sdkmcp.Resource{
		URI:         "fengyue://tasks/failed",
		Name:        "tasks_failed",
		Title:       "失败任务摘要",
		Description: "最近 50 条失败任务摘要（id、类型、错误、时间）",
		MIMEType:    "application/json",
	}, func(_ context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
		items, total, err := d.Store.ListTasks(context.Background(), store.TaskFilter{Status: "failed", Limit: 50})
		if err != nil {
			return nil, err
		}
		briefs := make([]map[string]any, 0, len(items))
		for _, t := range items {
			briefs = append(briefs, map[string]any{
				"id": t.ID, "type": t.Type, "status": t.Status,
				"payload": t.Payload, "error": t.Error, "attempts": t.Attempts,
				"updated_at": t.UpdatedAt,
			})
		}
		return jsonResource(req.Params.URI, map[string]any{
			"total": total, "count": len(briefs), "items": briefs,
		})
	})
}

func jsonResource(uri string, v any) (*sdkmcp.ReadResourceResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return &sdkmcp.ReadResourceResult{
		Contents: []*sdkmcp.ResourceContents{{
			URI: uri, MIMEType: "application/json", Text: string(b),
		}},
	}, nil
}
