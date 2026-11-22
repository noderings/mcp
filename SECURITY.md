# Security Policy

## Supported versions

| Version | Supported |
| ------- | --------- |
| main    | Yes       |
| 0.x     | Yes       |

## Reporting a vulnerability

Do not open a public GitHub issue for a security vulnerability.

Report it through [GitHub private vulnerability reporting](https://github.com/noderings/mcp/security/advisories/new).

Include a description, the impact, steps to reproduce, and the affected version or component (stdio server, HTTP transport, OAuth, or the Helm chart).

We aim to acknowledge reports within a few business days and will coordinate a fix and disclosure with you.

## Out of scope for public issues

Production tokens, registry credentials, and cluster values are out of scope for public issues. Do not paste them into an issue, pull request, or discussion. Rotate any credential that has been exposed and send the vulnerability report through the private contact above, without the secret itself.
