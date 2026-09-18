# Noderings MCP — Architecture

## Purpose

`mcp-noderings` is a Model Context Protocol server that exposes curated Noderings
capabilities to MCP clients (Cursor, Claude Desktop, etc.). It is an adapter in
front of the Noderings gRPC API, not a new product backend.

## Layering

```
MCP Client
  → Transport (stdio | streamable-http | SSE)
  → HTTP caller auth (HTTP transports only)
  → MCP protocol adapter (mcp-go)
  → Tool layer (typed inputs/outputs)
  → Application / service layer
  → Buf-generated gRPC client (or HTTP-gateway fallback)
  → Noderings gRPC server / HTTP gateway
```

Transports share one tool and service layer. Tool handlers consume an already-
authenticated `context.Context` only; they do not implement transport auth.

## Decisions (approved defaults)

| ID | Decision | Reason |
|----|----------|--------|
| Q1 | `github.com/mark3labs/mcp-go` | Matches Grafana MCP; stdio + streamable-http + SSE |
| Q2 | Shared bearer for HTTP callers (`server-auth-token`) | Keep A. Skip OAuth until Noderings mints RFC 8707 `aud`=this MCP resource + AS metadata |
| Q3 | v1 read-only tools; writes gated by `--disable-write` (default on) | Least privilege / context window |
| Q4 | Develop in `deploy/helm/noderings-mcp`; prod copy in `helm-charts/apps/noderings-mcp` | Digest-pinned `values-production.yaml`; Argo app-of-apps not wired until image + SA secret exist |
| Q5 | Module `github.com/noderings/mcp` | Public path; not `module backend` |
| Q6 | Default replicaCount=1, HPA off; multi-replica requires `sessionAffinity.enabled` | SessionBinder is process-local; not official-SDK stateless |
| Q7 | Env prefix `NRMCP_` | Avoid collision with backend `NR_` |
| Q8 | Opt-in OTLP HTTP traces; Prometheus remains the metrics path | Phase 28. Default off. No secrets in spans |
| Q9 | `GET /.well-known/oauth-protected-resource` is **404** | No RFC 9728 body until Noderings can mint MCP-audience tokens |
| Q10 | gRPC when `grpcAddress` is set; HTTP gateway only if that address is empty | Proto is the contract; HTTP uses proto `google.api.http` paths, not frontend OpenAPI |

## API contract

- **Source of truth:** backend `proto/v1/*.proto` via Buf.
- **MCP generation:** `make proto-sync` then `make generate` → `gen/proto/v1`.
- **Do not** use frontend `npm run api:update` / `openapi.v3.json` for Go types.
- **Do not** `import backend/...`.

## Authentication

Two distinct credentials (never passthrough):

1. **MCP caller token** (HTTP/SSE only): secret compared to
   `serverAuthToken` / `serverAuthTokenFile` (one ≥32-char secret per line;
   prefer one per client). Required for every HTTP bind, including loopback.
2. **Noderings SA token**: opaque JWT from `TOKEN` / `TOKEN_FILE`, sent only as
   gRPC metadata or HTTP `Authorization: Bearer …` (optional `x-organization-id`).
   The HTTP-gateway path is used only when `backend.grpcAddress` is empty.

stdio trusts process/environment (MCP spec); logs go to **stderr**.

## Tools

Curated snake_case tools by category (`identity`, `vms`, `dns`, `tickets`,
`catalog`, `provider`). No generic `call_api`. No progressive `search_tools` in v1.

Write tools (`create_virtual_machine`, `update_virtual_machine_power`,
`create_snapshot`, `upsert_dns_record`, `create_ticket`) are registered only
when `tools.disableWrite` is false (default true). VM create uses SSH key IDs
only. `upsert_dns_record` maps to proto `UpsertDnsRecord` and is create-only
unless `allow_overwrite` is true.

HTTP Host/Origin allowlists must not contain `*`. Tool concurrency is capped by
`limits.maxConcurrentTools`.

Phase J review: [`security-review.md`](security-review.md).

## Implementation status

v1 is **phases 1–22** (complete). Post-v1 phases 23–29 are done except skipped
OAuth (26). Optional live gRPC tests run only with `NRMCP_IT=1`. Full table:
[section O](../../.cursor/plans/noderings-mcp-server.md).

## References

- Full plan: [`.cursor/plans/noderings-mcp-server.md`](../../.cursor/plans/noderings-mcp-server.md)
- Grafana reference: https://github.com/grafana/mcp-grafana
- MCP transports: https://modelcontextprotocol.io/specification/2025-06-18/basic/transports
