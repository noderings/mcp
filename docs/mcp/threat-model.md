# Noderings MCP — Threat model (v1)

Summarized mitigations. Full narrative is in the architecture plan.

| Threat | Mitigation | Location |
|--------|------------|----------|
| Token passthrough / confused deputy | Separate caller vs SA tokens; strip inbound Authorization before backend | `internal/auth`, `internal/backend` |
| Unauthenticated HTTP | Shared-bearer: bearer required on every request, including loopback, except `GET /.well-known/mcp.json` (public name and endpoint, no tool list). OAuth: that discovery document, plus catalog methods (`initialize`, `tools/list`, `prompts/list`, `resources/list`, and the initialized/ping/templates companions), answer without a token. `tools/call` and every other method are 401 with `WWW-Authenticate`. Unauthenticated GET of the MCP endpoint is 405 | `internal/httpx` |
| DNS rebinding | Host + Origin allowlists; CORS off; ignore X-Forwarded-Host (TLS at Ingress; allowlist = Service DNS + Ingress host) | `internal/httpx` |
| Prompt / tool injection | Writes off by default; compact outputs; typed args | `tools/` |
| SSRF | Backend gRPC address or HTTP URL from config only; HTTP URL rejects userinfo | `internal/config`, `internal/backend` |
| Command / SQL / path abuse | No shell, SQL, or FS tools; token file path from config | tools / config |
| stdio process trust | Prefer `TOKEN_FILE` (not world-accessible); do not put `TOKEN` in a shared shell | `internal/config`, README |
| Oversized requests / HTTP flood | Body/header limits, timeouts, token-bucket on the MCP listener | `internal/httpx` |
| Replay of a stolen caller credential | Shared-bearer: long-lived secret, TLS + rotation. OAuth (opt-in): short-lived, audience-bound JWT; `aud` must equal this MCP resource | `internal/auth/oauth`, `internal/httpx` |
| Session hijack | Crypto session IDs (SDK). Shared-bearer sessions require the caller secret. An OAuth discovery session is not a credential: `tools/call` still needs the access token, and the first valid token adopts it. A second token does not inherit it. Idle reap. SessionBinder is process-local so multi-replica needs sticky affinity | mcp-go + `internal/httpx` + Helm |
| Log leakage | Never log tokens / Authorization / secrets | logging helpers |
| Trace leakage | Tool spans omit arguments and credentials; status description is error class only | `internal/observability`, tool middleware |
| K8s escape | Non-root, drop caps, read-only root FS, NetworkPolicy | Helm chart |
| Supply chain | Pinned modules, `govulncheck` in CI | Makefile / CI |

Opt-in OAuth (`http.authMode: oauth`, plan Q2): short-lived Noderings-issued
JWTs verified via JWKS (`iss`, RFC 8707 `aud`, `exp`) replace the shared secret
and narrow replay (threat 12). The SA impersonates the verified user via
`x-acting-user-id` / `x-organization-id` (claims only, never tool arguments);
inbound access tokens are never forwarded. Shared-bearer remains the default.

Phase J review (threat-by-threat verdicts, DoD, residuals):
[`security-review.md`](security-review.md).
