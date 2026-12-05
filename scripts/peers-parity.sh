#!/usr/bin/env bash
#
# 同行池 / 竞争对手 / 案例三个只读列表的对拍（Playbook §4 / D1：
# 同一 GET 分别打 Node 与 Go，深比较 JSON）。
#
# 覆盖四个请求：
#   GET /api/peers?scope=mine
#   GET /api/peers?scope=shared
#   GET /api/competitors
#   GET /api/case-studies
#
# 用法：
#   scripts/peers-parity.sh
#   scripts/peers-parity.sh --node <url> --go <url> --token <t>
#   scripts/peers-parity.sh --dry-run            # 只检查依赖与连通性，不比较
#   scripts/peers-parity.sh --only peers-shared  # 只比其中一个请求
#
# 环境变量（都可由同名命令行参数覆盖）：
#   NODE_BASE_URL   Node 系统地址，缺省 http://127.0.0.1:3100
#   GO_BASE_URL     本仓库后端地址，缺省 http://127.0.0.1:8080
#   PARITY_TOKEN    两边通用的 Bearer 令牌
#
# 退出码：0 = 全部一致；1 = 有差异或不一致；2 = 用法 / 环境问题。
#
# 比较口径：
#   - 列表按 id 排序后再比，避免顺序噪声（排序本身不是契约的一部分，只看集合内容）。
#   - 不忽略任何字段：三个端点都在两边做过列改名与兜底映射，逐字段比对；
#     NULL 与 "" 的差异会如实报出来（competitors/case-studies 的可空列应当都是 null）。
#   - peers 的三个计数必须一起比：Node 的 peerPoolCounts 由同一批过滤结果推出，
#     Go 侧若列表对但计数错，同样判不一致。
#   - 两边必须用**同一个用户**的令牌：可见性走 canSeeOwner，换人结果就变了。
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
ONLY=""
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
    --only)
      [ $# -ge 2 ] || die "--only 需要一个值"
      ONLY="$2"; shift 2 ;;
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

# 每个用例：名字|路径|jq 规范化表达式（列表按 id 排序；peers 顶层键全部保留）。
CASES=(
  "peers-mine|/api/peers?scope=mine|.peers = ((.peers // []) | sort_by(.id))"
  "peers-shared|/api/peers?scope=shared|.peers = ((.peers // []) | sort_by(.id))"
  "competitors|/api/competitors|.competitors = ((.competitors // []) | sort_by(.id))"
  "case-studies|/api/case-studies|.caseStudies = ((.caseStudies // []) | sort_by(.id))"
)

select_cases() {
  if [ -z "$ONLY" ]; then
    printf '%s\n' "${CASES[@]}"
    return
  fi
  printf '%s\n' "${CASES[@]}" | grep -F -- "$ONLY|"
}

# 先校验 --only：select_cases 在进程替换的子 shell 里执行，里面的 die 退出码拿不到。
if [ -n "$ONLY" ]; then
  case "$ONLY" in
    peers-mine|peers-shared|competitors|case-studies) ;;
    *) die "无效 --only：$ONLY（只接受 peers-mine|peers-shared|competitors|case-studies）" ;;
  esac
fi

# check_case <name> <base> <token> <path>：dry-run 的连通性检查。
check_case() {
  local name="$1" base="$2" token="$3" path="$4" code
  if ! code="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 \
      -H "Authorization: Bearer $token" "$base$path" 2>"$tmpdir/curl.err")"; then
    printf '  %-4s %s%s → 连不上（%s）\n' "$name" "$base" "$path" \
      "$(tr -d '\n' <"$tmpdir/curl.err")" >&2
    exit 1
  fi
  case "$code" in
    200) printf '  %-4s %s%s → 200\n' "$name" "$base" "$path" ;;
    401|403) die "$name 鉴权失败（HTTP $code），检查令牌" 1 ;;
    *) die "$name $path 返回 HTTP $code" 1 ;;
  esac
}

# fetch <base> <token> <path> <filter> → stdout 为规范化后的 JSON。
fetch() {
  local base="$1" token="$2" path="$3" filter="$4" url body
  url="$base$path"
  if ! body="$(curl -sS --max-time 20 --fail-with-body \
      -H "Authorization: Bearer $token" \
      -H 'Accept: application/json' \
      "$url" 2>"$tmpdir/curl.err")"; then
    printf '请求失败（curl exit %s）：%s\n  %s\n' "$?" "$url" \
      "$(tr -d '\n' <"$tmpdir/curl.err")" >&2
    return 1
  fi
  printf '%s' "$body" | jq -S "$filter"
}

tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/peers-parity.XXXXXX")"
trap '[ -n "$tmpdir" ] && rm -rf "$tmpdir"' EXIT

info "Node：$NODE_BASE_URL"
info "Go  ：$GO_BASE_URL"

if [ "$DRY_RUN" -eq 1 ]; then
  while IFS='|' read -r name path filter; do
    info "端点：$path（$name）"
    check_case "node" "$NODE_BASE_URL" "$NODE_TOKEN" "$path"
    check_case "go" "$GO_BASE_URL" "$GO_TOKEN" "$path"
  done < <(select_cases)
  info "dry-run 通过，未做比较"
  exit 0
fi

failed=0
while IFS='|' read -r name path filter; do
  printf '\n=== %s（%s）===\n' "$name" "$path"
  if ! fetch "$NODE_BASE_URL" "$NODE_TOKEN" "$path" "$filter" >"$tmpdir/node"; then
    warn "Node 侧取数失败，判为不一致"
    failed=1
    continue
  fi
  if ! fetch "$GO_BASE_URL" "$GO_TOKEN" "$path" "$filter" >"$tmpdir/go"; then
    warn "Go 侧取数失败，判为不一致"
    failed=1
    continue
  fi

  printf '  条数：node=%s go=%s\n' \
    "$(jq '[to_entries[] | select(.value | type == "array") | .value | length] | add // 0' "$tmpdir/node")" \
    "$(jq '[to_entries[] | select(.value | type == "array") | .value | length] | add // 0' "$tmpdir/go")"

  if diff_out="$(diff -u "$tmpdir/node" "$tmpdir/go")"; then
    printf '  ✓ 一致\n'
    continue
  fi

  failed=1
  warn "存在差异："
  printf '%s\n' "$diff_out" | head -30
done < <(select_cases)

if [ "$failed" -ne 0 ]; then
  printf '\n✗ 对拍未通过\n' >&2
  exit 1
fi
printf '\n✓ 对拍通过\n'
exit 0
