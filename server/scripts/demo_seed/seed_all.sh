#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SERVER_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
CONFIG="${1:-config/config.yaml}"

cd "${SERVER_DIR}"
echo "==> [1/2] 导入演示租户全模块种子数据 (01~09) 与演示图片..."
go run ./cmd/dbinit -config "${CONFIG}" -mode demo-seed

echo "==> [2/2] 执行全量不变式对账校验 (I1~I10)..."
go run ./cmd/dbinit -config "${CONFIG}" -mode reconcile

echo "✓ 演示租户导入与零差异对账全部通过！"
