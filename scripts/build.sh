#!/usr/bin/env bash
# fengyue 构建脚本 —— 从前端源码与 Go 源码构建出 bin/fengyue（内嵌前端）
#
# 产物：bin/fengyue
# 前置：Go 1.26+、Node 26、pnpm 11.22.0
#
# 用法：
#   ./scripts/build.sh
#   GO_BIN=/path/to/go NODE_BIN=/path/to/node PNPM_BIN=/path/to/pnpm ./scripts/build.sh
#
# 约定见 Felix2yu/.github/docs/build-script.md
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

step() { printf '\033[1;34m==>\033[0m %s\n' "$1"; }
die()  { printf '\033[1;31m错误：\033[0m %s\n' "$1" >&2; exit 1; }

NODE_MAJOR="$(tr -d 'v[:space:]' < "$ROOT/.nvmrc")"
[ -n "$NODE_MAJOR" ] || die ".nvmrc 为空"

resolve_go() {
  if [ -n "${GO_BIN:-}" ]; then
    [ -x "$GO_BIN" ] || die "GO_BIN 不可执行: $GO_BIN"
    return
  fi
  for candidate in "$(command -v go 2>/dev/null || true)" /opt/homebrew/bin/go /usr/local/go/bin/go; do
    if [ -n "$candidate" ] && [ -x "$candidate" ]; then GO_BIN="$candidate"; return; fi
  done
  die "未找到 Go"
}

node_major() { "$1" -p 'process.versions.node.split(".")[0]' 2>/dev/null || echo 0; }

resolve_node() {
  if [ -n "${NODE_BIN:-}" ]; then
    [ -x "$NODE_BIN" ] || die "NODE_BIN 不可执行: $NODE_BIN"
    local major
    major="$(node_major "$NODE_BIN")"
    [ "$major" -ge "$NODE_MAJOR" ] || die "NODE_BIN 主版本 $major 低于 .nvmrc 的 $NODE_MAJOR"
    [ "$major" -eq "$NODE_MAJOR" ] || printf '警告：Node 主版本 %s 高于 .nvmrc 的 %s\n' "$major" "$NODE_MAJOR"
    export PATH="$(dirname "$NODE_BIN"):$PATH"
    return
  fi
  local found="" found_major=0 candidate
  for candidate in "$(command -v node 2>/dev/null || true)" /opt/homebrew/bin/node /usr/local/bin/node "$HOME"/.nvm/versions/node/v"$NODE_MAJOR"*/bin/node; do
    [ -n "$candidate" ] && [ -x "$candidate" ] || continue
    local major
    major="$(node_major "$candidate")"
    if [ "$major" -eq "$NODE_MAJOR" ]; then found="$candidate"; found_major="$major"; break; fi
    if [ "$major" -gt "$found_major" ]; then found="$candidate"; found_major="$major"; fi
  done
  [ -n "$found" ] || die "未找到 Node $NODE_MAJOR"
  [ "$found_major" -ge "$NODE_MAJOR" ] || die "本机 Node 主版本 $found_major 低于 .nvmrc 的 $NODE_MAJOR"
  NODE_BIN="$found"
  export PATH="$(dirname "$NODE_BIN"):$PATH"
}

resolve_pnpm() {
  if [ -n "${PNPM_BIN:-}" ]; then
    [ -x "$PNPM_BIN" ] || die "PNPM_BIN 不可执行: $PNPM_BIN"
    return
  fi
  for candidate in "$(command -v pnpm 2>/dev/null || true)" /opt/homebrew/bin/pnpm /usr/local/bin/pnpm; do
    if [ -n "$candidate" ] && [ -x "$candidate" ]; then PNPM_BIN="$candidate"; return; fi
  done
  die "未找到 pnpm"
}

resolve_go
resolve_node
resolve_pnpm
VERSION="$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)"

step "[1/4] 构建前端 ($($NODE_BIN -v), $($PNPM_BIN -v))"
(
  cd "$ROOT/web"
  "$PNPM_BIN" install --frozen-lockfile
  "$PNPM_BIN" run build
)

step "[2/4] 同步前端产物到 internal/web/dist"
rm -rf "$ROOT/internal/web/dist"
mkdir -p "$ROOT/internal/web/dist"
cp -R "$ROOT/web/dist/." "$ROOT/internal/web/dist/"
touch "$ROOT/internal/web/dist/.gitkeep"

step "[3/4] 编译 Go 二进制"
mkdir -p "$ROOT/bin"
CGO_ENABLED=0 "$GO_BIN" build -trimpath \
  -ldflags "-s -w -X main.version=$VERSION" \
  -o "$ROOT/bin/fengyue" "$ROOT/cmd/fengyue"

step "[4/4] 完成：$ROOT/bin/fengyue"
