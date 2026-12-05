#!/usr/bin/env bash
#
# 客户列表对拍（Playbook §4 / D1：同一 GET 分别打 Node 与 Go，深比较 JSON）。
#
# 用法：
#   scripts/customer-parity.sh                         # 缺省：scope=mine 与 scope=public 各比一次
#   scripts/customer-parity.sh --scope public          # 只比一个 scope（可重复给）
#   scripts/customer-parity.sh --node TOKEN --go TOKEN # 两边登录令牌不同时分别指定
#   scripts/customer-parity.sh --dry-run               # 只检查依赖与连通性，不比较
#
# 环境变量（都可由同名命令行参数覆盖）：
#   NODE_BASE_URL   Node 系统地址，缺省 http://127.0.0.1:3100
#   GO_BASE_URL     本仓库后端地址，缺省 http://127.0.0.1:8080
#   PARITY_TOKEN    两边通用的 Bearer 令牌
#   PARITY_SCOPE    要比较的 scope，逗号分隔，缺省 mine,public
#
# 退出码：0 = 全部一致；1 = 有差异或不一致；2 = 用法 / 环境问题。
#
# 比较口径（与 Playbook D1 一致）：
#   - 忽略 updatedAt（两边时间戳精度/写入时机不同，天然可比性差）。
#   - customers 按 id 排序后再比，避免顺序噪声。
#   - 唯一登记的已知差异是「pendingIntelligence 只有基础列、缺 Node 的展示字段」，
#     它单独汇报、不判红，避免同一个待补项每天报错。补列后应删掉这一例外。
#
# 只在仓库根执行；脚本不写任何文件，输出走 stdout/stderr。

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

NODE_BASE_URL="${NODE_BASE_URL:-http://127.0.0.1:3100}"
GO_BASE_URL="${GO_BASE_URL:-http://127.0.0.1:8080}"
PARITY_TOKEN="${PARITY_TOKEN:-}"
PARITY_SCOPE="${PARITY_SCOPE:-mine,public}"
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
  # 只取文件头注释（到第一个空行前的 # 行为止），不把正文代码带出来。
  awk 'NR==1 {next} /^#/ {sub(/^# ?/, ""); print; next} {exit}' "${BASH_SOURCE[0]}"
}

while [ $# -gt 0 ]; do
  case "$1" in
    --scope)
      [ $# -ge 2 ] || die "--scope 需要一个值（mine|public|team）"
      PARITY_SCOPE="$2"; shift 2 ;;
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

# check_endpoint <name> <base> <token>：dry-run 用的连通性检查。
check_endpoint() {
  local name="$1" base="$2" token="$3" code
  if ! code="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 \
      -H "Authorization: Bearer $token" "$base/api/customers?scope=mine" 2>"$tmpdir/curl.err")"; then
    printf '  %-4s %s → 连不上（%s）\n' "$name" "$base" "$(tr -d '\n' <"$tmpdir/curl.err")" >&2
    exit 1
  fi
  case "$code" in
    200) printf '  %-4s %s → 200\n' "$name" "$base" ;;
    401|403) die "$name 鉴权失败（HTTP $code），检查令牌" 1 ;;
    *) die "$name /api/customers 返回 HTTP $code" 1 ;;
  esac
}

