# 风月 —— Docker 形态的自托管影片元数据服务

风月是 Docker 形态的自托管影片元数据服务，实现番号发现、多源字段择优刮削、SQLite 本地持久化、任务队列、订阅与定时调度、NFO/图片整理、Web 管理界面。后端为 Go，前端为 Svelte 5（SvelteKit 3 + adapter-static）+ TypeScript + Tailwind，单二进制内嵌前端。

## 功能范围与裁剪

原项目支持桌面版、Docker、Android 三种形态，并包含 25 个内置站点爬虫、AI Agent、语义检索、播放反代、插件市场等能力。本复刻按 Docker 部署场景裁剪：

| 保留 | 裁剪 | 替代方式 |
|---|---|---|
| 番号条目、字段级来源、字段锁定、用户标签与评论 | 桌面壳（macOS/Windows）与 Android 壳 | 仅提供 HTTP + Web UI |
| 媒体库目录扫描、文件索引、自动化级别 | 其余站点专用爬虫 | 内置 javbus、javdb、dmm、mgstage、theporndb 五个高频源；另可用 `file` / `http` JSON 来源接入任意站点输出，多源并发、字段优先级、排除、raw 快照与缓存行为一致 |
| 持久化任务队列、重试、日志、批量操作 | AI Agent 与工具索引 | REST API 可直接供外部智能体调用 |
| RSS/Atom 发现、cron 调度 | 语义向量检索、超分、播放反代、插件安装 | 不实现；不影响核心元数据链路 |
| NFO、海报、剧照、字幕按模板整理 | 桌面进程监督与重启端点 | `restart: unless-stopped` + `HEALTHCHECK` |

数据所有权：SQLite 是唯一数据源，NFO 与图片是可重建的派生产物；不从 NFO 反推元数据。

## 快速开始

```bash
docker compose up -d
docker logs fengyue 2>&1 | grep 'token:'   # 首次启动打印 API token
# 浏览器打开 http://localhost:8787，输入 token 登录
```

健康检查：`GET /api/health`（免鉴权）。本地开发：

```bash
make build                       # 需要 Node 26 + pnpm 11.22.0
./bin/fengyue -addr :8787
make web                         # 另一个终端启动前端开发服务器 :5173
```

## 配置

冷配置（环境变量，重启生效）：

| 变量 | 默认 | 说明 |
|---|---|---|
| `FENGYUE_ADDR` | `:8787` | 监听地址 |
| `FENGYUE_DATA_DIR` | `./data` | 数据目录（容器内 `/app/data`） |
| `FENGYUE_TOKEN` | auto | 留空则生成并持久化 token；`off` 关闭鉴权 |
| `FENGYUE_IMAGE_TOKEN` | auto | 仅用于读取 `/api/resources/*` 的独立凭证 |
| `FENGYUE_SAFE_DIRS` | 数据目录 | 文件浏览与路径模板的安全边界，`ALLOW_ALL` 关闭边界 |
| `PUID` / `PGID` | `1000` / `1000` | 由公共基镜用于对齐宿主目录属主 |
| `FENGYUE_CDP_URL` | 空 | 可选外部浏览器 CDP 端点；留空时内置站点只走直连。Chromium 不进入本应用镜像 |

`FENGYUE_SAFE_DIRS` 支持空格或逗号分隔；文件浏览弹窗会列出全部安全目录根及其子目录。媒体库的 `move` 模式必须指定 `target_root`（Web 界面「整理目标位置」），路径模板相对该目录落盘；其他模式留空则沿用根目录。前端页面路径会写入 URL（如 `/libraries?q=xxx`），刷新后恢复当前页面与筛选状态。

热配置通过 `GET/PATCH /api/config` 修改并立即生效：`sources`（来源列表）、`content_routes`、`field_priority`、`field_blacklist`、`scraping`、`worker`、`feature_tags`、`media_extensions`、`default_templates`。

示例：添加 HTTP JSON 来源

```json
{
  "sources": [
    {
      "id": "my-source",
      "name": "我的来源",
      "type": "http",
      "enabled": true,
      "url_template": "https://example.com/api/{{.Number}}",
      "fields": { "title": "data.title", "actors": "data.actress.0.name" }
    }
  ]
}
```

`file` 来源默认读取 `{data_dir}/sources/{番号}.json`；把 JSON 文件放入该目录即可无网络演示完整刮削链路。

### 内置站点来源

已内置 32 个站点适配器，覆盖原仓库所有可通过 HTTP 获取的来源：

| 类型 | 站点 |
|---|---|
| 通用检索站 | javbus、javdb、javlibrary、airav、freejavbt、getchu、giga、iqqtv、xcity、jav321、fc2club、fc2ppvdb、kin8 |
| 官网 / 直连 | caribbeancom、heyzo、h4610、c0930、h0930、fc2、official |
| JSON / API | dmm、mgstage、theporndb、avsox、prestige、onepondo、tenmusume、pacopacomama、muramura、dahlia、faleno、avbase |

默认全部启用；`theporndb` 需要 API token，默认停用。原仓库的 `r18dev` 依赖用户自备的离线 PostgreSQL 镜像，不属于 Docker 核心链路，未移植；如需接入请通过 `http` JSON 来源暴露数据。

