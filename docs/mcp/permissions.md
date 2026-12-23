# Service-account permission matrix

The MCP process uses **one Noderings service-account JWT** (`TOKEN` /
`TOKEN_FILE`). There is no second permission matrix in this adapter: the
backend still authorizes every RPC. Grant the SA only the methods below for the
tool categories you enable. Writes are off unless `tools.disableWrite` is
false.

**OAuth mode (opt-in, `http.authMode: oauth`).** The SA is the trusted
first-party impersonator: it adds `x-acting-user-id` and `x-organization-id`
from the verified access token, and the backend authorizes as that user/org
(user roles, not only SA roles, apply). The caller's access token is never
forwarded. Shared-bearer (default) keeps a single SA identity for all callers.

HTTP-gateway paths match proto `google.api.http` annotations.

## Organization type (tool audience)

The backend refuses client-scoped RPCs for provider organizations (except
`TicketService`) and provider-scoped RPCs for client organizations. The MCP
server mirrors that so the model is only offered tools that can work. In
shared-bearer mode it detects the SA's organization type at startup (see
`tools.orgType` in [configuration.md](configuration.md)); in oauth mode the
filter uses the token's `org_type` on each request. A request with no access
token lists every enabled tool (catalog discovery) and cannot call one. A
category's tools are offered to a signed-in caller only when its audience
matches:

| Category / tools | Client org | Provider org | Unknown org |
|------------------|:----------:|:------------:|:-----------:|
| `identity`, `tickets`, `list_plans`, `list_distros` | yes | yes | yes |
| `vms`, `dns`, `list_marketplace_offerings`, `get_marketplace_plan` | yes | no | no |
| `provider` | no | yes | no |

"Unknown" means detection failed or several organizations are visible without
`backend.organizationID`; the server then registers only the organization-agnostic
tools rather than guessing. This is a usability filter, not a security control:
the backend still authorizes every call.

## identity

| Tool | gRPC | HTTP |
|------|------|------|
| `get_identity` | `OrganizationService.GetOrganization` (pinned org) or `ListOrganizations` | `GET /v1/organization` or `GET /v1/organizations` |
| `list_organizations` | `OrganizationService.ListOrganizations` | `GET /v1/organizations` |
| `get_organization` | `OrganizationService.GetOrganization` | `GET /v1/organization` |

## vms (read)

| Tool | gRPC | HTTP |
|------|------|------|
| `list_virtual_machines` | `VirtualMachineService.ListVirtualMachines` | `GET /v1/virtual-machines` |
| `get_virtual_machine` | `VirtualMachineService.GetVirtualMachine` | `GET /v1/virtual-machines/{id}` |
| `list_snapshots` | `SnapshotService.ListSnapshots` | `GET /v1/virtual-machines/{id}/snapshots` |
| `list_backups` | `BackupService.ListBackups` | `GET /v1/virtual-machines/{id}/backups` |
| `list_firewall_rulesets` | `FirewallService.ListFirewallRuleSets` | `GET /v1/firewall/rulesets` |
| `get_firewall_ruleset` | `FirewallService.GetFirewallRuleSet` | `GET /v1/firewall/rulesets/{id}` |
| `list_ssh_keys` | `SSHKeyService.ListSSHKeys` | `GET /v1/ssh-keys` |

`list_ssh_keys` returns UUID, name, key type and fingerprint only; the public key is never returned.

`list_virtual_machines` and `get_virtual_machine` include `ipv4` and `ipv6` when the platform has allocated them. They do not return a guest login user. The selected SSH keys are installed for `root` on standard OS images; that user is not part of the API response, so the tool does not invent one.

Both also include `capabilities`, the optional features the VM's provider supports (for example `guest_firewall`, `snapshots`, `on_demand_backup`). They never say which hypervisor runs the VM. `create_snapshot` checks for `snapshots` before calling the backend and fails with `failed_precondition` when it is missing. Firewall rule sets only take effect on VMs with `guest_firewall`. Backend error messages that name a hypervisor are reworded to "this provider" before they reach the client.

## vms (writes)

| Tool | gRPC | HTTP |
|------|------|------|
| `create_virtual_machine` | `VirtualMachineService.CreateVirtualMachine` | `POST /v1/virtual-machines` |
| `update_virtual_machine_power` | `StartVirtualMachine` / `StopVirtualMachine` / `RestartVirtualMachine` | `POST /v1/virtual-machines/{id}:start\|stop\|restart` |
| `delete_virtual_machine` | `VirtualMachineService.DeleteVirtualMachine` | `DELETE /v1/virtual-machines/{id}` |
| `create_snapshot` | `SnapshotService.CreateSnapshot` | `POST /v1/virtual-machines/{id}/snapshots` |

## dns (read)

