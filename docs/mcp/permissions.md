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
| `vms`, `dns`, `domains`, `list_marketplace_offerings`, `get_marketplace_plan` | yes | no | no |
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

## dns (writes)

| Tool | gRPC | HTTP |
|------|------|------|
| `create_dns_zone` | `DnsZoneService.CreateDnsZone` | `POST /v1/dns/zones` |
| `upsert_dns_record` | `DnsRecordService.UpsertDnsRecord` | `PUT /v1/dns/zones/{id}/records` |
| `upsert_dns_geo_record` | `DnsRecordService.UpsertDnsGeoRecord` | `PUT /v1/dns/zones/{id}/geo-records` |
| `delete_dns_geo_record` | `DnsRecordService.DeleteDnsGeoRecord` | `DELETE /v1/dns/zones/{id}/geo-records` |

## domains (read)

| Tool | gRPC | HTTP |
|------|------|------|
| `search_domains` | `DomainSearchService.SearchDomains` (once per keyword) | `POST /v1/registrar/search` |
| `check_domains` | `DomainSearchService.CheckDomains` | `POST /v1/registrar/check` |
| `list_tld_prices` | `DomainSearchService.ListTldPrices` | `GET /v1/registrar/tlds` |
| `list_domains` | `RegisteredDomainService.ListRegisteredDomains` | `GET /v1/registrar/domains` |
| `get_domain` | `RegisteredDomainService.GetRegisteredDomain` | `GET /v1/registrar/domains/{name}` |
| `list_domain_events` | `RegisteredDomainService.ListDomainEvents` | `GET /v1/registrar/domains/{name}/events` |
| `list_domain_contacts` | `DomainContactService.ListDomainContacts` | `GET /v1/registrar/contacts` |
| `get_domain_order` | `DomainOrderService.GetDomainOrder` | `GET /v1/registrar/orders/{id}` |

`search_domains` takes 1-5 keywords. The MCP client's model extracts them from
the user's sentence ("a domain for my evergreen coffee shop" becomes
`evergreen coffee`); each keyword is one search, and rows are merged by name.
Signed-in callers do not need a Turnstile token. Contacts are returned without
phone, street or extension data, events without IP addresses, and domains
without contact details. There is no auth-code tool: transfer auth codes are
shown only in the portal.

## domains (writes)

| Tool | gRPC | HTTP |
|------|------|------|
| `create_domain_order` | `DomainOrderService.CreateDomainOrder`, then `PriceDomainOrder` | `POST /v1/registrar/orders`, `POST /v1/registrar/orders/{id}/price` |
| `renew_domain` | `RegisteredDomainService.RenewDomain`, then `DomainOrderService.PriceDomainOrder` | `POST /v1/registrar/domains/{name}/renew`, `POST /v1/registrar/orders/{id}/price` |
| `set_domain_nameservers` | `RegisteredDomainService.SetDomainNameservers` | `PUT /v1/registrar/domains/{name}/nameservers` |
| `set_domain_auto_renew` | `RegisteredDomainService.SetDomainAutoRenew` | `PUT /v1/registrar/domains/{name}/auto-renew` |
| `set_domain_transfer_lock` | `RegisteredDomainService.SetDomainTransferLock` (lock only) | `PUT /v1/registrar/domains/{name}/lock` |
| `set_domain_dnssec` | `RegisteredDomainService.SetDomainDnssec` | `PUT /v1/registrar/domains/{name}/dnssec` |

**Nothing here charges a card.** Domains are paid by card only, with the
customer's acceptance of the current terms and consent to renewal charges, and
3-D Secure cannot be completed by a non-interactive caller. So
`create_domain_order` and `renew_domain` create and price the order (tax
included when known) and return `checkout_url`; the user pays there.
`DomainOrderService.CheckoutDomainOrder` is not vendored and the server never
sends a payment method. Both tools mint the idempotency key themselves (like
`create_virtual_machine`), so repeating a call returns the same order. Both are
left out of the `/chatgpt` endpoint with the other paid-create tools.

`set_domain_auto_renew` with `auto_renew: true` needs `mit_consent: true`
(the user agreed to renewal charges on the saved card); without it the call is
refused before the backend is contacted. `set_domain_transfer_lock` only
locks: unlocking needs a fresh sign-in (`REAUTH_REQUIRED`) and is refused with
a link to the domain's portal page. When the backend answers
`REAUTH_REQUIRED`, the tool returns `failed_precondition` with that link as the
hint; other registrar reasons keep the backend's message.

The service account (or, in OAuth mode, the acting user) needs `read` on the
read RPCs and `update` on the `Set*` RPCs. `RenewDomain` maps to the
`purchase` action, which the built-in roles grant only to Owner, Admin and
Billing.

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
