#!/usr/bin/env bash
#
# 线索列表对拍（Playbook §4 / D1：同一 GET 分别打 Node 与 Go，深比较 JSON）。
#
# 用法：
#   scripts/lead-parity.sh                     # 缺省：未回收与回收站（trash=true）各比一次
#   scripts/lead-parity.sh --variant trash     # 只比一个分支（可重复给：active|trash）
#   scripts/lead-parity.sh --node-token N --go-token G
#   scripts/lead-parity.sh --dry-run           # 只检查依赖与连通性，不比较
#
# 环境变量（都可由同名命令行参数覆盖）：
#   NODE_BASE_URL   Node 系统地址，缺省 http://127.0.0.1:3100
#   GO_BASE_URL     本仓库后端地址，缺省 http://127.0.0.1:8080
#   PARITY_TOKEN    两边通用的 Bearer 令牌
#   PARITY_VARIANT  要比较的分支，逗号分隔，缺省 active,trash
#
# 退出码：0 = 全部一致；1 = 有差异或不一致；2 = 用法 / 环境问题。
#
# 比较口径：
#   - leads 按 id 排序后再比，避免顺序噪声（created_at 可能同秒）。
#   - 不忽略任何字段：线索没有派生字段、没有姓名补全，两边应当逐字段一致。
#     若出现差异，说明 Go 的读库兜底默认值或字段映射与 Node 不一致，属真差异。
#
# 只在仓库根执行；脚本不写任何文件，输出走 stdout/stderr。

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

NODE_BASE_URL="${NODE_BASE_URL:-http://127.0.0.1:3100}"
GO_BASE_URL="${GO_BASE_URL:-http://127.0.0.1:8080}"
PARITY_TOKEN="${PARITY_TOKEN:-}"
PARITY_VARIANT="${PARITY_VARIANT:-active,trash}"
NODE_TOKEN=""
GO_TOKEN=""
DRY_RUN=0
tmpdir=""

die() {
  printf '✗ %s\n' "$1" >&2
  exit "${2:-2}"
}

info() { printf '· %s\n' "$1" >&2; }
warn() { printf '! %s\n' "$1" >&2; }

usage() {
  awk 'NR==1 {next} /^#/ {sub(/^# ?/, ""); print; next} {exit}' "${BASH_SOURCE[0]}"
}

while [ $# -gt 0 ]; do
  case "$1" in
    --variant)
      [ $# -ge 2 ] || die "--variant 需要一个值（active|trash）"
      PARITY_VARIANT="$2"; shift 2 ;;
    --node)
      [ $# -ge 2 ] || die "--node 需要一个值"
      NODE_BASE_URL="$2"; shift 2 ;;
    --go)
      [ $# -ge 2 ] || die "--go 需要一个值"
      GO_BASE_URL="$2"; shift 2 ;;
    --token)
      [ $# -ge 2 ] || die "--token 需要一个值"
      PARITY_TOKEN="$2"; shift 2 ;;
    --node-token)
      [ $# -ge 2 ] || die "--node-token 需要一个值"
      NODE_TOKEN="$2"; shift 2 ;;
    --go-token)
      [ $# -ge 2 ] || die "--go-token 需要一个值"
      GO_TOKEN="$2"; shift 2 ;;
    --dry-run)
      DRY_RUN=1; shift ;;
    -h|--help)
      usage; exit 0 ;;
    *)
      die "未知参数：$1（--help 查看用法）" ;;
  esac
done

command -v curl >/dev/null 2>&1 || die "缺少 curl"
command -v jq   >/dev/null 2>&1 || die "缺少 jq（JSON 深比较与排序都靠它）"

NODE_TOKEN="${NODE_TOKEN:-$PARITY_TOKEN}"
GO_TOKEN="${GO_TOKEN:-$PARITY_TOKEN}"
[ -n "$NODE_TOKEN" ] || die "需要 Node 侧令牌：--node-token 或 PARITY_TOKEN"
[ -n "$GO_TOKEN" ]   || die "需要 Go 侧令牌：--go-token 或 PARITY_TOKEN"

strip_base() { printf '%s' "${1%/}"; }
NODE_BASE_URL="$(strip_base "$NODE_BASE_URL")"
GO_BASE_URL="$(strip_base "$GO_BASE_URL")"

# query_for <variant>：把分支名映射成 /api/leads 的查询串。
query_for() {
  case "$1" in
    active) printf '?trash=false' ;;
    trash)  printf '?trash=true' ;;
    *) die "未知分支：$1（可选 active|trash）" ;;
  esac
}

# check_endpoint <name> <base> <token>：dry-run 用的连通性检查。
check_endpoint() {
  local name="$1" base="$2" token="$3" code
  if ! code="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 \
      -H "Authorization: Bearer $token" "$base/api/leads" 2>"$tmpdir/curl.err")"; then
    printf '  %-4s %s → 连不上（%s）\n' "$name" "$base" "$(tr -d '\n' <"$tmpdir/curl.err")" >&2
    exit 1
  fi
  case "$code" in
    200) printf '  %-4s %s → 200\n' "$name" "$base" ;;
    401|403) die "$name 鉴权失败（HTTP $code），检查令牌" 1 ;;
    *) die "$name /api/leads 返回 HTTP $code" 1 ;;
  esac
}

