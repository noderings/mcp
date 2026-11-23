#!/usr/bin/env bash
# Fail if the vendored protos or generated stubs contain internal details or
# API surface the MCP server does not call. Run by generate.sh and CI.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT}"

status=0
fail() {
  echo "proto-leak-check: $1" >&2
  status=1
}

# 1. Internal infrastructure, credentials and admin surface.
PATTERNS=(
  '\.svc\b'
  'cluster\.local'
  '\.internal\b'
  '\b10\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\b'
  '\b172\.(1[6-9]|2[0-9]|3[01])\.[0-9]{1,3}\.[0-9]{1,3}\b'
  '\b192\.168\.[0-9]{1,3}\.[0-9]{1,3}\b'
  '[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}'
  '/v1/admin'
  '[Ee]nforcement[A-Z_]'
  '[Ii]mpersonat'
  'x-acting-user'
  '\b(Stripe|stripe_|PayPal|paypal_)'
  '\b(UsageReport|RecordUsage|Webhook|Payout|ConnectAccount|PaymentMethod|MetricsCredential|HookScript)'
  '\b(GetVNCConsole|ConsumeVNCConsoleSession|kubeconfig|session_token|client_secret|payment_method_token)\b'
  # Fields scripts/proto-public-surface.py strips. If that step is skipped,
  # these fail the check. user_data must not match cloud_init_user_data_id.
  '\bpassword\b'
  '\bproxmox_cpu_type\b'
  '\bpayment_method_brand\b'
  '\bpayment_method_last4\b'
  '(^|[^_])user_data([^_]|$)'
)
# Maintainers can keep extra patterns (internal component or host names) in a
# file outside this repository, one extended regex per line.
if [[ -n "${PROTO_LEAK_EXTRA_PATTERNS_FILE:-}" ]]; then
  while IFS= read -r line; do
    [[ -z "${line}" || "${line}" == \#* ]] || PATTERNS+=("${line}")
  done <"${PROTO_LEAK_EXTRA_PATTERNS_FILE}"
fi

# Public NodeRings URLs are allowed. Remove only the URL text before matching,
# so anything else on the same line is still checked.
scan() {
  local pattern="$1"
  shift
  local f
  for f in "$@"; do
    sed -E 's#https://(api\.)?noderings\.com##g' "${f}" | grep -nE -- "${pattern}" | sed "s#^#${f}:#" || true
  done
}

for p in "${PATTERNS[@]}" '//'; do
  hits="$(scan "${p}" proto/v1/*.proto)"
  if [[ -n "${hits}" ]]; then
    fail "pattern ${p} found in proto/v1:"
    echo "${hits}" | head -20 >&2
  fi
done
# Generated stubs embed the proto descriptors, so check them too (Go comments
# are expected there, so '//' is not checked).
for p in "${PATTERNS[@]}"; do
  hits="$(scan "${p}" gen/proto/v1/*.go)"
  if [[ -n "${hits}" ]]; then
    fail "pattern ${p} found in gen/proto/v1:"
    echo "${hits}" | head -20 >&2
  fi
done

# 2. Every RPC in the protos and in the generated gRPC stubs must be on the
#    allow-list, and every allow-listed RPC must be generated.
allowed="$(grep -vE '^\s*(#|$|type )' scripts/proto-allowlist.txt | sed 's/[[:space:]]//g' | sort -u)"
in_proto="$(awk '/^service /{s=$2} /^[[:space:]]*rpc /{r=$2; sub(/\(.*/, "", r); print s "." r}' proto/v1/*.proto | sort -u)"
in_gen="$(grep -hoE '"/proto\.v1\.[A-Za-z0-9_]+/[A-Za-z0-9_]+"' gen/proto/v1/*_grpc.pb.go | tr -d '"' | sed -E 's#^/proto\.v1\.##; s#/#.#' | sort -u)"

extra="$(comm -13 <(echo "${allowed}") <(echo "${in_proto}"))"
[[ -z "${extra}" ]] || { fail "RPCs in proto/v1 not on scripts/proto-allowlist.txt:"; echo "${extra}" >&2; }
extra="$(comm -13 <(echo "${allowed}") <(echo "${in_gen}"))"
[[ -z "${extra}" ]] || { fail "RPCs in gen/proto/v1 not on scripts/proto-allowlist.txt (stale stubs? run make generate):"; echo "${extra}" >&2; }
missing="$(comm -23 <(echo "${allowed}") <(echo "${in_gen}"))"
[[ -z "${missing}" ]] || { fail "allow-listed RPCs missing from gen/proto/v1 (run make generate):"; echo "${missing}" >&2; }

# 3. Generated stubs must not reference files that are no longer vendored.
for f in gen/proto/v1/*.pb.go; do
  base="$(basename "${f}")"
  src="${base%%.pb.go}"
  src="${src%%_grpc}"
  [[ -f "proto/v1/${src}.proto" ]] || fail "stale generated file ${f} (no proto/v1/${src}.proto)"
done

if [[ "${status}" -eq 0 ]]; then
  echo "proto-leak-check: ok"
fi
exit "${status}"
