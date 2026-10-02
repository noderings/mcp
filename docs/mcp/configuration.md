# Configuration

Environment prefix: **`NRMCP_`** (underscore → dotted keys). Also accepts Grafana-style
`TOKEN` / `TOKEN_FILE` for the Noderings service-account JWT.

Load order: defaults → YAML (`-c`) → env → CLI flags (`-t`, `--address`, `--endpoint-path`, `--disable-write`, `--enabled-tools`, `--org-type`, `--server-auth-token`).

| Setting | Source | Default | Required | Secret |
|---------|--------|---------|----------|--------|
| `transport` | yaml/env/flag | `stdio` | yes | no |
| `http.address` | yaml/env/flag | `localhost:8000` | HTTP | no |
| `http.endpointPath` | yaml/env/flag | `/mcp` | HTTP | no |
| `http.allowedHosts` | yaml/env | loopback variants | no | no |
| `http.allowedOrigins` | yaml/env | empty (reject Origin) | no | no |
| `http.serverAuthToken` / `File` | yaml/env/flag `--server-auth-token` | — | every HTTP transport (≥32 chars) | **yes** |
| `backend.grpcAddress` | yaml/env | — | unless `httpURL` | no |
| `backend.httpURL` | yaml/env | — | unless `grpcAddress` | no |
| `backend.token` / `tokenFile` / `TOKEN` | yaml/env | — | yes | **yes** |
| `backend.organizationID` | yaml/env | — | non-loopback HTTP / Helm (UUID pin) | no |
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
`create_virtual_machine`, `update_virtual_machine_power`, `create_snapshot`,
`upsert_dns_record`, `create_ticket`. Set it to `false` to expose those tools
for enabled categories. VM create accepts SSH key UUIDs only (no password /
user_data). `upsert_dns_record` maps to backend `UpsertDnsRecord` and refuses
overwrite unless `allow_overwrite` is true. An empty `tools.enabled` list
registers no categories.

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
- The filter is applied at startup for the whole process. It is not a
  security boundary; the backend authorizes every call. `--enabled-tools`
  and `--disable-write` still apply on top of it.

When `observability.healthzAddress` is set, the process serves **`GET /healthz`** (liveness) and **`GET /readyz`** (readiness). `/healthz` is process-local and stays up during drain. `/readyz` consults the readiness flag; on SIGTERM the flag is cleared before the MCP listener shuts down. If `health.backendCheck` is true, `/readyz` also requires Noderings `MetadataService.HealthCheck` = `SERVING`. Helm liveness uses `/healthz`; readiness uses `/readyz`.

`timeouts.write` default **0** (no write deadline) so Streamable HTTP GET and SSE streams are not cut off. `ReadHeaderTimeout` still applies.

`GET /metrics` on `observability.metricsAddress` exposes Prometheus counters and the tool-duration histogram.

HTTP transports log JSON to stdout. stdio still uses a console writer on **stderr**. Completed tool calls are logged at **info** with tool name, status, duration, error class, and request/session IDs when present. `X-Request-ID` is echoed (or generated). `Redact` strips Bearer/Authorization/Cookie, `TOKEN=`, and JWT-shaped strings.

OpenTelemetry tracing is **off by default**. Set `observability.otel.enabled` and an OTLP HTTP
`endpoint` (`http(s)://host:port` or `host:port`, no userinfo) to export tool spans.
Spans record tool name, status, and sanitized error class only — never arguments,
tokens, Authorization, or cookies. Prometheus metrics are unchanged.

HTTP transports answer `GET /.well-known/oauth-protected-resource` with **404**
(no caller token required; Host/Origin still apply). RFC 9728 metadata is deferred
until Noderings mints tokens with `aud` bound to this MCP resource.

`backend.httpURL` is the Q10 HTTP-gateway fallback. `Dial` uses gRPC whenever
`grpcAddress` is set. The URL must be `http` or `https` and must not contain
userinfo. Both transports send the process-owned SA token only.

See [`config.example.yaml`](../../config.example.yaml).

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

OAuth short-lived tokens with `aud` bound to this MCP remain Q2.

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
