# NodeRings MCP server

Go MCP server (`cmd/mcp-noderings`) that exposes the NodeRings API as MCP tools over gRPC.

## Commands
- Full check (changes no files): `make check`
  (format check, `go mod tidy -diff`, golangci-lint, `buf lint`, `go vet`, race tests).
- Lint only: `make lint`. One package: `golangci-lint run ./tools/...`
- Proto lint: `make buf-lint`
- Fix formatting (gofumpt + goimports): `make fmt`
- Tests: `make test`; one package: `go test ./tools/...`
- Helm chart checks: `make helm-template helm-kubeconform`
- Vulnerability scan (needs network): `make vuln`
- Turn on the pre-push hook once per clone: `make hooks`

golangci-lint must be v2.16.0, the version CI pins; `make lint` stops with an
error on any other version.

## Rules
- Never silence a check (nolint, eslint-disable, noqa, type: ignore, `as any`,
  rubocop:disable) to get green. Fix the cause. A suppression needs the
  specific rule name and a reason: `//nolint:gosec // G402: <why it is safe>`.
  A suppression without a linter name or reason, or one that is no longer
  needed, fails the lint.
- Tool argument descriptions live in `jsonschema` struct tags. A comma inside
  a description must be written `\\,`; `tools/schema_desc_test.go` fails otherwise.
- errcheck also runs on test files. gosec and noctx are off for `_test.go`.
- This repository is public. Put no internal hostnames, IPs, credentials or
  details of private systems in code, comments, tests or docs.
  `scripts/proto-leak-check.sh` checks the vendored protos for this.

## Generated code
`gen/` (and any `*.pb.go`) is generated from `proto/` and excluded from lint.
Never edit it by hand: run `make generate` (needs `buf`). The protos in
`proto/v1` are synced with `make proto-sync`.
