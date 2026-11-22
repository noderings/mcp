#!/usr/bin/env bash
# Scripted OAuth 2.1 PKCE against a local or Tilt MCP resource server.
#
# GET /oauth/authorize stores a consent request and redirects to the consent
# UI with request_id. It does not issue a code. approved and organization_id
# on that GET are ignored. The code comes from
# POST /oauth/authorize/decision with the session cookie.
#
# ISSUER must match the gateway auth.mcpOAuth.issuer byte-for-byte:
#   make dev:  http://127.0.0.1:20000   (this script's default)
#   Tilt/VM:   https://<public-host>:20000
# A self-signed Tilt issuer needs OAUTH_CURL_INSECURE=1. Leave it unset for
# any issuer with a publicly trusted certificate.
#
# Prerequisites:
#   - MCP at RESOURCE (default http://127.0.0.1:8000/mcp)
#   - Session cookie for a user who belongs to ORG_ID
#
# Usage:
#   AUTH_TOKEN=<jwt> ORG_ID=<uuid> ./scripts/oauth-pkce-devenv.sh
#   AUTH_TOKEN=... ORG_ID=... EXPECT_ORG_TYPE=provider ./scripts/oauth-pkce-devenv.sh
#   OAUTH_CURL_INSECURE=1 ISSUER=https://<vm-ip>:20000 \
#     RESOURCE=https://<vm-ip>:8000/mcp \
#     AUTH_TOKEN=... ORG_ID=... ./scripts/oauth-pkce-devenv.sh
#
# Optional: CLIENT_ID (default noderings-mcp), ISSUER, RESOURCE, REDIRECT_URI
set -euo pipefail

ISSUER="${ISSUER:-http://127.0.0.1:20000}"
RESOURCE="${RESOURCE:-http://127.0.0.1:8000/mcp}"
CLIENT_ID="${CLIENT_ID:-noderings-mcp}"
REDIRECT_URI="${REDIRECT_URI:-http://127.0.0.1/callback}"
AUTH_TOKEN="${AUTH_TOKEN:?AUTH_TOKEN (session JWT) is required}"
ORG_ID="${ORG_ID:?ORG_ID is required}"
EXPECT_ORG_TYPE="${EXPECT_ORG_TYPE:-}"

if ! command -v jq >/dev/null 2>&1; then
  echo "jq is required" >&2
  exit 1
fi

RESP_BODY="$(mktemp)"
trap 'rm -f "${RESP_BODY}"' EXIT

# issuer_curl skips TLS verification only when OAUTH_CURL_INSECURE=1.
issuer_curl() {
  if [[ "${OAUTH_CURL_INSECURE:-}" == "1" ]]; then
    curl -sS --insecure "$@"
  else
    curl -sS "$@"
  fi
}

redirect_location() {
  awk 'BEGIN{IGNORECASE=1} /^location:/{print $2; exit}' | tr -d '\r'
}

query_param() {
  python3 -c 'import urllib.parse,sys
q=urllib.parse.parse_qs(urllib.parse.urlparse(sys.argv[1]).query)
print(q.get(sys.argv[2], [""])[0])' "$1" "$2"
}

VERIFIER="$(openssl rand -base64 48 | tr -d '=+/' | cut -c1-64)"
CHALLENGE="$(printf '%s' "$VERIFIER" | openssl dgst -binary -sha256 | openssl base64 -A | tr '+/' '-_' | tr -d '=')"
STATE="$(openssl rand -hex 8)"

LOC="$(issuer_curl -D - -o "${RESP_BODY}" -G \
  --cookie "auth_token=${AUTH_TOKEN}" \
  "${ISSUER}/oauth/authorize" \
  --data-urlencode "response_type=code" \
  --data-urlencode "client_id=${CLIENT_ID}" \
  --data-urlencode "redirect_uri=${REDIRECT_URI}" \
  --data-urlencode "code_challenge=${CHALLENGE}" \
  --data-urlencode "code_challenge_method=S256" \
  --data-urlencode "resource=${RESOURCE}" \
  --data-urlencode "scope=mcp:tools" \
  --data-urlencode "state=${STATE}" \
  | redirect_location)"

