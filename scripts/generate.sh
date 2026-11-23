#!/usr/bin/env bash
# Generate Go + gRPC stubs from synced protos.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT}"

if [[ ! -d proto/v1 ]] || [[ -z "$(ls -A proto/v1/*.proto 2>/dev/null || true)" ]]; then
  echo "no protos in proto/v1 — run make proto-sync first" >&2
  exit 1
fi

if ! command -v buf >/dev/null 2>&1; then
  echo "buf not found; install https://buf.build/docs/installation" >&2
  exit 1
fi

rm -rf gen/proto/v1
mkdir -p gen/proto/v1
buf dep update
buf generate

echo "generated stubs in gen/proto/v1"

"${ROOT}/scripts/proto-leak-check.sh"
