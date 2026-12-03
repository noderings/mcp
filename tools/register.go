package tools

import (
	"github.com/mark3labs/mcp-go/server"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
	"github.com/noderings/mcp/internal/service"
)

type registerFunc func(*server.MCPServer, *service.Service)

// group is one unit of tools that are enabled together. Several groups may
// share a category (for example catalog) when their audiences differ.
type group struct {
	category string
	audience Audience
	read     registerFunc
	write    registerFunc // nil when the group has no mutating tools
}

// groups is the single source of truth for which tools exist, which
// `tools.enabled` category enables them, and which organization type they are for.
var groups = []group{
	{category: "identity", audience: AudienceAny, read: RegisterIdentity},
	{category: "vms", audience: AudienceClient, read: RegisterVMs, write: RegisterVMWrites},
	{category: "dns", audience: AudienceClient, read: RegisterDNS, write: RegisterDNSWrites},
	{category: "domains", audience: AudienceClient, read: RegisterDomains, write: RegisterDomainWrites},
	// Providers may use ticketing, so tickets are offered to every organization.
	{category: "tickets", audience: AudienceAny, read: RegisterTickets, write: RegisterTicketWrites},
	{category: "catalog", audience: AudienceAny, read: RegisterCatalog},
	{category: "catalog", audience: AudienceClient, read: RegisterMarketplace},
	{category: "provider", audience: AudienceProvider, read: RegisterProvider, write: RegisterProviderWrites},
}

// Register adds the tool groups that are both enabled by config and relevant
// to org. Write tools are registered only when tools.disableWrite is false.
//
// When org is unknown only AudienceAny groups are registered, so a failed
// organization lookup never widens the tool surface.
//
// It returns the enabled groups that were skipped because their audience does
// not match org, formatted as "category(audience)", so callers can log them.
func Register(s *server.MCPServer, svc *service.Service, cfg *config.Config, org backend.OrgType) (skipped []string) {
	for _, g := range groups {
		if !cfg.CategoryEnabled(g.category) {
			continue
		}
		if !g.audience.Allows(org) {
			skipped = append(skipped, g.category+"("+g.audience.String()+")")
			continue
		}
		g.read(s, svc)
		if g.write != nil && !cfg.Tools.DisableWrite {
			g.write(s, svc)
		}
	}
	return skipped
}

// RegisterAll registers every enabled group for both client and provider
// audiences. Used when authMode=oauth so per-session filtering can hide tools.
func RegisterAll(s *server.MCPServer, svc *service.Service, cfg *config.Config) {
	seen := make(map[string]struct{})
	for _, g := range groups {
		if !cfg.CategoryEnabled(g.category) {
			continue
		}
		key := g.category + "/" + g.audience.String()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		g.read(s, svc)
		if g.write != nil && !cfg.Tools.DisableWrite {
			g.write(s, svc)
		}
	}
}

// ToolAudience returns the audience for a registered tool name.
// The boolean is false when name is not in the audience table.
func ToolAudience(name string) (Audience, bool) {
	a, ok := toolAudiences[name]
	return a, ok
}

// toolAudiences must stay aligned with register_test audienceTools lists.
var toolAudiences = map[string]Audience{
	"get_identity":                      AudienceAny,
	"list_organizations":                AudienceAny,
	"get_organization":                  AudienceAny,
	"list_tickets":                      AudienceAny,
	"get_ticket":                        AudienceAny,
	"create_ticket":                     AudienceAny,
	"list_plans":                        AudienceAny,
	"list_distros":                      AudienceAny,
	"list_virtual_machines":             AudienceClient,
	"get_virtual_machine":               AudienceClient,
	"create_virtual_machine":            AudienceClient,
	"update_virtual_machine_power":      AudienceClient,
	"delete_virtual_machine":            AudienceClient,
	"create_snapshot":                   AudienceClient,
	"list_snapshots":                    AudienceClient,
	"list_backups":                      AudienceClient,
	"list_firewall_rulesets":            AudienceClient,
	"get_firewall_ruleset":              AudienceClient,
	"list_dns_zones":                    AudienceClient,
	"get_dns_zone":                      AudienceClient,
	"list_dns_records":                  AudienceClient,
	"create_dns_zone":                   AudienceClient,
	"upsert_dns_record":                 AudienceClient,
	"list_dns_geo_locations":            AudienceClient,
	"list_dns_geo_records":              AudienceClient,
	"check_dns_geo_record":              AudienceClient,
	"upsert_dns_geo_record":             AudienceClient,
	"delete_dns_geo_record":             AudienceClient,
	"list_ssh_keys":                     AudienceClient,
	"search_domains":                    AudienceClient,
	"check_domains":                     AudienceClient,
	"list_tld_prices":                   AudienceClient,
	"list_domains":                      AudienceClient,
	"get_domain":                        AudienceClient,
	"list_domain_events":                AudienceClient,
	"list_domain_contacts":              AudienceClient,
	"get_domain_order":                  AudienceClient,
	"create_domain_order":               AudienceClient,
	"renew_domain":                      AudienceClient,
	"set_domain_nameservers":            AudienceClient,
	"set_domain_auto_renew":             AudienceClient,
	"set_domain_transfer_lock":          AudienceClient,
	"set_domain_dnssec":                 AudienceClient,
	"list_marketplace_offerings":        AudienceClient,
	"get_marketplace_plan":              AudienceClient,
	"list_nodes":                        AudienceProvider,
	"get_node":                          AudienceProvider,
	"list_platforms":                    AudienceProvider,
	"get_platform":                      AudienceProvider,
	"list_regions":                      AudienceProvider,
	"get_region":                        AudienceProvider,
	"list_agents":                       AudienceProvider,
	"get_agent":                         AudienceProvider,
	"get_dashboard_summary":             AudienceProvider,
	"list_provider_virtual_machines":    AudienceProvider,
	"list_provider_customers":           AudienceProvider,
	"get_provider_customer":             AudienceProvider,
	"list_networks":                     AudienceProvider,
	"list_prefixes":                     AudienceProvider,
	"get_prefix_utilization":            AudienceProvider,
	"list_vm_templates":                 AudienceProvider,
	"list_preflight_checks":             AudienceProvider,
	"get_provider_onboarding_checklist": AudienceProvider,
	"get_node_placement_policy":         AudienceProvider,
	"create_network":                    AudienceProvider,
	"create_prefix":                     AudienceProvider,
	"add_reserved_ip":                   AudienceProvider,
	"remove_reserved_ip":                AudienceProvider,
	"update_node_placement_policy":      AudienceProvider,
	"create_vm_template":                AudienceProvider,
	"list_template_plans":               AudienceProvider,
	"create_plan":                       AudienceProvider,
}
