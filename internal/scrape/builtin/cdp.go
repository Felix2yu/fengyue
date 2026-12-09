package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// CDPRenderer 通过外部 CDP 端点渲染页面。浏览器不进入本应用镜像。
// 支持 chromedp/headless-shell（/json/new + WebSocket）与 browserless/chromium 的同类端点。
type CDPRenderer struct {
	endpoint string
	client   *http.Client
	timeout  time.Duration
}

// NewCDPRenderer 解析 FENGYUE_CDP_URL；空地址返回 nil 表示不启用渲染。
func NewCDPRenderer(raw string) (*CDPRenderer, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("CDP 地址无效: %w", err)
	}
	switch u.Scheme {
	case "http", "https", "ws", "wss":
	default:
		return nil, fmt.Errorf("CDP 地址协议不受支持: %s", u.Scheme)
	}
	return &CDPRenderer{
		endpoint: strings.TrimRight(raw, "/"),
		client:   &http.Client{Timeout: 10 * time.Second},
		timeout:  30 * time.Second,
	}, nil
}

// Render 打开一个临时标签页，导航并取回渲染后的 HTML。
func (r *CDPRenderer) Render(ctx context.Context, pageURL string, cookies map[string]string) (string, error) {
	wsURL, err := r.newTab(ctx)
	if err != nil {
		return "", err
	}
	return r.renderWithWebSocket(ctx, wsURL, pageURL, cookies)
}

func (r *CDPRenderer) renderWithWebSocket(ctx context.Context, wsURL, pageURL string, cookies map[string]string) (string, error) {
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return "", fmt.Errorf("连接 CDP 失败: %w", err)
	}
	defer conn.Close()

	s := &cdpSession{conn: conn, timeout: r.timeout}
	// 浏览器级端点（headless-shell 的 /devtools/browser/...、browserless 的根 WS）
	// 只接受 Target 域命令，需要先创建标签页并通过 sessionId 附着。
	if _, err := s.call(ctx, "Target.getTargets", nil); err == nil {
		created, err := s.call(ctx, "Target.createTarget", map[string]any{"url": "about:blank"})
		if err != nil {
			return "", fmt.Errorf("创建 CDP 标签页失败: %w", err)
		}
		var target struct {
			TargetID string `json:"targetId"`
		}
		if err := json.Unmarshal(created, &target); err != nil || target.TargetID == "" {
			return "", fmt.Errorf("解析 CDP 标签页 ID 失败: %v", err)
		}
		attached, err := s.call(ctx, "Target.attachToTarget", map[string]any{
			"targetId": target.TargetID, "flatten": true,
		})
		if err != nil {
			return "", fmt.Errorf("附着 CDP 标签页失败: %w", err)
		}
		var session struct {
			SessionID string `json:"sessionId"`
		}
		if err := json.Unmarshal(attached, &session); err != nil || session.SessionID == "" {
			return "", fmt.Errorf("解析 CDP sessionId 失败: %v", err)
		}
		s.sessionID = session.SessionID
		defer func() {
			closeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if _, err := s.callWithSession(closeCtx, "Target.closeTarget", map[string]any{"targetId": target.TargetID}, ""); err != nil {
				log.Printf("关闭 CDP 目标失败: %v", err)
			}
		}()
	} else {
		// 页面级端点（HTTP /json/new 返回的标签页）不会随 WebSocket 断开自动关闭，
		// 显式关闭，避免长期运行堆积标签页。
		defer func() {
			closeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if _, err := s.callWithSession(closeCtx, "Page.close", nil, s.sessionID); err != nil {
				log.Printf("关闭 CDP 页面失败: %v", err)
			}
		}()
	}
	if _, err := s.call(ctx, "Page.enable", nil); err != nil {
		return "", err
	}
	if _, err := s.call(ctx, "Network.enable", nil); err != nil {
		return "", err
	}
	for name, value := range cookies {
		if _, err := s.call(ctx, "Network.setCookie", map[string]any{
			"name": name, "value": value, "url": pageURL,
		}); err != nil {
			return "", fmt.Errorf("注入 Cookie 失败: %w", err)
		}
	}
	if _, err := s.call(ctx, "Page.navigate", map[string]any{"url": pageURL}); err != nil {
		return "", err
	}

	deadline := time.Now().Add(r.timeout)
	for {
		state, evalErr := s.eval(ctx, "document.readyState")
		if evalErr == nil && strings.TrimSpace(state) == "complete" {
			break
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return s.eval(ctx, "document.documentElement.outerHTML")
}

func (r *CDPRenderer) newTab(ctx context.Context) (string, error) {
	if strings.HasPrefix(r.endpoint, "ws") {
		return r.endpoint, nil
	}
	target := r.endpoint + "/json/new?about:blank"
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, nil)
	if err != nil {
		return "", err
	}
	resp, err := r.client.Do(req)
	if err != nil {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return "", err
		}
		resp, err = r.client.Do(req)
		if err != nil {
			return "", fmt.Errorf("创建 CDP 标签页失败: %w", err)
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("创建 CDP 标签页返回 %s", resp.Status)
	}
	var info struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return "", fmt.Errorf("解析 CDP 标签页信息失败: %w", err)
	}
	if info.WebSocketDebuggerURL == "" {
		return "", fmt.Errorf("CDP 端点未返回 webSocketDebuggerUrl")
	}
	return normalizeDebuggerURL(info.WebSocketDebuggerURL, r.endpoint), nil
}

// normalizeDebuggerURL 修正容器返回的 0.0.0.0 地址，使其指向用户实际暴露的主机。
func normalizeDebuggerURL(raw, endpoint string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "0.0.0.0" && u.Hostname() != "") {
		return raw
	}
	base, err := url.Parse(endpoint)
	if err != nil || base.Host == "" {
		return raw
	}
	u.Host = base.Host
	return u.String()
}

type cdpSession struct {
	conn      *websocket.Conn
	id        int
	timeout   time.Duration
	sessionID string
}

func (s *cdpSession) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	return s.callWithSession(ctx, method, params, s.sessionID)
}

func (s *cdpSession) callWithSession(ctx context.Context, method string, params any, sessionID string) (json.RawMessage, error) {
	s.id++
	id := s.id
	message := map[string]any{"id": id, "method": method}
	if sessionID != "" {
		message["sessionId"] = sessionID
	}
	if params != nil {
		message["params"] = params
	}
	encoded, err := json.Marshal(message)
	if err != nil {
		return nil, err
	}
	if err := s.conn.WriteMessage(websocket.TextMessage, encoded); err != nil {
		return nil, err
	}
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > s.timeout {
		deadline = time.Now().Add(s.timeout)
	}
	for {
		if err := s.conn.SetReadDeadline(deadline); err != nil {
			return nil, err
		}
		_, raw, err := s.conn.ReadMessage()
		if err != nil {
			return nil, err
		}
		var resp struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &resp) != nil || resp.ID != id {
			continue
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("CDP %s: %s", method, resp.Error.Message)
		}
		return resp.Result, nil
	}
}

func (s *cdpSession) eval(ctx context.Context, expression string) (string, error) {
	result, err := s.call(ctx, "Runtime.evaluate", map[string]any{
		"expression": expression, "returnByValue": true,
	})
	if err != nil {
		return "", err
	}
	var body struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
	}
	if err := json.Unmarshal(result, &body); err != nil {
		return "", err
	}
	value, ok := body.Result.Value.(string)
	if !ok {
		return "", fmt.Errorf("CDP 求值未返回字符串: %s", expression)
	}
	return value, nil
}