# fetch <base> <token> <variant> → stdout 为规范化后的 JSON（键排序、leads 按 id 排序）
fetch() {
  local base="$1" token="$2" variant="$3" url body status
  url="$base/api/leads$(query_for "$variant")"
  if ! body="$(curl -sS --max-time 20 --fail-with-body \
      -H "Authorization: Bearer $token" \
      -H 'Accept: application/json' \
      "$url" 2>"$tmpdir/curl.err")"; then
    status=$?
    printf '请求失败（curl exit %s）：%s\n  %s\n' "$status" "$url" \
      "$(tr -d '\n' <"$tmpdir/curl.err")" >&2
    return 1
  fi
  printf '%s' "$body" | jq -S '.leads = ((.leads // []) | sort_by(.id))'
}

tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/lead-parity.XXXXXX")"
trap '[ -n "$tmpdir" ] && rm -rf "$tmpdir"' EXIT

info "Node：$NODE_BASE_URL"
info "Go  ：$GO_BASE_URL"
info "分支：$PARITY_VARIANT"

if [ "$DRY_RUN" -eq 1 ]; then
  check_endpoint "node" "$NODE_BASE_URL" "$NODE_TOKEN"
  check_endpoint "go" "$GO_BASE_URL" "$GO_TOKEN"
  info "dry-run 通过，未做比较"
  exit 0
fi

IFS=',' read -r -a variants <<<"$PARITY_VARIANT"
total=0
failed=0

for variant in "${variants[@]}"; do
  variant="$(printf '%s' "$variant" | tr -d '[:space:]')"
  [ -n "$variant" ] || continue
  total=$((total + 1))

  printf '\n=== %s ===\n' "$variant"
  if ! fetch "$NODE_BASE_URL" "$NODE_TOKEN" "$variant" >"$tmpdir/node.$variant"; then
    warn "Node 侧取数失败，跳过"
    failed=$((failed + 1))
    continue
  fi
  if ! fetch "$GO_BASE_URL" "$GO_TOKEN" "$variant" >"$tmpdir/go.$variant"; then
    warn "Go 侧取数失败，判为不一致"
    failed=$((failed + 1))
    continue
  fi

  node_count="$(jq '.leads | length' "$tmpdir/node.$variant")"
  go_count="$(jq '.leads | length' "$tmpdir/go.$variant")"
  printf '  条数：node=%s go=%s\n' "$node_count" "$go_count"

  if diff_out="$(diff -u "$tmpdir/node.$variant" "$tmpdir/go.$variant")"; then
    printf '  ✓ 一致\n'
    continue
  fi

  # id 集合不同：多半是可见性/回收站过滤口径不同，直接列出来。
  if ! jq -e --slurpfile g "$tmpdir/go.$variant" \
      '. as $n | ($n.leads | map(.id) | sort) == ($g[0].leads | map(.id) | sort)' \
      "$tmpdir/node.$variant" >/dev/null 2>&1; then
    warn "线索 id 集合不一致（Node 与 Go 看到的线索不同）"
    printf '    node ids: %s\n' "$(jq -r '[.leads[].id] | join(",")' "$tmpdir/node.$variant" | cut -c1-400)"
    printf '    go   ids: %s\n' "$(jq -r '[.leads[].id] | join(",")' "$tmpdir/go.$variant" | cut -c1-400)"
    failed=$((failed + 1))
    continue
  fi

  # id 集合一致：逐字段收敛差异。
  field_diff="$(jq -n --slurpfile n "$tmpdir/node.$variant" --slurpfile g "$tmpdir/go.$variant" '
    ($n[0].leads | map({key: .id, value: .}) | from_entries) as $nm
    | ($g[0].leads | map({key: .id, value: .}) | from_entries) as $gm
    | [ $nm | to_entries[] | .key as $id
        | select($gm[$id] != null)
        | { id: $id,
            fields: ((.value | keys) + ($gm[$id] | keys) | unique
                     | map(select($nm[$id][.] != $gm[$id][.])) ) }
        | select(.fields | length > 0) ]
  ')"

  if [ "$(printf '%s' "$field_diff" | jq 'length')" -gt 0 ]; then
    warn "存在差异 $(printf '%s' "$field_diff" | jq 'length') 条："
    printf '%s' "$field_diff" | jq -r '.[:20][] | "    \(.id): \(.fields | join(", "))"'
    failed=$((failed + 1))
  else
    warn "线索内容一致，但顶层响应不同（diff 见上）"
    printf '%s\n' "$diff_out" | head -20
    failed=$((failed + 1))
  fi
done

printf '\n=== 汇总 ===\n'
printf '  比较 %d 个分支，失败 %d\n' "$total" "$failed"
if [ "$failed" -gt 0 ]; then
  printf '✗ 对拍未通过\n' >&2
  exit 1
fi
printf '✓ 对拍通过\n'
