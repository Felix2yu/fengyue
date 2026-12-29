// Package mcp 把「风月」的元数据、标签、演员、媒体库、任务与订阅能力
// 暴露为 MCP 服务，供 AI 客户端以工具契约方式接入。
//
// 设计要点：
//   - 复用 store/task 领域层，不在 MCP 层写 SQL；
//   - 写操作优先「入队类」（刮削、扫描、整理、订阅拉取），字段直改与
//     不可撤销动作（采用来源、标签合并、删除任务）必须二次确认；
//   - 鉴权复用主服务令牌（Authorization: Bearer <token>），由 api 层统一把关。
package mcp

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/Felix2yu/fengyue/internal/model"
	"github.com/Felix2yu/fengyue/internal/store"
	"github.com/Felix2yu/fengyue/internal/task"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Deps 是 MCP 工具所需的依赖。
type Deps struct {
	Store  *store.Store
	Engine *task.Engine
}

// Result 是工具的文本输出。
type Result struct {
	Text string `json:"text"`
}

// New 构造 MCP 服务器并注册全部工具、资源与提示词。
func New(deps *Deps) *sdkmcp.Server {
	s := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "fengyue", Version: "1.0.0"}, nil)
	deps.registerTools(s)
	deps.registerResources(s)
	deps.registerPrompts(s)
	return s
}

// HTTPHandler 返回以 Streamable HTTP 暴露的处理器（无状态 + JSON 响应），
// 随主服务挂在 /mcp，外层由 api 的鉴权中间件保护。
func HTTPHandler(deps *Deps) http.Handler {
	srv := New(deps)
	return sdkmcp.NewStreamableHTTPHandler(
		func(*http.Request) *sdkmcp.Server { return srv },
		&sdkmcp.StreamableHTTPOptions{
			Stateless:                  true,
			JSONResponse:               true,
			DisableLocalhostProtection: true,
		},
	)
}

func (d *Deps) result(v any, err error) (*sdkmcp.CallToolResult, Result, error) {
	if err != nil {
		msg := err.Error()
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "操作失败: " + msg}},
			IsError: true,
		}, Result{Text: msg}, nil
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		msg := "序列化结果失败: " + err.Error()
		return &sdkmcp.CallToolResult{
			Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: msg}},
			IsError: true,
		}, Result{Text: msg}, nil
	}
	text := string(b)
	return &sdkmcp.CallToolResult{
		Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: text}},
	}, Result{Text: text}, nil
}

const maxBatch = 500

func (d *Deps) enqueue(ctx context.Context, taskType string, payload any, priority int) (int64, error) {
	return d.Engine.Enqueue(ctx, taskType, payload, priority, model.NoID())
}

func boolPtr(v bool) *bool { return &v }

// stripListFields 去掉列表项里的 raw 与 field_sources，与 REST 列表接口口径一致。
func stripListFields(items []model.Metadata) {
	for i := range items {
		items[i].Raw, items[i].FieldSources = nil, nil
	}
}
