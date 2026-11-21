# Phase J — Security review

Reviewed against plan section H (threat model), section P (Definition of Done),
and [`threat-model.md`](threat-model.md). The Cursor git-diff security
subagent could not compute a branch diff (this tree has no git metadata);
this document is the in-tree review.

## Residual / deferred (not treated as v1 must-fix)

| Item | Status |
|------|--------|
| Q2 OAuth 2.1 + RFC 8707 audience-bound caller tokens | **Opt-in.** Shared bearer stays the default; `http.authMode: oauth` verifies Noderings-issued JWTs (JWKS, `iss`, `aud`, `exp`) and the SA impersonates the user via `x-acting-user-id`. Modes are mutually exclusive; org_type filters tools per request. |
| Q8 OpenTelemetry | **Done.** Opt-in OTLP HTTP traces (`otel.enabled` default false). Prometheus metrics unchanged. Spans allowlist tool/status/error class only. |
| Q9 `/.well-known/oauth-protected-resource` | **Done for oauth mode** (RFC 9728 metadata + `WWW-Authenticate`). Shared-bearer (default) still returns 404. |
| Q11 `/.well-known/mcp.json` | **Done.** Public GET/HEAD metadata (name, endpoint, icon). No tool list, no token. Host and Origin checks still apply. Endpoint is `http.oauth.resource` when set. |
| Q10 HTTP-gateway fallback | **Done.** gRPC when `grpcAddress` is set; `httpURL` only if that address is empty. Same SA TokenSource; no userinfo in the URL. |
| HTTP request-rate limiter | **Done.** Process-local token-bucket (`limits.httpRequestsPerSecond`, default 32). |
| Helm `networkPolicy.enabled` | Chart present, **default true**. |
| Extra JSON tool fields | **Mitigated.** Schema sets `additionalProperties: false`; tool argument decode uses `DisallowUnknownFields`. Secrets are not accepted as typed fields (VM create has no password). |

## Threat model (section H)

| # | Threat | Verdict | Evidence |
|---|--------|---------|----------|
| 1 | Prompt / indirect injection | Mitigated | Writes off by default (`tools.disableWrite`); compact summaries; no “follow instructions” tools. |
| 2 | Malicious tool arguments | Mitigated | UUID / enum / allowlist validation in `internal/service`; injection strings tested. |
| 3 | Tool poisoning | Mitigated | Static `tools.Register` only; no runtime `AddTool`. |
| 4 | Confused deputy / passthrough | Mitigated | Separate caller vs SA tokens; inbound `Authorization` stripped; outbound metadata is MCP-owned SA only (`TestUnaryAuthInterceptorDoesNotForwardCallerAuthorization`). |
| 5 | Broken authz | Mitigated | No second permission matrix; backend 403 → `forbidden`. |
| 6 | SSRF | Mitigated | Backend address from config; no URL-fetch tools. |
| 7 | Command / SQL injection | Mitigated | No `os/exec` in non-test production code (`TestNoOSExecImport`). |
| 8 | Path traversal | Mitigated | No FS tools; `TOKEN_FILE` path from config. |
| 9 | Unsafe deserialization | Mitigated | JSON into structs; body size limit. |
| 10 | Oversized requests / DoS | Mitigated | `MaxBytesReader` → 413; header/timeouts; `MaxConcurrentTools` semaphore; HTTP token-bucket (429 + Retry-After). |
| 11 | Session hijack | Mitigated | Shared-bearer: caller secret required on every request, including those with `Mcp-Session-Id` (`TestStreamableHTTPSessionRequiresCallerToken`). OAuth: discovery methods are public; `tools/call` stays 401, and the first valid token adopts the discovery session. Idle TTL configured. |
| 12 | Replay | Mitigated (opt-in) / Accepted (default) | Default shared-bearer: long-lived shared secret; TLS + rotation. OAuth opt-in: short-lived, audience-bound JWTs (`aud` = MCP resource). |
| 13 | Origin / DNS rebinding | Mitigated | Host/Origin allowlists; `*` rejected; `X-Forwarded-Host` ignored. |
| 14 | Credential / log leakage | Mitigated | Redacting logger; hashed `session_id`; tests assert no `Bearer` / secrets / raw session ids in logs and results. |
| 15 | Malicious MCP client | Mitigated | HTTP fail-closed on every bind (incl. loopback); stdio is process trust (documented). |
| 16 | Compromised backend | Accepted | Tools still constrained; MCP cannot be more correct than the API. |
| 17 | K8s escape | Mitigated | Non-root, drop caps, read-only root FS in chart; NetworkPolicy **on** by default. |
| 18 | Dependencies | Mitigated | Pinned modules; `govulncheck` in CI. |

## Definition of Done (section P)

| Item | Status |
|------|--------|
| Phases A–I complete; writes gated | Writes behind `tools.disableWrite` default true. |
| HTTP fail-closed; stdio env trust documented | Config + README + architecture. |
| Backend authz (SA permissions) | Mapped; MCP does not re-implement. |
| stdio / streamable-http / SSE; stdout MCP-only | Transport tests. |
| Structured schemas + safe errors | `outputSchema` object; `toolerr`. |
| Tests + race + vet / golangci / govulncheck | **Re-run in this phase:** `go vet`, `go test ./...` (163 passed), `go test -race ./...` (163 passed), `golangci-lint run ./...` (0 issues), `govulncheck` (0 called vulnerabilities). Docker image inspect **not** re-run (Phase G). |
| Helm renders; probes; Ingress/PDB | **Re-run:** `make helm-template` (default, replicaCount=2, Ingress+TLS). |
| Config + `make generate` documented | `docs/mcp/generate.md`. |
| Threat mitigations or deferred in Q | This file. |
| No credentials in logs | Log spy tests. |

## Phase J code changes

- Reject `*` in `http.allowedHosts` / `http.allowedOrigins` (config + HTTP wrapper).
- Enforce `limits.maxConcurrentTools` with a tool-handler semaphore.
- Session-without-caller-token HTTP test.
