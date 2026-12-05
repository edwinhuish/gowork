#!/usr/bin/env bash
#
# 计划模板列表对拍（Playbook §4 / D1：同一 GET 分别打 Node 与 Go，深比较 JSON）。
#
# 用法：
#   scripts/plan-template-parity.sh
#   scripts/plan-template-parity.sh --node <url> --go <url> --token <t>
#   scripts/plan-template-parity.sh --dry-run           # 只检查依赖与连通性，不比较
#
# 环境变量（都可由同名命令行参数覆盖）：
#   NODE_BASE_URL   Node 系统地址，缺省 http://127.0.0.1:3100
#   GO_BASE_URL     本仓库后端地址，缺省 http://127.0.0.1:8080
#   PARITY_TOKEN    两边通用的 Bearer 令牌
#
# 退出码：0 = 全部一致；1 = 有差异或不一致；2 = 用法 / 环境问题。
#
# 比较口径：
#   - templates 按 id 排序后再比，避免顺序噪声（服务端本身已按 sortOrder 升序、同序内
#     updatedAt 倒序，但排序稳定性不是契约的一部分，对拍只看集合内容）。
#   - 不忽略任何字段：计划模板序列化每个键恒存在（空值多为 ""），两边逐字段一致；
#     库列改名（section_name → section、output_text → output）已在两边映射后比对，
#     不比对原始库列。
#   - 两边必须用**同一个用户**的令牌：canSeePersonalData 只看 ownerId。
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

NODE_BASE_URL="${NODE_BASE_URL%/}"
GO_BASE_URL="${GO_BASE_URL%/}"

check_endpoint() {
  local name="$1" base="$2" token="$3" code
  if ! code="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 \
      -H "Authorization: Bearer $token" "$base/api/plan-templates" 2>"$tmpdir/curl.err")"; then
    printf '  %-4s %s → 连不上（%s）\n' "$name" "$base" "$(tr -d '\n' <"$tmpdir/curl.err")" >&2
    exit 1
  fi
  case "$code" in
    200) printf '  %-4s %s → 200\n' "$name" "$base" ;;
    401|403) die "$name 鉴权失败（HTTP $code），检查令牌" 1 ;;
    *) die "$name /api/plan-templates 返回 HTTP $code" 1 ;;
  esac
}

# fetch <base> <token> → stdout 为规范化后的 JSON（键排序、templates 按 id 排序）
fetch() {
  local base="$1" token="$2" url body
  url="$base/api/plan-templates"
  if ! body="$(curl -sS --max-time 20 --fail-with-body \
      -H "Authorization: Bearer $token" \
      -H 'Accept: application/json' \
      "$url" 2>"$tmpdir/curl.err")"; then
    printf '请求失败（curl exit %s）：%s\n  %s\n' "$?" "$url" \
      "$(tr -d '\n' <"$tmpdir/curl.err")" >&2
    return 1
  fi
  printf '%s' "$body" | jq -S '.templates = ((.templates // []) | sort_by(.id))'
}

tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/plan-template-parity.XXXXXX")"
trap '[ -n "$tmpdir" ] && rm -rf "$tmpdir"' EXIT

info "Node：$NODE_BASE_URL"
info "Go  ：$GO_BASE_URL"
info "端点：/api/plan-templates"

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

printf '\n  条数：node=%s go=%s\n' \
  "$(jq '.templates | length' "$tmpdir/node")" "$(jq '.templates | length' "$tmpdir/go")"

if diff_out="$(diff -u "$tmpdir/node" "$tmpdir/go")"; then
  printf '  ✓ 一致\n\n✓ 对拍通过\n'
  exit 0
fi

# id 集合不同：多半是可见性（canSeePersonalData）口径不同，直接列出来。
if ! jq -e --slurpfile g "$tmpdir/go" \
    '. as $n | ($n.templates | map(.id) | sort) == ($g[0].templates | map(.id) | sort)' \
    "$tmpdir/node" >/dev/null 2>&1; then
  warn "计划模板 id 集合不一致（Node 与 Go 看到的模板不同）"
  printf '    node ids: %s\n' "$(jq -r '[.templates[].id] | join(",")' "$tmpdir/node" | cut -c1-400)"
  printf '    go   ids: %s\n' "$(jq -r '[.templates[].id] | join(",")' "$tmpdir/go" | cut -c1-400)"
  printf '\n✗ 对拍未通过\n' >&2
  exit 1
fi

field_diff="$(jq -n --slurpfile n "$tmpdir/node" --slurpfile g "$tmpdir/go" '
  ($n[0].templates | map({key: .id, value: .}) | from_entries) as $nm
  | ($g[0].templates | map({key: .id, value: .}) | from_entries) as $gm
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
  warn "模板内容一致，但顶层响应不同（diff 见下）"
  printf '%s\n' "$diff_out" | head -20
fi
printf '\n✗ 对拍未通过\n' >&2
exit 1