| Tool | gRPC | HTTP |
|------|------|------|
| `list_dns_zones` | `DnsZoneService.ListDnsZones` | `GET /v1/dns/zones` |
| `get_dns_zone` | `DnsZoneService.GetDnsZone` | `GET /v1/dns/zones/{id}` |
| `list_dns_records` | `DnsRecordService.ListDnsRecords` | `GET /v1/dns/zones/{id}/records` |
| `list_dns_geo_locations` | `DnsRecordService.ListDnsGeoLocations` | `GET /v1/dns/geo-locations` |
| `list_dns_geo_records` | `DnsRecordService.ListDnsGeoRecords` | `GET /v1/dns/zones/{id}/geo-records` |
| `check_dns_geo_record` | `DnsRecordService.CheckDnsGeoRecord` | `POST /v1/dns/zones/{id}/geo-records:check` |
| `list_dns_pools` | `DnsPoolService.ListDnsPools` | `GET /v1/dns/pools` |
| `get_dns_pool` | `DnsPoolService.ListDnsPools`, `DnsPoolService.GetDnsPool` | `GET /v1/dns/pools`, `GET /v1/dns/pools/{id}` |

## dns (writes)

| Tool | gRPC | HTTP |
|------|------|------|
| `create_dns_zone` | `DnsZoneService.CreateDnsZone` | `POST /v1/dns/zones` |
| `upsert_dns_record` | `DnsRecordService.UpsertDnsRecord` | `PUT /v1/dns/zones/{id}/records` |
| `upsert_dns_geo_record` | `DnsRecordService.UpsertDnsGeoRecord` | `PUT /v1/dns/zones/{id}/geo-records` |
| `delete_dns_geo_record` | `DnsRecordService.DeleteDnsGeoRecord` | `DELETE /v1/dns/zones/{id}/geo-records` |
| `create_dns_pool` | `DnsPoolService.CreateDnsPool` | `POST /v1/dns/pools` |
| `update_dns_pool` | `DnsPoolService.ListDnsPools`, `GetDnsPool`, `UpdateDnsPool` | `GET /v1/dns/pools`, `GET` and `PUT /v1/dns/pools/{id}` |
| `update_dns_pool_steering` | `DnsPoolService.ListDnsPools`, `GetDnsPool`, `UpdateDnsPool` | `GET /v1/dns/pools`, `GET` and `PUT /v1/dns/pools/{id}` |
| `delete_dns_pool` | `DnsPoolService.ListDnsPools`, `DnsPoolService.DeleteDnsPool` | `GET /v1/dns/pools`, `DELETE /v1/dns/pools/{id}` |

The pool tools manage DNS Failover: health-checked A, AAAA and CNAME records. The feature is in early
access, so `list_dns_pools` returns `available: false` and the other pool tools return `forbidden` for an
organization that does not have it yet. `create_dns_pool` also calls `DnsZoneService.ListDnsZones` to
confirm the zone.

## tickets (read)

| Tool | gRPC | HTTP |
|------|------|------|
| `list_tickets` | `TicketService.ListTickets` | `GET /v1/tickets` |
| `get_ticket` | `TicketService.GetTicket` | `GET /v1/tickets/{id}` |

## tickets (writes)

| Tool | gRPC | HTTP |
|------|------|------|
| `create_ticket` | `TicketService.CreateTicket` | `POST /v1/tickets` |

## catalog

| Tool | gRPC | HTTP |
|------|------|------|
| `list_plans` | `PlanService.ListPlans` | `GET /v1/plans` |
| `list_distros` | `MetadataService.ListDistros` | `GET /v1/distros` |
| `list_marketplace_offerings` | `MarketplaceService.SearchMarketplace` | `POST /v1/marketplace/search` |
| `get_marketplace_plan` | `MarketplaceService.GetMarketplacePlan` | `GET /v1/marketplace/plans/{plan_id}` |

`SearchMarketplace` is a public (anonymous) backend endpoint that normally requires a
Cloudflare Turnstile token. The backend authenticates active **service-account** tokens on
this one method so the MCP server is not treated as anonymous; the SA then needs a role with
`read` on `MarketplaceService.SearchMarketplace`, and its organization must be a client
org. Without the role the tool returns `forbidden`. The tool requires a non-empty `query`
(max 500 characters), matching the backend contract.

### Inputs for `create_virtual_machine`

| Input | Where to get it |
|-------|-----------------|
| `plan_id`, `region_id` | `list_marketplace_offerings` (`id`, `region_id`) or `get_marketplace_plan` (`regions[].region_id`). `list_plans` returns Noderings subscription plans, not VM plans. |
| `distro` | `list_distros` (`distro`) |
| `ssh_key_ids` | `list_ssh_keys` (`id`) |

The tool does not take `idempotency_key`. The MCP server mints a UUID and reuses it for the same caller, org, hostname, plan, region, distro, and SSH keys.

Before calling the backend, `create_virtual_machine` checks that the region is offered by the
plan (`GetMarketplacePlan`) and that every SSH key belongs to the organization (`ListSSHKeys`).
The service account therefore also needs `read` on `MarketplaceService.GetMarketplacePlan` and
`SSHKeyService.ListSSHKeys`; without them create returns `forbidden` with a hint naming the RPC.

### `delete_virtual_machine`

