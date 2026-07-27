#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_BIN="${GO_BIN:-go}"

cd "$ROOT"
mkdir -p .local .gocache

GOCACHE="$ROOT/.gocache" \
"$GO_BIN" run ./cmd/backend \
  -db "${BACKEND_DB:-.local/app.db}" \
  -migrations migrations \
  -python "${PYTHON_BIN:-python3}" \
  -sidecar analysis/sidecar.py \
  -migrate-only
