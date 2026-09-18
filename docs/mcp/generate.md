# API generation

## Source of truth

Noderings protobuf under the backend tree:

```text
../backend/proto/v1/*.proto
```

OpenAPI / frontend `api:update` is **not** used for this Go MCP server.

## Commands

```bash
# Copy protos from backend (default: ../backend) and rewrite go_package
make proto-sync BACKEND_DIR=../backend

# Generate Go + gRPC stubs into gen/proto/v1
make generate
```

`make generate` runs `buf generate` with plugins for `protoc-gen-go` and
`protoc-gen-go-grpc` only (no gateway / openapiv2).

Generated code is committed under `gen/` so CI does not require a live backend
checkout. Re-run `proto-sync` + `generate` when backend RPCs used by tools change.

## Auth metadata

Outbound gRPC and HTTP-gateway calls attach the same process-owned SA token:

- `authorization: Bearer <service-account-jwt>`
- optional `x-organization-id: <uuid>`

Matching the backend middleware and testutil gRPC client conventions.

The HTTP fallback (`internal/backend/http.go`) is hand-written against proto
types and `google.api.http` paths with protojson. It is not generated from
frontend OpenAPI and does not add a second generate step.
