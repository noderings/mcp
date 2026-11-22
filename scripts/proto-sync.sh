#!/usr/bin/env bash
# Sync protobuf sources from the Noderings backend into this repo.
set -euo pipefail

BACKEND_DIR="${1:-../backend}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="${BACKEND_DIR}/proto/v1"
DST="${ROOT}/proto/v1"

if [[ ! -d "${SRC}" ]]; then
  echo "backend proto dir not found: ${SRC}" >&2
  echo "Pass BACKEND_DIR=/path/to/backend" >&2
  exit 1
fi

# MCP does not call these domains. Drop them so a full backend sync cannot
# publish gameserver, notification, or roadmap into this module.
# client, provider, iam, and subscription stay because their files import each
# other. scripts/proto-public-surface.py then removes unused credential,
# session, webhook, hook-script, and console fields. Removed field numbers
# are reserved.
EXCLUDE=(
  gameserver.proto
  gameserver_msgs.proto
  notification.proto
  notification_msgs.proto
  notification_services.proto
  roadmap.proto
  roadmap_services.proto
)

mkdir -p "${DST}"
rm -f "${DST}"/*.proto
cp -f "${SRC}"/*.proto "${DST}/"
for name in "${EXCLUDE[@]}"; do
  rm -f "${DST}/${name}"
done

# Rewrite go_package so generated code lives in this module.
# managed mode in buf.gen.yaml also sets the package; sed keeps source files consistent.
find "${DST}" -name '*.proto' -print0 | while IFS= read -r -d '' f; do
  sed -i.bak 's|option go_package = "github.com/noderings/backend/proto/v1";|option go_package = "github.com/noderings/mcp/gen/proto/v1";|g' "$f"
  rm -f "${f}.bak"
done

# Keep only the RPCs the MCP server calls (scripts/proto-allowlist.txt), the
# types they reach, and no comments. Then strip credential fields from what is
# left. scripts/generate.sh runs scripts/proto-leak-check.sh afterwards.
python3 "${ROOT}/scripts/proto-allowlist.py" "${ROOT}/scripts/proto-allowlist.txt" "${DST}"
python3 "${ROOT}/scripts/proto-public-surface.py" "${DST}"

# Mirror buf module config (deps) from backend when present.
if [[ -f "${BACKEND_DIR}/buf.yaml" ]]; then
  cp -f "${BACKEND_DIR}/buf.yaml" "${ROOT}/buf.yaml"
fi

echo "synced protos from ${SRC} -> ${DST}"
