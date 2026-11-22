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

The gRPC client calls organization, virtual machine, snapshot, backup, firewall, DNS, ticket, plan, marketplace, SSH key, metadata, and the provider fleet and IPAM services. `client.proto` and `provider_msgs.proto` import `subscription.proto`, and IAM messages import provider types, so those four domains stay. `scripts/proto-public-surface.py` runs at the end of `make proto-sync` and removes what this server never sends or returns: VNC console RPCs, guest and account password fields, cloud-init user_data bodies, Stripe Connect and payout messages, payment-method tokens, webhook intake, login sessions, install-command tokens, kubeconfigs, metrics tokens, hook scripts, anonymous chat session tokens, and `proxmox_cpu_type`. Removed field numbers are reserved. Plan and subscription messages used by the plan and VM tools stay.

## Auth metadata

Outbound gRPC and HTTP-gateway calls attach the process-owned service-account token:

- `authorization: Bearer <service-account-jwt>`
- optional `x-organization-id: <uuid>`

The HTTP fallback (`internal/backend/http.go`) is hand-written against proto
types and `google.api.http` paths with protojson. It is not generated from
OpenAPI and does not add a second generate step.
