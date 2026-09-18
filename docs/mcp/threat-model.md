# Noderings MCP — Threat model (v1)

Summarized mitigations. Full narrative is in the architecture plan.

| Threat | Mitigation | Location |
|--------|------------|----------|
| Token passthrough / confused deputy | Separate caller vs SA tokens; strip inbound Authorization before backend | `internal/auth`, `internal/backend` |
| Unauthenticated HTTP | Fail-closed bearer check on every HTTP bind, including loopback | `internal/httpx` |
| DNS rebinding | Host + Origin allowlists; CORS off; ignore X-Forwarded-Host (TLS at Ingress; allowlist = Service DNS + Ingress host) | `internal/httpx` |
| Prompt / tool injection | Writes off by default; compact outputs; typed args | `tools/` |
| SSRF | Backend gRPC address or HTTP URL from config only; HTTP URL rejects userinfo | `internal/config`, `internal/backend` |
| Command / SQL / path abuse | No shell, SQL, or FS tools; token file path from config | tools / config |
| stdio process trust | Prefer `TOKEN_FILE` (not world-accessible); do not put `TOKEN` in a shared shell | `internal/config`, README |
| Oversized requests / HTTP flood | Body/header limits, timeouts, token-bucket on the MCP listener | `internal/httpx` |
| Session hijack | Crypto session IDs (SDK); require caller auth; idle reap; SessionBinder is process-local so multi-replica needs sticky affinity | mcp-go + `internal/httpx` + Helm |
| Log leakage | Never log tokens / Authorization / secrets | logging helpers |
| Trace leakage | Tool spans omit arguments and credentials; status description is error class only | `internal/observability`, tool middleware |
| K8s escape | Non-root, drop caps, read-only root FS, NetworkPolicy | Helm chart |
| Supply chain | Pinned modules, `govulncheck` in CI | Makefile / CI |

Deferred: short-lived OAuth caller tokens (RFC 8707 audience) — see plan Q2.

Phase J review (threat-by-threat verdicts, DoD, residuals):
[`security-review.md`](security-review.md).
