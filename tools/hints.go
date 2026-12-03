package tools

import (
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
)

// readOnlyOpts are the annotations for a tool that only reads. name selects
// the display title from toolTitles.
func readOnlyOpts(name string) []mcp.ToolOption {
	return append(titleOpts(name),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithOpenWorldHintAnnotation(false),
	)
}

// writeOpts are the annotations for a mutating tool. destructive is true when
// the tool deletes, overwrites, or interrupts something that already exists.
func writeOpts(name string, destructive, idempotent bool) []mcp.ToolOption {
	return append(titleOpts(name),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(destructive),
		mcp.WithIdempotentHintAnnotation(idempotent),
		mcp.WithOpenWorldHintAnnotation(false),
	)
}

// titleOpts sets both the top-level tool title (MCP 2025-06-18 and later) and
// annotations.title (older clients). A tool without a title is a programming
// error, so it panics at registration time and in tests.
func titleOpts(name string) []mcp.ToolOption {
	title, ok := toolTitles[name]
	if !ok || title == "" {
		panic(fmt.Sprintf("tools: no title for tool %q; add it to toolTitles", name))
	}
	return []mcp.ToolOption{
		mcp.WithToolTitle(title),
		mcp.WithTitleAnnotation(title),
	}
}

// toolTitles are the human-readable names clients show instead of the tool name.
var toolTitles = map[string]string{
	// identity
	"get_identity":       "Get current identity",
	"list_organizations": "List organizations",
	"get_organization":   "Get organization",
	// tickets
	"list_tickets":  "List support tickets",
	"get_ticket":    "Get support ticket",
	"create_ticket": "Create support ticket",
	// catalog
	"list_plans":                 "List plans",
	"list_distros":               "List operating systems",
	"list_marketplace_offerings": "List marketplace offerings",
	"get_marketplace_plan":       "Get marketplace plan",
	// vms
	"list_virtual_machines":        "List virtual machines",
	"get_virtual_machine":          "Get virtual machine",
	"create_virtual_machine":       "Create virtual machine",
	"update_virtual_machine_power": "Start, stop, or reboot virtual machine",
	"delete_virtual_machine":       "Delete virtual machine",
	"create_snapshot":              "Create snapshot",
	"list_snapshots":               "List snapshots",
	"list_backups":                 "List backups",
	"list_firewall_rulesets":       "List firewall rule sets",
	"get_firewall_ruleset":         "Get firewall rule set",
	"list_ssh_keys":                "List SSH keys",
	// dns
	"list_dns_zones":         "List DNS zones",
	"get_dns_zone":           "Get DNS zone",
	"list_dns_records":       "List DNS records",
	"create_dns_zone":        "Create DNS zone",
	"upsert_dns_record":      "Create or update DNS record",
	"list_dns_geo_locations": "List GeoDNS locations",
	"list_dns_geo_records":   "List GeoDNS records",
	"check_dns_geo_record":   "Check GeoDNS answer by location",
	"upsert_dns_geo_record":  "Create or update GeoDNS record",
	"delete_dns_geo_record":  "Delete GeoDNS record",
	// domains
	"search_domains":           "Search domain names",
	"check_domains":            "Check domain availability",
	"list_tld_prices":          "List domain prices",
	"list_domains":             "List registered domains",
	"get_domain":               "Get registered domain",
	"list_domain_events":       "List domain activity",
	"list_domain_contacts":     "List domain contacts",
	"get_domain_order":         "Get domain order",
	"create_domain_order":      "Create domain order (pay in portal)",
	"renew_domain":             "Create domain renewal order (pay in portal)",
	"set_domain_nameservers":   "Set domain nameservers",
	"set_domain_auto_renew":    "Set domain auto-renew",
	"set_domain_transfer_lock": "Lock domain transfers",
	"set_domain_dnssec":        "Set domain DNSSEC",
	// provider
	"list_nodes":                        "List nodes",
	"get_node":                          "Get node",
	"list_platforms":                    "List platforms",
	"get_platform":                      "Get platform",
	"list_regions":                      "List regions",
	"get_region":                        "Get region",
	"list_agents":                       "List node agents",
	"get_agent":                         "Get node agent",
	"get_dashboard_summary":             "Get provider dashboard summary",
	"list_provider_virtual_machines":    "List provider virtual machines",
	"list_provider_customers":           "List provider customers",
	"get_provider_customer":             "Get provider customer",
	"list_networks":                     "List networks",
	"list_prefixes":                     "List IP prefixes",
	"get_prefix_utilization":            "Get IP prefix utilization",
	"list_vm_templates":                 "List VM templates",
	"list_preflight_checks":             "List preflight checks",
	"get_provider_onboarding_checklist": "Get provider onboarding checklist",
	"get_node_placement_policy":         "Get node placement policy",
	"create_network":                    "Create network",
	"create_prefix":                     "Create IP prefix",
	"add_reserved_ip":                   "Reserve IP address",
	"remove_reserved_ip":                "Release reserved IP address",
	"update_node_placement_policy":      "Replace node placement policy",
	"create_vm_template":                "Create VM template",
	"list_template_plans":               "List template plans",
	"create_plan":                       "Create plan",
}
