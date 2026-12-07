#!/usr/bin/env bash
# 重新生成 .ai/doc/ 下的包级 go doc 签名摘要（本地过程文件，不入库）。
# 用法：scripts/gen-ai-doc.sh [包路径...]（默认全量五个）
# 产物只含签名不含实现体，供 AI 会话按需 @ 引用，避免整读实现文件。
set -euo pipefail
cd "$(dirname "$0")/../apps/server"
out="../../.ai/doc"
mkdir -p "$out"
targets=${*:-"pkg/errs pkg/ctxs pkg/authz repository dto service"}
for p in $targets; do
  n=$(basename "$p")
  go doc -all "./internal/$p" > "$out/$n.txt" 2>&1 || true
  echo "$n: $(wc -l < "$out/$n.txt") 行"
done
