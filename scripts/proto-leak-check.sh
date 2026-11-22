#!/usr/bin/env bash
# Fail if the vendored protos or generated stubs contain internal details or
# API surface the MCP server does not call. Run by proto-sync.sh and CI.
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
)
# Maintainers can keep extra patterns (internal component or host names) in a
# file outside this repository, one extended regex per line.
if [[ -n "${PROTO_LEAK_EXTRA_PATTERNS_FILE:-}" ]]; then
  while IFS= read -r line; do
    [[ -z "${line}" || "${line}" == \#* ]] || PATTERNS+=("${line}")
  done <"${PROTO_LEAK_EXTRA_PATTERNS_FILE}"
fi
for p in "${PATTERNS[@]}" '//'; do
  if hits="$(grep -nE -- "${p}" proto/v1/*.proto | grep -vE 'https://(noderings\.com|api\.noderings\.com)' || true)" && [[ -n "${hits}" ]]; then
    fail "pattern ${p} found in proto/v1:"
    echo "${hits}" | head -20 >&2
  fi
done
# Generated stubs embed the proto descriptors, so check them too (Go comments
# are expected there, so '//' is not checked).
for p in "${PATTERNS[@]}"; do
  if hits="$(grep -nE -- "${p}" gen/proto/v1/*.go | grep -vE 'https://(noderings\.com|api\.noderings\.com)' || true)" && [[ -n "${hits}" ]]; then
    fail "pattern ${p} found in gen/proto/v1:"
    echo "${hits}" | head -20 >&2
  fi
done

# 2. Every RPC in the protos must be on the allow-list.
allowed="$(grep -vE '^\s*(#|$|type )' scripts/proto-allowlist.txt | sed 's/[[:space:]]//g' | sort -u)"
present="$(awk '/^service /{s=$2} /^[[:space:]]*rpc /{r=$2; sub(/\(.*/, "", r); print s "." r}' proto/v1/*.proto | sort -u)"
extra="$(comm -13 <(echo "${allowed}") <(echo "${present}"))"
if [[ -n "${extra}" ]]; then
  fail "RPCs not on scripts/proto-allowlist.txt:"
  echo "${extra}" >&2
fi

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
