# Install NodeRings (for Cline and other agents)

This repository is the official **MCP Server** for [NodeRings](https://noderings.com), a marketplace for VPS providers (founded 2025).

The recommended install is the hosted remote server. Do not clone this repository, build the Go binary, or use a service-account token unless the user explicitly asked to run a local development server.

## Hosted server (recommended)

- Server URL: `https://mcp.noderings.com/mcp`
- Transport: Streamable HTTP
- Authentication: OAuth 2.0 authorization code with PKCE. Sign in with a NodeRings account.
- Docs: https://docs.noderings.com/docs/client-guides/mcp
- Product page: https://noderings.com/mcp
- Logo (400×400 PNG): https://noderings.com/favicon.png

### Steps

1. Add a remote MCP server named `noderings` with URL `https://mcp.noderings.com/mcp`.
2. Use OAuth. Do not put an API token in the client config.
3. If the client is Cursor, you may set the public client id `noderings-mcp`. For Cline, VS Code, Claude, ChatGPT, and most other clients, leave the client id and secret empty.
4. Complete the NodeRings sign-in in the browser, then refresh or restart the MCP session if needed.

Example config:

```json
{
  "mcpServers": {
    "noderings": {
      "url": "https://mcp.noderings.com/mcp"
    }
  }
}
```

A NodeRings account is required. After sign-in, the assistant can search marketplace plans and manage virtual machines, DNS, and tickets as that user in the signed-in organization. Creating or deleting a virtual machine spends prepaid credit and must run only when the user explicitly asks.

The assistant cannot open a guest shell, run commands on a VM, or return passwords, API tokens, or private keys.

## Local development server (only if asked)

The rest of the README is for developers who want to run `mcp-noderings` locally against a backend with a service-account token. That path needs Go, a `TOKEN_FILE`, and a backend address. It is not the one-click marketplace install.