站点解析规则编译在二进制内，热配置只控制开关、Cookie、token、超时、镜像地址与字段优先级：

```json
{
  "sources": [
    { "id": "javdb", "name": "JavDB", "type": "builtin", "enabled": true,
      "cookies": { "jdb_session": "填入自己的会话 Cookie" } },
    { "id": "theporndb", "name": "ThePornDB", "type": "builtin", "enabled": true,
      "api_token": "填入 TPDB token" },
    { "id": "javbus", "name": "JavBus", "type": "builtin", "enabled": true,
      "base_url": "https://自镜像地址" }
  ]
}
```

字段归一化在聚合前完成：日期统一 `YYYY-MM-DD`，评分按站点满分换算为十分制，演员名与图片地址归一。单个站点未命中或失败不影响其他来源；`raw` 快照保留每个站点的原始字段，便于在详情页对比。全部站点默认并发数由 `scraping.concurrency` 控制，站点很多时建议在设置页关闭不需要的来源以减少出站请求。

若站点返回 Cloudflare 挑战页或登录面板，`javbus` / `javdb` 可在配置外部浏览器后升级渲染。四类端点均已用真实容器验证：

```bash
# chromedp/headless-shell：HTTP 端点或浏览器级 WebSocket 均可
FENGYUE_CDP_URL=http://192.0.2.10:9222
FENGYUE_CDP_URL=ws://192.0.2.10:9222/devtools/browser/<id>

# browserless/chromium：根 WebSocket 或兼容 /json/new 的 HTTP 端点
FENGYUE_CDP_URL=ws://192.0.2.10:3000/
FENGYUE_CDP_URL=http://192.0.2.10:3000
```

浏览器级 WebSocket 会自动创建页面目标并通过 `Target.attachToTarget` 附着；browserless 返回的容器内 `0.0.0.0` 地址会自动改写为所配置的主机地址。容器与风月需网络互通（同 Docker 网络、宿主 LAN 或可达 IP）；渲染仅在检测到拦截时触发，普通请求仍走直连。登录面板不是浏览器能解决的问题，需要配置站点 Cookie。

需要复核真实浏览器链路时，可显式运行被环境变量门控的集成用例（CI 默认跳过）：

```bash
FENGYUE_CDP_LIVE=1 FENGYUE_CDP_URL=http://192.0.2.10:9222 \
FENGYUE_CDP_TEST_HOST=192.0.2.20 \
go test ./internal/scrape/builtin -run TestCDPRendererLive -v
```

`FENGYUE_CDP_TEST_HOST` 必须是浏览器容器能回访的本机地址；不设置时用例使用 `127.0.0.1`，容器内无法访问。

## 部署

镜像：`ghcr.io/felix2yu/fengyue`。挂载 `./data:/app/data`；媒体库目录按需只读挂载到 `/media` 并在 Web 界面登记。数据库文件为 `{data_dir}/fengyue.db`，备份契约：

```bash
BACKUP_SQLITE_CMD=/app/fengyue backup
```

`backup` 子命令在初始化存储前拦截，`VACUUM INTO` 输出一致性快照到 stdout，日志走 stderr。

## MCP（AI 客户端接入）

`/mcp` 使用官方 `github.com/modelcontextprotocol/go-sdk` 暴露 MCP 服务（Streamable HTTP，无状态 JSON 响应），与 `/api/*` 共用 `Authorization: Bearer <FENGYUE_TOKEN>` 门禁。

- **工具（20 个）**：元数据 `metadata_list` / `metadata_search` / `metadata_get` / `metadata_scrape` / `metadata_update` / `metadata_adopt_source` / `metadata_set_locks`；标签与演员 `tags_list` / `tag_merge` / `actors_list` / `actor_scrape`；媒体库 `libraries_list` / `library_scan` / `library_organize`；任务 `tasks_list` / `task_logs` / `tasks_batch`；订阅 `feeds_list` / `feed_fetch`；统计 `stats_get`。不可撤销或大范围写操作（采用来源、合并标签、批量删除等）默认只返回 `dryRun` 预览，需 `confirm=true` 才执行。
- **资源**：`fengyue://agent-guide`（接入说明原文，与 `/api/agent-guide` 同源）、`fengyue://stats`、`fengyue://tasks/failed`。
- **提示词**：`scrape_missing`、`tag_normalize`、`organize_library`。

客户端配置示例（未配置令牌时省略 `headers`）：

```json
{
  "mcpServers": {
    "fengyue": {
      "type": "http",
      "url": "http://localhost:8787/mcp",
      "headers": { "Authorization": "Bearer <FENGYUE_TOKEN>" }
    }
  }
}
```

## 验证

```bash
make test
make lint
bash -n scripts/build.sh
docker compose config
```

详细约定见 [AGENTS.md](AGENTS.md) 与 [Felix2yu/.github/docs](https://github.com/Felix2yu/.github/tree/main/docs)。许可证：GPL-3.0（见 [LICENSE](LICENSE) 与 [NOTICE](NOTICE)）。
