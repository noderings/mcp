# Configuration

Environment prefix: **`NRMCP_`** (underscore → dotted keys). Also accepts Grafana-style
`TOKEN` / `TOKEN_FILE` for the Noderings service-account JWT.

Load order: defaults → YAML (`-c`) → env → CLI flags (`-t`, `--address`, `--endpoint-path`, `--disable-write`, `--enabled-tools`, `--org-type`, `--server-auth-token`).

| Setting | Source | Default | Required | Secret |
|---------|--------|---------|----------|--------|
| `transport` | yaml/env/flag | `stdio` | yes | no |
| `http.address` | yaml/env/flag | `localhost:8000` | HTTP | no |
| `http.endpointPath` | yaml/env/flag | `/mcp` | HTTP | no |

HTTP transports also serve `/chatgpt` (not configurable). That path exposes the
same server and auth, but omits tools that start a new billed purchase
(`create_virtual_machine` today). `/.well-known/mcp.json` still points at
`http.endpointPath`. Production ingress must include the `/chatgpt` path.
| `http.allowedHosts` | yaml/env | loopback variants | no | no |
| `http.allowedOrigins` | yaml/env | empty (reject Origin) | no | no |
| `http.authMode` | yaml/env | `shared-bearer` (`shared-bearer` \| `oauth`) | no | no |
| `http.serverAuthToken` / `File` | yaml/env/flag `--server-auth-token` | — | HTTP when `authMode=shared-bearer` (≥32 chars); **forbidden** when `oauth` | **yes** |
| `http.oauth.allowAnonymousDiscovery` | yaml/env | `false` | no (oauth only: answer catalog methods without a token) | no |
| `http.oauth.issuer` / `resource` / `jwksURL` | yaml/env | — | when `authMode=oauth` (absolute http(s) URLs; `https://` in production) | no |
| `backend.grpcAddress` | yaml/env | — | unless `httpURL` | no |
| `backend.httpURL` | yaml/env | — | unless `grpcAddress` | no |
| `backend.token` / `tokenFile` / `TOKEN` | yaml/env | — | yes | **yes** |
| `backend.organizationID` | yaml/env | — | non-loopback HTTP / Helm in shared-bearer (UUID pin); **not required** in oauth (org from token) | no |
| `backend.tlsCAFile` / `tlsServerName` / `tlsInsecure` | yaml/env | verify on; `tlsInsecure` refused on non-loopback HTTP / Helm | no | no |
| `backend.timeout` | yaml/env | `30s` | no | no |
| `log.level` | yaml/env | `info` | no | no |
| `tools.enabled` | yaml/env/flag `--enabled-tools` | identity,vms,dns,tickets,catalog | no | no |
| `tools.disableWrite` | yaml/env/flag `--disable-write` | `true` | no | no |
| `tools.orgType` | yaml/env/flag `--org-type` | `auto` (`auto` \| `client` \| `provider`) | no | no |
| `limits.maxConcurrentTools` | yaml/env | `32` | no | no |
| `limits.httpRequestsPerSecond` / `httpBurst` | yaml/env | `32` / `32` (0 = unlimited) | no | no |
| `session.idleTimeout` | yaml/env | `30m` | no | no |
| `observability.healthzAddress` | yaml/env | — | k8s recommended | no |
| `observability.metricsAddress` | yaml/env | — | optional | no |
| `observability.otel.enabled` | yaml/env | `false` | no | no |
| `observability.otel.endpoint` | yaml/env | — | when otel enabled | no |
| `observability.otel.serviceName` | yaml/env | `noderings-mcp` | no | no |
| `health.backendCheck` | yaml/env | `false` | no | no |

`http.allowedHosts` and `http.allowedOrigins` must not contain `*`. Host checks
use the connection `Host` only — `X-Forwarded-Host` / `Forwarded` are ignored
(no trusted-proxy list). Terminate TLS at Ingress and keep the allowlist as
Service DNS plus Ingress hosts (the chart injects those).

