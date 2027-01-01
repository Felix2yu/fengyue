# AGENTS.md — 风月项目指令

## 定位

风月是 Docker-only Go 影片元数据服务。仅交付 Docker 形态，不实现桌面壳、Android、AI Agent、语义检索、播放反代与插件生态。

## 目录结构

```
cmd/fengyue/          唯一 main 包（flag、装配、backup 子命令）
internal/api/         HTTP 路由、鉴权、静态托管
internal/backup/      SQLite VACUUM INTO 一致性快照
internal/config/      冷配置（env）+ 热配置（settings 表）
internal/feed/        RSS/Atom 发现
internal/model/       共享数据结构与 JSON 列 Scanner
internal/organize/    NFO/海报落盘与路径模板
internal/parsing/     番号与文件相位纯函数
internal/resource/    URL → 本地文件的一等存储
internal/scheduler/   cron 触发器
internal/scrape/      多来源抓取与字段择优
internal/store/       SQLite 单一数据源
internal/tags/        标签归一化纯函数（NFKC、大小写、分隔符、复数）
internal/task/        持久化队列与副作用处理器
internal/web/         go:embed 位（dist 由前端构建同步）
web/                  Svelte 5（SvelteKit 3 + adapter-static）+ TypeScript + Tailwind 前端工程
scripts/build.sh      唯一构建实现
```

## 命令

```bash
make build       # 前端构建 + 内嵌 + go build → bin/fengyue
make dev         # 仅后端 :8787；前端另开终端 make web
make test        # go test ./...
make lint        # gofmt -l + go vet
make fmt         # gofmt -w + prettier --write
make docker      # 先 build 再 docker build
make clean       # 清产物（保留 internal/web/dist/.gitkeep）
```

## 约束

- Go 模块在根，main 只在 `cmd/fengyue/`；前端工程只在 `web/`；产物内嵌到 `internal/web/dist`。
- 前端三件套：根 `.nvmrc`、`web/package.json` 的 `packageManager`、`web/pnpm-lock.yaml` 同级。只用 pnpm，不用 npm/yarn/bun。
- 镜像装配式：`Dockerfile` 只 `COPY bin/fengyue`；降权走 `ghcr.io/felix2yu/base`，不自带 entrypoint。
- 热配置每次任务执行前读取，改完立即生效；冷配置（路径、token、安全目录）只在启动时读取。
- SQLite 是唯一数据源；NFO 与图片是派生副产物，禁止从 NFO 反推元数据。
- 同一文件的多处修改必须串行；批量编辑后必须复核实际落盘内容。
