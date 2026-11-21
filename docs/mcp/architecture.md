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
| Q2 | Shared bearer is the **default** HTTP caller auth (`server-auth-token`); OAuth 2.1 (`http.authMode: oauth`) is **opt-in** | OAuth verifies Noderings-issued JWTs (JWKS, `iss`, RFC 8707 `aud`, `exp`) and the SA impersonates the user. Modes are mutually exclusive |
| Q3 | v1 read-only tools; writes gated by `--disable-write` (default on) | Least privilege / context window |
| Q4 | Develop in `deploy/helm/noderings-mcp`; prod copy in `helm-charts/apps/noderings-mcp` | Digest-pinned `values-production.yaml`; Argo app-of-apps not wired until image + SA secret exist |
| Q5 | Module `github.com/noderings/mcp` | Public path; not `module backend` |
| Q6 | Default replicaCount=1, HPA off; multi-replica requires `sessionAffinity.enabled` | SessionBinder is process-local; not official-SDK stateless |
| Q7 | Env prefix `NRMCP_` | Avoid collision with backend `NR_` |
| Q8 | Opt-in OTLP HTTP traces; Prometheus remains the metrics path | Phase 28. Default off. No secrets in spans |
| Q9 | `GET /.well-known/oauth-protected-resource` is **404** in shared-bearer; RFC 9728 metadata in oauth mode | 401s in oauth mode carry `WWW-Authenticate: Bearer resource_metadata=…` |
| Q11 | `GET /.well-known/mcp.json` is public discovery metadata (name, endpoint, icon). No token and no tool list. Host and Origin checks still apply | Directories fetch this path before connecting. The endpoint is `http.oauth.resource` when set, so the document does not echo the request Host |
| Q10 | gRPC when `grpcAddress` is set; HTTP gateway only if that address is empty | Proto is the contract; HTTP uses proto `google.api.http` paths, not frontend OpenAPI |

## API contract

- **Source of truth:** backend `proto/v1/*.proto` via Buf.
- **MCP generation:** `make proto-sync` then `make generate` → `gen/proto/v1`.
- **Do not** use frontend `npm run api:update` / `openapi.v3.json` for Go types.
- **Do not** `import backend/...`.

## Authentication

Two distinct credentials (never passthrough):

1. **MCP caller credential** (HTTP/SSE only), one mode per process via
   `http.authMode`:
   - `shared-bearer` (**default**): secret compared to
     `serverAuthToken` / `serverAuthTokenFile` (one ≥32-char secret per line;
     prefer one per client). Required for every HTTP bind, including loopback.
   - `oauth` (**opt-in**): Noderings-issued JWT access token verified against
     `http.oauth.jwksURL` (`iss`, RFC 8707 `aud` = `http.oauth.resource`,
     `exp`). `user_id`, `org_id`, `org_type` come from claims.
     `initialize`, `notifications/initialized`, `ping`, `tools/list`,
     `prompts/list`, `resources/list`, and `resources/templates/list` answer
     without a token so a directory can index the catalog. `tools/call` and
     every other method still require the JWT and answer 401 with
     `WWW-Authenticate`. Unauthenticated `GET` of the MCP endpoint is 405 (no idle SSE stream).
     `GET /.well-known/mcp.json` is public and returns the discovery document.
     The first valid token adopts the discovery session; a second token does not.
2. **Noderings SA token**: opaque JWT from `TOKEN` / `TOKEN_FILE`, sent only as
   gRPC metadata or HTTP `Authorization: Bearer …`. Shared-bearer adds optional
   `x-organization-id` (pinned org). OAuth adds `x-acting-user-id` and
   `x-organization-id` from the verified token (**impersonation**: backend
   authorizes as that user/org). The caller's token is never forwarded.
   The HTTP-gateway path is used only when `backend.grpcAddress` is empty.

stdio trusts process/environment (MCP spec); logs go to **stderr**.

## Tools

Curated snake_case tools by category (`identity`, `vms`, `dns`, `tickets`,
`catalog`, `provider`). No generic `call_api`. No progressive `search_tools` in v1.

Write tools (`create_virtual_machine`, `update_virtual_machine_power`,
`delete_virtual_machine`, `create_snapshot`, `create_dns_zone`, `upsert_dns_record`, `create_ticket`,
`create_network`, `create_prefix`, `add_reserved_ip`,
`remove_reserved_ip`, `update_node_placement_policy`, `create_vm_template`,
`create_plan`) are
registered only when `tools.disableWrite` is false (default true). VM create
uses SSH key IDs only. `create_dns_zone` creates a blank apex zone (no record
import). `upsert_dns_record` maps to proto `UpsertDnsRecord` and is create-only
unless `allow_overwrite` is true.

HTTP Host/Origin allowlists must not contain `*`. Tool concurrency is capped by
`limits.maxConcurrentTools`.

Phase J review: [`security-review.md`](security-review.md).

## Implementation status

v1 is **phases 1–22** (complete). Post-v1 phases 23–29 are done; OAuth (26) is
implemented as an opt-in mode (shared-bearer remains the default). Optional live gRPC tests run only with `NRMCP_IT=1`. Full table:
[section O](../../.cursor/plans/noderings-mcp-server.md).

## References

- Full plan: [`.cursor/plans/noderings-mcp-server.md`](../../.cursor/plans/noderings-mcp-server.md)
- Grafana reference: https://github.com/grafana/mcp-grafana
- MCP transports: https://modelcontextprotocol.io/specification/2025-06-18/basic/transports