# fetch <base> <token> <scope> → stdout 为规范化后的 JSON（键排序、customers 按 id 排序、去 updatedAt）
fetch() {
  local base="$1" token="$2" scope="$3" url body status
  url="$base/api/customers?scope=$scope"
  # --fail-with-body：4xx/5xx 也把响应体留下，便于把状态码写进错误信息。
  if ! body="$(curl -sS --max-time 20 --fail-with-body \
      -H "Authorization: Bearer $token" \
      -H 'Accept: application/json' \
      "$url" 2>"$tmpdir/curl.err")"; then
    status=$?
    printf '请求失败（curl exit %s）：%s\n  %s\n' "$status" "$url" \
      "$(tr -d '\n' <"$tmpdir/curl.err")" >&2
    return 1
  fi
  printf '%s' "$body" | jq -S '
    del(.updatedAt)
    | .customers = ((.customers // []) | sort_by(.id) | map(del(.updatedAt)))
  '
}

# 比较按 scope 串行执行，结果直接打到 stdout，避免并发输出互相穿插。
tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/customer-parity.XXXXXX")"
trap '[ -n "$tmpdir" ] && rm -rf "$tmpdir"' EXIT

info "Node：$NODE_BASE_URL"
info "Go  ：$GO_BASE_URL"
info "scope：$PARITY_SCOPE"

# ---- dry-run：只确认两个服务都在应答、令牌可用 ----
if [ "$DRY_RUN" -eq 1 ]; then
  check_endpoint "node" "$NODE_BASE_URL" "$NODE_TOKEN"
  check_endpoint "go" "$GO_BASE_URL" "$GO_TOKEN"
  info "dry-run 通过，未做比较"
  exit 0
fi

# 「已知差异」的定义：一条客户的差异字段清单里，除 pendingIntelligence 外没有别的字段。
JQ_ONLY_KNOWN='map(select(.fields | map(select(. != "pendingIntelligence")) | length == 0))'
JQ_REAL_DIFF='map(select(.fields | map(select(. != "pendingIntelligence")) | length != 0))'

IFS=',' read -r -a scopes <<<"$PARITY_SCOPE"
total=0
failed=0
known=0

for scope in "${scopes[@]}"; do
  scope="$(printf '%s' "$scope" | tr -d '[:space:]')"
  [ -n "$scope" ] || continue
  total=$((total + 1))

  printf '\n=== scope=%s ===\n' "$scope"
  if ! fetch "$NODE_BASE_URL" "$NODE_TOKEN" "$scope" >"$tmpdir/node.$scope"; then
    warn "Node 侧取数失败，跳过"
    failed=$((failed + 1))
    continue
  fi
  if ! fetch "$GO_BASE_URL" "$GO_TOKEN" "$scope" >"$tmpdir/go.$scope"; then
    warn "Go 侧取数失败，判为不一致"
    failed=$((failed + 1))
    continue
  fi

  # 先比总量，省得深比较把 500 条差异全打出来。
  node_count="$(jq '.customers | length' "$tmpdir/node.$scope")"
  go_count="$(jq '.customers | length' "$tmpdir/go.$scope")"
  printf '  条数：node=%s go=%s\n' "$node_count" "$go_count"
  printf '  计数：node=%s/%s go=%s/%s（mine/public）\n' \
    "$(jq -r '.mineCount // "-"' "$tmpdir/node.$scope")" \
    "$(jq -r '.publicCount // "-"' "$tmpdir/node.$scope")" \
    "$(jq -r '.mineCount // "-"' "$tmpdir/go.$scope")" \
    "$(jq -r '.publicCount // "-"' "$tmpdir/go.$scope")"

  if diff_out="$(diff -u "$tmpdir/node.$scope" "$tmpdir/go.$scope")"; then
    printf '  ✓ 一致\n'
    continue
  fi

  # 有差异：先看是不是「只在 Go 侧多/少、或字段值不同」，逐条落到 id 级。
  if ! jq -e --slurpfile g "$tmpdir/go.$scope" \
      '. as $n | ($n.customers | map(.id) | sort) == ($g[0].customers | map(.id) | sort)' \
      "$tmpdir/node.$scope" >/dev/null 2>&1; then
    warn "客户 id 集合不一致（Node 与 Go 看到的客户不同）"
    printf '    node ids: %s\n' "$(jq -r '[.customers[].id] | join(",")' "$tmpdir/node.$scope" | cut -c1-400)"
    printf '    go   ids: %s\n' "$(jq -r '[.customers[].id] | join(",")' "$tmpdir/go.$scope" | cut -c1-400)"
    failed=$((failed + 1))
    continue
  fi

  # id 集合一致时，逐条比字段；把差异字段名收敛成一行，方便定位。
  field_diff="$(jq -n --slurpfile n "$tmpdir/node.$scope" --slurpfile g "$tmpdir/go.$scope" '
    ($n[0].customers | map({key: .id, value: .}) | from_entries) as $nm
    | ($g[0].customers | map({key: .id, value: .}) | from_entries) as $gm
    | [ $nm | to_entries[] | .key as $id
        | select($gm[$id] != null)
        | { id: $id,
            fields: ((.value | keys) + ($gm[$id] | keys) | unique
                     | map(select($nm[$id][.] != $gm[$id][.])) ) }
        | select(.fields | length > 0) ]
  ')"

  if [ "$(printf '%s' "$field_diff" | jq 'length')" -eq 0 ]; then
    # 只剩顶层计数不同。
    warn "客户内容一致，但顶层计数不同；见上方 mine/public 计数"
    failed=$((failed + 1))
    continue
  fi

  # 已知差异过滤：差异字段只剩 pendingIntelligence 时归为已知（见文件头）。
  only_known="$(printf '%s' "$field_diff" | jq "${JQ_ONLY_KNOWN}")"
  real="$(printf '%s' "$field_diff" | jq "${JQ_REAL_DIFF}")"

  if [ "$(printf '%s' "$only_known" | jq 'length')" -gt 0 ]; then
    known=$((known + 1))
    printf '  ~ 已知差异 %s 条（仅 pendingIntelligence 展示字段缺失，登记见 .ai/memory/03-execution-log.md）\n' \
      "$(printf '%s' "$only_known" | jq 'length')"
  fi

  if [ "$(printf '%s' "$real" | jq 'length')" -gt 0 ]; then
    warn "存在未登记差异 $(printf '%s' "$real" | jq 'length') 条："
    printf '%s' "$real" | jq -r '.[:20][] | "    \(.id): \(.fields | join(", "))"'
    failed=$((failed + 1))
  else
    printf '  ✓ 除已知差异外一致\n'
  fi
done

printf '\n=== 汇总 ===\n'
printf '  比较 %d 个 scope，失败 %d，含已知差异 %d\n' "$total" "$failed" "$known"
if [ "$failed" -gt 0 ]; then
  printf '✗ 对拍未通过\n' >&2
  exit 1
fi
printf '✓ 对拍通过\n'