if [[ -z "${LOC}" ]]; then
  echo "authorize did not redirect: $(cat "${RESP_BODY}")" >&2
  exit 1
fi

REQUEST_ID="$(query_param "${LOC}" request_id)"
if [[ -z "${REQUEST_ID}" ]]; then
  echo "no request_id in consent redirect: ${LOC}" >&2
  exit 1
fi

DECISION_JSON="$(jq -n \
  --arg request_id "${REQUEST_ID}" \
  --arg organization_id "${ORG_ID}" \
  '{request_id:$request_id, decision:"approve", organization_id:$organization_id}')"

LOC="$(issuer_curl -D - -o "${RESP_BODY}" -X POST \
  --cookie "auth_token=${AUTH_TOKEN}" \
  -H 'Content-Type: application/json' \
  --data "${DECISION_JSON}" \
  "${ISSUER}/oauth/authorize/decision" \
  | redirect_location)"

if [[ -z "${LOC}" ]]; then
  echo "decision did not redirect: $(cat "${RESP_BODY}")" >&2
  exit 1
fi

CODE="$(query_param "${LOC}" code)"
GOT_STATE="$(query_param "${LOC}" state)"
if [[ -z "${CODE}" ]]; then
  echo "no code in decision redirect: ${LOC}" >&2
  exit 1
fi
if [[ "${GOT_STATE}" != "${STATE}" ]]; then
  echo "state mismatch in decision redirect: ${LOC}" >&2
  exit 1
fi

TOKEN_JSON="$(issuer_curl -X POST "${ISSUER}/oauth/token" \
  -H 'Content-Type: application/x-www-form-urlencoded' \
  --data-urlencode "grant_type=authorization_code" \
  --data-urlencode "code=${CODE}" \
  --data-urlencode "redirect_uri=${REDIRECT_URI}" \
  --data-urlencode "client_id=${CLIENT_ID}" \
  --data-urlencode "code_verifier=${VERIFIER}" \
  --data-urlencode "resource=${RESOURCE}")"

ACCESS="$(echo "${TOKEN_JSON}" | jq -r '.access_token // empty')"
if [[ -z "${ACCESS}" ]]; then
  echo "token exchange failed: ${TOKEN_JSON}" >&2
  exit 1
fi

WELL_KNOWN="$(python3 -c "import urllib.parse; u=urllib.parse.urlparse('''${RESOURCE}'''); print(f'{u.scheme}://{u.netloc}/.well-known/oauth-protected-resource{u.path}')")"
META="$(curl -sS "${WELL_KNOWN}")"
echo "protected-resource: ${META}" | jq . 2>/dev/null || echo "${META}"

LIST="$(curl -sS -X POST "${RESOURCE}" \
  -H "Authorization: Bearer ${ACCESS}" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}')"

NAMES="$(echo "${LIST}" | jq -r '.. | objects | select(has("name")) | .name' 2>/dev/null | sort -u || true)"
echo "tools/list names:"
echo "${NAMES}"

if [[ -n "${EXPECT_ORG_TYPE}" ]]; then
  case "${EXPECT_ORG_TYPE}" in
    client)
      echo "${NAMES}" | grep -q 'list_virtual_machines' || { echo "expected client VM tools" >&2; exit 1; }
      if echo "${NAMES}" | grep -q 'list_nodes'; then
        echo "client must not see list_nodes" >&2
        exit 1
      fi
      ;;
    provider)
      echo "${NAMES}" | grep -q 'list_nodes' || { echo "expected provider list_nodes" >&2; exit 1; }
      if echo "${NAMES}" | grep -q 'create_virtual_machine'; then
        echo "provider must not see create_virtual_machine" >&2
        exit 1
      fi
      ;;
    *)
      echo "unknown EXPECT_ORG_TYPE=${EXPECT_ORG_TYPE}" >&2
      exit 1
      ;;
  esac
fi

echo "ok"
