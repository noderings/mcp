# NodeRings MCP server

[![CI](https://github.com/noderings/mcp/actions/workflows/ci.yaml/badge.svg)](https://github.com/noderings/mcp/actions/workflows/ci.yaml)
[![Release](https://img.shields.io/github/v/release/noderings/mcp?sort=semver)](https://github.com/noderings/mcp/releases)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](https://github.com/noderings/mcp/blob/main/LICENSE)
[![NodeRings MCP server](https://glama.ai/mcp/connectors/com.noderings/mcp/badges/score.svg)](https://glama.ai/mcp/connectors/com.noderings/mcp)
[![noderings/mcp MCP server](https://glama.ai/mcp/servers/noderings/mcp/badges/score.svg)](https://glama.ai/mcp/servers/noderings/mcp)

The official MCP server and Cursor plugin for [NodeRings](https://noderings.com), a marketplace for VPS providers. An AI assistant can use it to search plans, order and manage virtual machines and edit DNS records.

The server talks to the NodeRings gRPC API with a service-account token. Write tools are **off by default** (`tools.disableWrite: true`). It does not import the backend Go module and does not use the frontend OpenAPI TypeScript pipeline.

## Install

The hosted server is at [`https://mcp.noderings.com/mcp`](https://mcp.noderings.com/mcp) (Streamable HTTP with OAuth). You sign in with your NodeRings account, so no token goes in the config. Setup for VS Code, Cursor, Gemini CLI and Replit is further down. For one-click or agent install (Cline and similar clients), see [llms-install.md](llms-install.md). To run the server yourself, see [Quick start (stdio)](#quick-start-stdio).

## Quick example

Add the hosted server to VS Code from a terminal:

```bash
code --add-mcp '{"name":"noderings","type":"http","url":"https://mcp.noderings.com/mcp"}'
```

Then ask your assistant something like "Find the cheapest 4 GB VPS plans in Frankfurt."

## Quick start (stdio)

```bash
export TOKEN_FILE=/path/to/sa.jwt   # chmod 0600; do not export TOKEN in a shared shell
export NRMCP_BACKEND_GRPCADDRESS=127.0.0.1:10000
# or, if gRPC is unreachable: NRMCP_BACKEND_HTTPURL=https://gateway.example
go run ./cmd/mcp-noderings -t stdio
```

stdio is process trust: whoever can run the binary uses the SA. Prefer
`TOKEN_FILE` over `TOKEN` so the JWT is not in the environment. Logs go to
**stderr**; stdout is MCP JSON-RPC only.

## HTTP (streamable)

```bash
export TOKEN_FILE=/path/to/sa.jwt
export NRMCP_HTTP_SERVERAUTHTOKEN=caller-secret-token-32-bytes-min!!   # required for HTTP (incl. loopback); ≥32 chars
go run ./cmd/mcp-noderings -c config.example.yaml \
  -t streamable-http --address localhost:8000 --endpoint-path /mcp
```

Caller `Authorization: Bearer` is validated and **stripped**; outbound gRPC uses
only the process-owned SA token (`TOKEN` / `TOKEN_FILE`).

## SSE (compat)

Prefer **streamable-http**. SSE is for old clients only. Same auth and
Host/Origin rules. The GET stream lives at `--endpoint-path` (default `/mcp`);
message POSTs go to `/mcp/message?sessionId=…` (mcp-go transport requirement —
proxies may log that query). Sessions are still bound to the caller
fingerprint. Streamable HTTP uses `Mcp-Session-Id` only. Writes are off unless
you pass `--disable-write=false`.

```bash
export TOKEN_FILE=/path/to/sa.jwt
export NRMCP_HTTP_SERVERAUTHTOKEN=caller-secret-token-32-bytes-min!!
go run ./cmd/mcp-noderings -t sse --address localhost:8000 --endpoint-path /mcp
```

`make run-stdio`, `make run-streamable-http`, and `make run-sse` wrap the same
commands.

## Client vs provider tools

Only tools relevant to the service account's organization are registered: client
orgs get VMs, DNS and marketplace search; provider orgs get nodes, platforms,
regions, agents, customers, guest VMs, IPAM, templates, and preflight. Provider
writes (assign agent, create network or prefix, reserve an address, placement
policy, create VM template) stay off unless `--disable-write=false`. Both org
types get identity, tickets and plans. The type is detected at startup
(`--org-type auto`, the default) or pinned with `--org-type client|provider`.
See [configuration](docs/mcp/configuration.md) and
[permissions](docs/mcp/permissions.md).

## Use in VS Code (GitHub Copilot)

VS Code connects to the hosted NodeRings MCP server at
`https://mcp.noderings.com/mcp` over Streamable HTTP with OAuth. No token or
API key goes in the config. VS Code opens a browser so you can sign in with
your NodeRings account the first time a tool is used.

[![Install in VS Code](https://img.shields.io/badge/VS_Code-Install_NodeRings-0098FF?logo=visualstudiocode&logoColor=white)](https://insiders.vscode.dev/redirect/mcp/install?name=noderings&config=%7B%22type%22%3A%22http%22%2C%22url%22%3A%22https%3A%2F%2Fmcp.noderings.com%2Fmcp%22%7D)

Or add it to `.vscode/mcp.json` in your workspace (or to your user
configuration with **MCP: Open User Configuration**):

```json
{
  "servers": {
    "noderings": {
      "type": "http",
      "url": "https://mcp.noderings.com/mcp"
    }
  }
}
```

From a terminal:

```bash
code --add-mcp '{"name":"noderings","type":"http","url":"https://mcp.noderings.com/mcp"}'
```

Then open Copilot Chat, switch to **Agent** mode, and enable the NodeRings
tools in the tools picker. Example prompts:

- "Find the cheapest 4 GB VPS plans in Frankfurt."
- "List my virtual machines and show their IP addresses."
- "Create a DNS zone for example.com and add an A record for www."

Tools that create, change or delete resources ask for confirmation in Copilot
before they run.

## Use in Cursor

This repository includes a Cursor plugin (`.cursor-plugin/plugin.json` and
`mcp.json`) that connects to the hosted NodeRings MCP server at
`https://mcp.noderings.com/mcp` over Streamable HTTP with OAuth. Sign in with
your NodeRings account. After review, the plugin will be listed in the
[Cursor Marketplace](https://cursor.com/marketplace). Until then, add that URL
as a remote MCP server in Cursor, or use the local stdio config below.

## Use with Gemini CLI

This repository is a Gemini CLI extension. It connects to the same hosted
NodeRings MCP server at `https://mcp.noderings.com/mcp` over Streamable HTTP
with OAuth. Sign in with your NodeRings account.

```bash
gemini extensions install https://github.com/noderings/mcp
```

After install, restart Gemini CLI. Use `/mcp auth` if you need to sign in
again.

## Use in Replit

To add the hosted NodeRings MCP server to Replit Agent, open Settings → Integrations → Add custom → Add personal MCP server, name it NodeRings, and paste `https://mcp.noderings.com/mcp`. Leave the client id empty.

## Use with mcpfs

[mcpfs](https://github.com/openai/mcpfs) mounts an MCP server as a read-only
filesystem on Linux. Each NodeRings tool becomes an executable script, so shell
tools and coding agents can list, read and run them like normal commands.
mcpfs is an early developer demo; only use it on machines you trust.

mcpfs has no browser sign-in, so run this server locally over stdio with a
NodeRings API token:

```bash
mkdir -p /tmp/noderings
TOKEN_FILE=/path/to/noderings-token \
NRMCP_BACKEND_HTTPURL=https://api.noderings.com \
  mcpfs-fusefs mount stdio:// /tmp/noderings -- mcp-noderings -t stdio
```

The mount runs in the foreground. In another terminal:

```bash
ls /tmp/noderings/tools
/tmp/noderings/tools/list_virtual_machines --help
/tmp/noderings/tools/list_virtual_machines --pretty
/tmp/noderings/search dns
fusermount3 -u -- /tmp/noderings
```

Write tools stay off unless you add `--disable-write=false` after
`mcp-noderings`. mcpfs cancels a tool call after five seconds without a
response, and the change may still go through, so check the result before
retrying a write. Remount to pick up new tools.

## Client config

Cursor (`~/.cursor/mcp.json`) stdio:

```json
{
  "mcpServers": {
    "noderings": {
      "command": "mcp-noderings",
      "args": ["-t", "stdio"],
      "env": {
        "TOKEN_FILE": "/path/to/sa.jwt",
        "NRMCP_BACKEND_GRPCADDRESS": "127.0.0.1:10000"
      }
    }
  }
}
```

Streamable HTTP (remote / Kubernetes): URL `https://mcp.example.com/mcp` with
`Authorization: Bearer <caller-token>`. The caller token is **not** the
Noderings SA JWT. The same process also serves `/chatgpt`, a filtered endpoint
for the ChatGPT plugin directory that omits tools which start billed usage.
Existing clients should keep using `/mcp`.

Claude Desktop uses the same stdio `command` / `args` / `env` shape under
`mcpServers`.

`docker run` still needs `TOKEN`/`TOKEN_FILE`, a backend address, and (because
CMD binds `:8000`) a caller token. Health is `GET /healthz` on `:8081`.

## Generate protobuf clients

Public builds use the vendored protos in `proto/v1` and the committed stubs in
`gen/proto/v1`. Regenerate the stubs from that tree with:

```bash
make generate
```

`make proto-sync` is a maintainer command. It needs a Noderings backend
checkout and is documented in [generate.md](docs/mcp/generate.md).

## Build / test

```bash
make test
make build
```

## Deploy

See `Dockerfile` and `deploy/helm/noderings-mcp`.

Helm **fails closed** until you set `config.backend.organizationID`,
`secrets.backendTokenSecretName`, `secrets.callerTokenSecretName`,
`networkPolicy.ingressFrom`, `egressBackend` selectors, and
`metricsScrapeFrom` (ClusterIP binds `:8000`, which is non-loopback).
`tlsInsecure` is refused in-cluster. Service DNS and Ingress hosts
are injected into `config.http.allowedHosts`. Render with the CI overlay:

```bash
make helm-template
```

In-cluster default transport is `streamable-http` with probes on the separate
healthz port. Optional Ingress also requires TLS and `networkPolicy.enabled`.
`networkPolicy.ingressFrom` is required even for ClusterIP (no
`podSelector: {}`). Multi-replica or HPA requires `sessionAffinity.enabled`
(in-process sessions). PDB is rendered when `replicaCount >= 2` or HPA
`maxReplicas >= 2` and uses `IfHealthyBudget`.
Set `production: true` only with `image.digest` (`sha256:…`); the chart
refuses to render a production release without it.

## Docs

- [Architecture](docs/mcp/architecture.md)
- [Configuration](docs/mcp/configuration.md)
- [SA permission matrix](docs/mcp/permissions.md)
- [Generate](docs/mcp/generate.md)
- [Threat model](docs/mcp/threat-model.md)
- [Security review](docs/mcp/security-review.md)

## Links

- Website: [noderings.com](https://noderings.com)
- MCP page: [noderings.com/mcp](https://noderings.com/mcp)
- Docs: [docs.noderings.com/docs/client-guides/mcp](https://docs.noderings.com/docs/client-guides/mcp)

## License

Apache-2.0. See [LICENSE](LICENSE).

## Security

Report vulnerabilities privately. See [SECURITY.md](SECURITY.md).