When `tools.disableWrite` is `true` (the default), mutating tools are not registered:
`create_virtual_machine`, `update_virtual_machine_power`, `delete_virtual_machine`, `create_snapshot`,
`create_dns_zone`, `upsert_dns_record`, `upsert_dns_geo_record`, `delete_dns_geo_record`,
`create_dns_pool`, `update_dns_pool`, `update_dns_pool_steering`, `delete_dns_pool`,
`create_ticket`. Set it to `false` to
expose those tools for enabled categories. VM create accepts SSH key UUIDs only
(no password / user_data). `create_dns_zone` creates a blank apex zone.
`upsert_dns_record` maps to backend `UpsertDnsRecord` and refuses overwrite
unless `allow_overwrite` is true. `upsert_dns_geo_record` does the same for
GeoDNS records (A, AAAA, CNAME, SRV, NAPTR; TTL 30-60 s). The `*_dns_pool` tools manage DNS Failover
pools (health-checked A, AAAA and CNAME records; early access, so they return `forbidden` for an
organization that does not have the feature yet). DNS Failover steers visitors with DNS answers and is
not a proxy: a change reaches most visitors within one to two minutes, never instantly. An empty
`tools.enabled` list registers no categories.

**Organization type.** Tools are filtered to the organization type of the service
account, because the backend refuses client-scoped RPCs for provider orgs and
provider-scoped RPCs for client orgs (see [permissions.md](permissions.md)).
With `tools.orgType: auto` the type is read once at startup via `get_identity`
(pinned `backend.organizationID` via `GetOrganization`, otherwise the single
visible organization), retrying transient backend errors a few times.

- Detection fails or is ambiguous: the server still starts, logs a warning, and
  registers only tools that work for every organization (identity, tickets,
  `list_plans`). Set `backend.organizationID` or `tools.orgType` to fix it.
- `tools.orgType: client|provider` with a successful detection that disagrees:
  startup fails with a clear error. If detection is unavailable the configured
  value is used.
- Shared-bearer: the filter is applied at startup for the whole process. It
  is not a security boundary; the backend authorizes every call.
  `--enabled-tools` and `--disable-write` still apply on top of it.
- OAuth: there is no startup org (`org_type` is carried in each access token),
  so a signed-in `tools/list` is filtered **per request** by the token's
  `org_type`. A request with no token lists every enabled tool and cannot
  call one.

When `observability.healthzAddress` is set, the process serves **`GET /healthz`** (liveness) and **`GET /readyz`** (readiness). `/healthz` is process-local and stays up during drain. `/readyz` consults the readiness flag; on SIGTERM the flag is cleared before the MCP listener shuts down. If `health.backendCheck` is true, `/readyz` also requires Noderings `MetadataService.HealthCheck` = `SERVING`. Helm liveness uses `/healthz`; readiness uses `/readyz`.

`timeouts.write` default **0** (no write deadline) so Streamable HTTP GET and SSE streams are not cut off. `ReadHeaderTimeout` still applies.

`GET /metrics` on `observability.metricsAddress` exposes Prometheus counters and the tool-duration histogram.

HTTP transports log JSON to stdout. stdio still uses a console writer on **stderr**. Completed tool calls are logged at **info** with tool name, status, duration, error class, and request/session IDs when present. `X-Request-ID` is echoed (or generated). `Redact` strips Bearer/Authorization/Cookie, `TOKEN=`, and JWT-shaped strings.

OpenTelemetry tracing is **off by default**. Set `observability.otel.enabled` and an OTLP HTTP
`endpoint` (`http(s)://host:port` or `host:port`, no userinfo) to export tool spans.
Spans record tool name, status, and sanitized error class only — never arguments,
tokens, Authorization, or cookies. Prometheus metrics are unchanged.

HTTP transports answer `GET /.well-known/oauth-protected-resource` without a
caller token (Host/Origin still apply): **404** in `shared-bearer`, RFC 9728
metadata in `oauth` (401s add `WWW-Authenticate: Bearer resource_metadata=…`).

`GET /.well-known/mcp.json` is also public. It returns the server name, icon,
and MCP endpoint. The endpoint is `http.oauth.resource` when that is set;
otherwise it is the request host plus `http.endpointPath`. POST is 405. The
document does not list tools.