The tool checks that the VM is in `ListVirtualMachines` before calling delete, so the
service account needs `read` on `VirtualMachineService.ListVirtualMachines` and `delete`
on `VirtualMachineService.DeleteVirtualMachine`. The backend soft-deletes the VM, its
snapshots, and its backups, and releases addresses. When no active VMs remain, it
cancels the subscription immediately and records a final hourly usage charge. A second call returns not found.
The tool is marked destructive and idempotent. OAuth mode authorizes as the acting user,
so that user needs permission to delete the VM.

## provider

**Off by default, and registered only for provider organizations.** These are provider-admin APIs. Do not add `provider` (or
`all`) to `tools.enabled` unless the SA is already supposed to call the RPCs below.
Enabling the category does not grant those RPCs — the backend still 403s — but it exposes the
tools to the model. Writes are registered only when `tools.disableWrite` is false.

### provider (read)

| Tool | gRPC | HTTP |
|------|------|------|
| `list_nodes` | `NodeService.ListNodes` | `GET /v1/nodes` |
| `get_node` | `NodeService.GetNode` | `GET /v1/node/{id}` |
| `list_platforms` | `PlatformService.ListPlatforms` | `GET /v1/platforms` |
| `get_platform` | `PlatformService.GetPlatform` | `GET /v1/platform/{id}` |
| `list_regions` | `RegionService.ListRegions` | `GET /v1/regions` |
| `get_region` | `RegionService.GetRegion` | `GET /v1/regions/{id}` |
| `list_agents` | `AgentService.ListAgents` | `GET /v1/agents` |
| `get_agent` | `AgentService.GetAgent` | `GET /v1/agents/{id}` |
| `get_dashboard_summary` | `ProviderDashboardService.GetDashboardSummary` | `GET /v1/provider/dashboard/summary` |
| `list_provider_virtual_machines` | `ProviderDashboardService.ListDashboardVirtualMachines` | `GET /v1/provider/dashboard/virtual-machines` |
| `list_provider_customers` | `ProviderCustomerService.ListProviderCustomers` | `GET /v1/provider/customers` |
| `get_provider_customer` | `ProviderCustomerService.GetProviderCustomer` | `GET /v1/provider/customers/{client_organization_id}` |
| `list_networks` | `IPAMService.ListNetworks` | `GET /v1/ipam/networks` |
| `list_prefixes` | `IPAMService.ListPrefixes` | `GET /v1/ipam/prefixes?filterNetworkId=` |
| `get_prefix_utilization` | `IPAMService.GetPrefixUtilization` | `GET /v1/ipam/prefixes/{prefix_id}/utilization` |
| `list_vm_templates` | `VMTemplateService.ListVMTemplates` | `GET /v1/vmtemplates` |
| `list_preflight_checks` | `PreflightService.ListPreflightChecks` | `GET /v1/provider/preflight-checks` |
| `get_provider_onboarding_checklist` | `ProviderOnboardingService.GetProviderOnboardingChecklist` | `GET /v1/provider/onboarding/checklist` |
| `get_node_placement_policy` | `NodePlacementService.GetNodePlacementPolicy` | `GET /v1/node-placement-policy` |
| `list_template_plans` | `PlanService.ListPlans` | `GET /v1/plans?isTemplate=true` |

Summaries omit metadata, payment details, MAC addresses, and peering error text.

### provider (writes)

| Tool | gRPC | HTTP | Pre-check |
|------|------|------|-----------|
| `create_network` | `IPAMService.CreateNetwork` | `POST /v1/ipam/networks` | |
| `create_prefix` | `IPAMService.CreatePrefix` | `POST /v1/ipam/prefixes` | `ListNetworks`. `network_id` is required. |
| `add_reserved_ip` | `IPAMService.AddReservedIP` | `POST /v1/ipam/prefixes/{prefix_id}/reserved-ips` | `GetPrefix` |
| `remove_reserved_ip` | `IPAMService.RemoveReservedIP` | `DELETE /v1/ipam/prefixes/{prefix_id}/reserved-ips/{ip_address}` | `GetPrefix` |
| `update_node_placement_policy` | `NodePlacementService.UpdateNodePlacementPolicy` | `PUT /v1/node-placement-policy` | `ListRegions` for each override. Replaces the whole policy. |
| `create_vm_template` | `VMTemplateService.CreateVMTemplate` | `POST /v1/vmtemplate` | `ListNodes`. `template_id` must already exist on that node. `cloud_init_template_id` must already exist. |
| `create_plan` | `ProviderPlanService.CreatePlan` | `POST /v1/plans` | `ListPlans` with `isTemplate=true`, `ListRegions`, `ListNodes`. Clones the template. Does not send prices, CPU limits, or credit policy. |

`get_platform` and `get_region` also require the id to appear in `ListPlatforms` / `ListRegions`.
`get_agent` and `get_provider_customer` require `ListAgents` / `ListProviderCustomers`.
`get_prefix_utilization` requires `ListPrefixes`.

## Optional readiness

When `health.backendCheck` is true, `/readyz` calls
`MetadataService.HealthCheck` (`GET /v1/healthz`).
