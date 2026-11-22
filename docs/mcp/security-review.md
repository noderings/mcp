# Security review

Reviewed against [`threat-model.md`](threat-model.md).

## Controls

| Control | Status |
|---------|--------|
| OAuth 2.1 + RFC 8707 audience-bound caller tokens | **Opt-in.** Shared bearer stays the default. `http.authMode: oauth` verifies Noderings-issued JWTs (JWKS, `iss`, `aud`, `exp`) and the service account impersonates the user via `x-acting-user-id`. Modes are mutually exclusive. `org_type` filters tools per request. |
| OpenTelemetry | **On, opt-in.** OTLP HTTP traces (`otel.enabled` default false). Prometheus metrics unchanged. Spans record tool, status, and error class only. |
| `/.well-known/oauth-protected-resource` | **OAuth only** (RFC 9728 metadata + `WWW-Authenticate`). Shared-bearer returns 404. |
| `/.well-known/mcp.json` | **Public** GET/HEAD metadata (name, endpoint, icon). No tool list and no token. Host and Origin checks still apply. The endpoint is `http.oauth.resource` when that is set. |
| HTTP-gateway fallback | gRPC when `grpcAddress` is set. `httpURL` only when that address is empty. Same service-account token source. No userinfo in the URL. |
| HTTP request-rate limiter | Process-local token bucket (`limits.httpRequestsPerSecond`, default 32). |
| Helm NetworkPolicy | Present, **default on**. |
| Extra JSON tool fields | Schema sets `additionalProperties: false`. Tool argument decode uses `DisallowUnknownFields`. VM create has no password field. |

## Threats

| # | Threat | Verdict | Evidence |
|---|--------|---------|----------|
| 1 | Prompt / indirect injection | Mitigated | Writes off by default (`tools.disableWrite`); compact summaries; no “follow instructions” tools. |
| 2 | Malicious tool arguments | Mitigated | UUID / enum / allowlist validation in `internal/service`; injection strings tested. |
| 3 | Tool poisoning | Mitigated | Static `tools.Register` only; no runtime `AddTool`. |
| 4 | Confused deputy / passthrough | Mitigated | Separate caller vs service-account tokens; inbound `Authorization` stripped; outbound metadata is the MCP-owned service account only (`TestUnaryAuthInterceptorDoesNotForwardCallerAuthorization`). |
| 5 | Broken authz | Mitigated | No second permission matrix; backend 403 → `forbidden`. |
| 6 | SSRF | Mitigated | Backend address from config; no URL-fetch tools. |
| 7 | Command / SQL injection | Mitigated | No `os/exec` in non-test production code (`TestNoOSExecImport`). |
| 8 | Path traversal | Mitigated | No filesystem tools; `TOKEN_FILE` path from config. |
| 9 | Unsafe deserialization | Mitigated | JSON into structs; body size limit. |
| 10 | Oversized requests / DoS | Mitigated | `MaxBytesReader` → 413; header/timeouts; `MaxConcurrentTools` semaphore; HTTP token-bucket (429 + Retry-After). |
| 11 | Session hijack | Mitigated | Shared-bearer: caller secret required on every request, including those with `Mcp-Session-Id` (`TestStreamableHTTPSessionRequiresCallerToken`). OAuth: discovery methods are public; `tools/call` stays 401, and the first valid token adopts the discovery session. Idle TTL configured. |
| 12 | Replay | Mitigated (opt-in) / Accepted (default) | Default shared-bearer: long-lived shared secret; TLS + rotation. OAuth opt-in: short-lived, audience-bound JWTs (`aud` = MCP resource). |
| 13 | Origin / DNS rebinding | Mitigated | Host/Origin allowlists; `*` rejected; `X-Forwarded-Host` ignored. |
| 14 | Credential / log leakage | Mitigated | Redacting logger; hashed `session_id`; tests assert no `Bearer` / secrets / raw session ids in logs and results. |
| 15 | Malicious MCP client | Mitigated | HTTP fail-closed on every bind (including loopback); stdio is process trust (documented). |
| 16 | Compromised backend | Accepted | Tools stay constrained. This server cannot be more correct than the API. |
| 17 | Kubernetes escape | Mitigated | Non-root, drop capabilities, read-only root filesystem in the chart. NetworkPolicy **on** by default. |
| 18 | Dependencies | Mitigated | Pinned modules; `govulncheck` in CI. |