**OAuth mode (opt-in).** Set `http.authMode: oauth` plus `http.oauth.issuer`,
`resource` (the MCP URL used as RFC 8707 `aud`), and `jwksURL`. Do not set
`http.serverAuthToken*`; `backend.organizationID` is not required. The SA token
(`TOKEN_FILE`) is still required: it impersonates the verified user via
`x-acting-user-id` / `x-organization-id` taken from token claims. Shared-bearer
stays the default and the two modes are mutually exclusive. In Helm, oauth
requires empty `secrets.callerTokenSecretName`, and the production overlay
requires `https://` issuer and resource. The binary accepts `http://` for
issuer, resource, and `jwksURL` only when that host is loopback.
`jwksInsecureSkipVerify` is allowed only for a loopback `https` JWKS URL.

In oauth mode every MCP request needs a bearer token by default, including
`initialize` and `tools/list`. A request without one gets 401 with
`WWW-Authenticate: Bearer resource_metadata=…`, which is how MCP clients
(Claude, Cursor, and others) learn to start the OAuth flow. Only
`GET /.well-known/oauth-protected-resource` and `GET /.well-known/mcp.json`
are public.

`http.oauth.allowAnonymousDiscovery: true` opens a read-only catalog for
directories that cannot sign in: `initialize`, `notifications/initialized`,
`ping`, `tools/list`, `prompts/list`, `resources/list`, and
`resources/templates/list` then succeed with no `Authorization` header, and
the anonymous list is the full enabled catalog. `tools/call` and every other
method still return 401. Unauthenticated `GET` of the MCP endpoint returns 405
with `Allow: POST` so a health check does not sit on the SSE stream. A
signed-in `tools/list` is always filtered by the token's `org_type`.
Shared-bearer has no anonymous catalog; every request needs the caller secret.

`backend.httpURL` is the HTTP-gateway fallback. `Dial` uses gRPC whenever
`grpcAddress` is set. The URL must be `http` or `https` and must not contain
userinfo. Both transports send the process-owned SA token only.

See [`config.example.yaml`](../../config.example.yaml).

### Local OAuth

`make run-streamable-http-oauth` defaults to issuer and JWKS `http://127.0.0.1:20000` and resource `http://127.0.0.1:8000/mcp`. Point `NRMCP_BACKEND_TOKENFILE` at the runtime service-account JWT and `NRMCP_BACKEND_GRPCADDRESS` at the API. The issuer URL must match the access token `iss` exactly.

`AUTH_TOKEN=<session> ORG_ID=<uuid> make oauth-pkce` runs `scripts/oauth-pkce-devenv.sh`, which completes the PKCE login against that issuer. Set `EXPECT_ORG_TYPE=client` or `provider` when you want the script to check the organization type.

## Caller secrets and rotation

HTTP caller identity is the SHA-256 fingerprint of the matching secret — not a
human user. A stolen bearer is full MCP access until that secret is removed.
Use **one secret per client** (or current + previous during rotation), never a
single shared token for every caller if you can avoid it.

`http.serverAuthTokenFile` is one secret per line (`#` comments skipped),
reread on every request. Helm `callerTokenSecretName` uses the same format.

Rotation without downtime:

1. Append the new ≥32-character secret (do not delete the old line yet).
2. Point each client at its own new secret.
3. Remove the old line. Sessions bound to the old fingerprint stop matching.

The file must not contain the Noderings SA JWT (`TOKEN` / `TOKEN_FILE`).
`TOKEN_FILE` itself is a **single** JWT line (`#` comments allowed). Multiple
JWT lines fail boot — that file is not a caller rotation list.

In `oauth` mode there are no shared caller secrets: access tokens are short-lived,
issuer-signed, and audience-bound (rotate by key rotation at the issuer JWKS).

## Integration tests

`go test ./...` skips live gRPC tests unless **`NRMCP_IT=1`**. That flag is unset in
CI. Use a file-backed SA JWT (`TOKEN_FILE`), not `TOKEN`:

```bash
export NRMCP_IT=1
export TOKEN_FILE=/path/to/sa.jwt
export NRMCP_BACKEND_GRPCADDRESS=127.0.0.1:10000
export NRMCP_BACKEND_TLSINSECURE=true   # local port-forward of a cluster TLS cert
make test-it
```

The live path calls `GetIdentity` and `ListOrganizations` through the service
layer (no MCP transport). It dials gRPC only (`NRMCP_BACKEND_GRPCADDRESS`), not
`backend.httpURL`. `TOKEN` is ignored; the JWT must be in `TOKEN_FILE`.
