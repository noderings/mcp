# API generation

## Public builds

Public builds use the vendored protos in `proto/v1` and the committed stubs in
`gen/proto/v1`. CI does not need a backend checkout.

```bash
make generate
```

`make generate` runs `buf generate` with plugins for `protoc-gen-go` and
`protoc-gen-go-grpc` only (no gateway / openapiv2).

OpenAPI and the frontend TypeScript client are not used for this Go server.

## Maintainer sync

`make proto-sync` copies protos from a Noderings backend checkout. The default
path is `../backend`. Pass another checkout with `BACKEND_DIR`:

```bash
make proto-sync BACKEND_DIR=/path/to/backend
make generate
```

The sync rewrites `go_package` into this module, then drops gameserver,
notification, and roadmap. Those domains are not imported by the protos this
server compiles. Re-run when a backend RPC used by a tool changes.

## Published surface

The gRPC client calls organization, virtual machine, snapshot, backup, firewall, DNS, ticket, plan, marketplace, SSH key, metadata, and the provider fleet and IPAM services. The vendored tree is still the whole client, provider, IAM, and subscription API. `client.proto` and `provider_msgs.proto` import `subscription.proto`, and IAM messages import provider types. Removing the unused messages requires a protobuf split in the backend. Until that split exists, this repository includes fields the tools never send or return, including subscription and Stripe fields, VNC session fields, password fields, and Proxmox CPU fields. That is accepted.

## Auth metadata

Outbound gRPC and HTTP-gateway calls attach the process-owned service-account token:

- `authorization: Bearer <service-account-jwt>`
- optional `x-organization-id: <uuid>`

The HTTP fallback (`internal/backend/http.go`) is hand-written against proto
types and `google.api.http` paths with protojson. It is not generated from
OpenAPI and does not add a second generate step.
