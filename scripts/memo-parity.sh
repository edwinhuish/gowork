#!/usr/bin/env bash
#
# 备忘列表对拍（Playbook §4 / D1：同一 GET 分别打 Node 与 Go，深比较 JSON）。
#
# 用法：
#   scripts/memo-parity.sh
#   scripts/memo-parity.sh --node <url> --go <url> --token <t>
#   scripts/memo-parity.sh --trash             # 对拍回收站（?trash=true）
#   scripts/memo-parity.sh --variant active    # 等价于缺省；--variant trash 等价于 --trash
#   scripts/memo-parity.sh --dry-run           # 只检查依赖与连通性，不比较
#
# 环境变量（都可由同名命令行参数覆盖）：
#   NODE_BASE_URL   Node 系统地址，缺省 http://127.0.0.1:3100
#   GO_BASE_URL     本仓库后端地址，缺省 http://127.0.0.1:8080
#   PARITY_TOKEN    两边通用的 Bearer 令牌
#
# 退出码：0 = 全部一致；1 = 有差异或不一致；2 = 用法 / 环境问题。
#
# 比较口径：
#   - memos 按 id 排序后再比，避免顺序噪声。
#   - 不忽略任何字段：备忘序列化每个键恒存在（content 等空值为 ""、deletedAt/updatedAt 无值为 ""），
#     两边逐字段一致。出现差异通常说明空值兜底或字段映射与 Node 不一致。
#   - 两边必须用**同一个用户**的令牌：canSeePersonalData 只看 ownerId，
#     换了用户看到的备忘集合本就不同，那不是差异。
#
# 只在仓库根执行；脚本不写任何文件，输出走 stdout/stderr。

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

NODE_BASE_URL="${NODE_BASE_URL:-http://127.0.0.1:3100}"
GO_BASE_URL="${GO_BASE_URL:-http://127.0.0.1:8080}"
PARITY_TOKEN="${PARITY_TOKEN:-}"
NODE_TOKEN=""
GO_TOKEN=""
VARIANT="active"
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
    --trash)
      VARIANT="trash"; shift ;;
    --variant)
      [ $# -ge 2 ] || die "--variant 需要一个值（active|trash）"
      VARIANT="$2"; shift 2 ;;
    --dry-run)
      DRY_RUN=1; shift ;;
    -h|--help)
      usage; exit 0 ;;
    *)
      die "未知参数：$1（--help 查看用法）" ;;
  esac
done

case "$VARIANT" in
  active) QUERY="" ;;
  trash)  QUERY="?trash=true" ;;
  *) die "无效 --variant：$VARIANT（只接受 active|trash）" ;;
esac

command -v curl >/dev/null 2>&1 || die "缺少 curl"
command -v jq   >/dev/null 2>&1 || die "缺少 jq（JSON 深比较与排序都靠它）"

NODE_TOKEN="${NODE_TOKEN:-$PARITY_TOKEN}"
GO_TOKEN="${GO_TOKEN:-$PARITY_TOKEN}"
[ -n "$NODE_TOKEN" ] || die "需要 Node 侧令牌：--node-token 或 PARITY_TOKEN"
[ -n "$GO_TOKEN" ]   || die "需要 Go 侧令牌：--go-token 或 PARITY_TOKEN"

strip_base() { printf '%s' "${1%/}"; }
NODE_BASE_URL="$(strip_base "$NODE_BASE_URL")"
GO_BASE_URL="$(strip_base "$GO_BASE_URL")"

# check_endpoint <name> <base> <token>：dry-run 用的连通性检查。
check_endpoint() {
  local name="$1" base="$2" token="$3" code
  if ! code="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 \
      -H "Authorization: Bearer $token" "$base/api/memos$QUERY" 2>"$tmpdir/curl.err")"; then
    printf '  %-4s %s → 连不上（%s）\n' "$name" "$base" "$(tr -d '\n' <"$tmpdir/curl.err")" >&2
    exit 1
  fi
  case "$code" in
    200) printf '  %-4s %s → 200\n' "$name" "$base" ;;
    401|403) die "$name 鉴权失败（HTTP $code），检查令牌" 1 ;;
    *) die "$name /api/memos$QUERY 返回 HTTP $code" 1 ;;
  esac
}

# fetch <base> <token> → stdout 为规范化后的 JSON（键排序、memos 按 id 排序）
fetch() {
  local base="$1" token="$2" url body status
  url="$base/api/memos$QUERY"
  if ! body="$(curl -sS --max-time 20 --fail-with-body \
      -H "Authorization: Bearer $token" \
      -H 'Accept: application/json' \
      "$url" 2>"$tmpdir/curl.err")"; then
    status=$?
    printf '请求失败（curl exit %s）：%s\n  %s\n' "$status" "$url" \
      "$(tr -d '\n' <"$tmpdir/curl.err")" >&2
    return 1
  fi
  printf '%s' "$body" | jq -S '.memos = ((.memos // []) | sort_by(.id))'
}

tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/memo-parity.XXXXXX")"
trap '[ -n "$tmpdir" ] && rm -rf "$tmpdir"' EXIT

info "Node：$NODE_BASE_URL"
info "Go  ：$GO_BASE_URL"
info "变体：$VARIANT（/api/memos$QUERY）"

if [ "$DRY_RUN" -eq 1 ]; then
  check_endpoint "node" "$NODE_BASE_URL" "$NODE_TOKEN"
  check_endpoint "go" "$GO_BASE_URL" "$GO_TOKEN"
  info "dry-run 通过，未做比较"
  exit 0
fi

if ! fetch "$NODE_BASE_URL" "$NODE_TOKEN" >"$tmpdir/node"; then
  warn "Node 侧取数失败，判为不一致"
  exit 1
fi
if ! fetch "$GO_BASE_URL" "$GO_TOKEN" >"$tmpdir/go"; then
  warn "Go 侧取数失败，判为不一致"
  exit 1
fi

node_count="$(jq '.memos | length' "$tmpdir/node")"
go_count="$(jq '.memos | length' "$tmpdir/go")"
printf '\n  条数：node=%s go=%s\n' "$node_count" "$go_count"

if diff_out="$(diff -u "$tmpdir/node" "$tmpdir/go")"; then
  printf '  ✓ 一致\n'
  printf '\n✓ 对拍通过\n'
  exit 0
fi

# id 集合不同：多半是可见性（canSeePersonalData）口径不同，直接列出来。
if ! jq -e --slurpfile g "$tmpdir/go" \
    '. as $n | ($n.memos | map(.id) | sort) == ($g[0].memos | map(.id) | sort)' \
    "$tmpdir/node" >/dev/null 2>&1; then
  warn "备忘 id 集合不一致（Node 与 Go 看到的备忘不同）"
  printf '    node ids: %s\n' "$(jq -r '[.memos[].id] | join(",")' "$tmpdir/node" | cut -c1-400)"
  printf '    go   ids: %s\n' "$(jq -r '[.memos[].id] | join(",")' "$tmpdir/go" | cut -c1-400)"
  printf '\n✗ 对拍未通过\n' >&2
  exit 1
fi

# id 集合一致：逐字段收敛差异。
field_diff="$(jq -n --slurpfile n "$tmpdir/node" --slurpfile g "$tmpdir/go" '
  ($n[0].memos | map({key: .id, value: .}) | from_entries) as $nm
  | ($g[0].memos | map({key: .id, value: .}) | from_entries) as $gm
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
else
  warn "备忘内容一致，但顶层响应不同（diff 见下）"
  printf '%s\n' "$diff_out" | head -20
fi
printf '\n✗ 对拍未通过\n' >&2
exit 1
