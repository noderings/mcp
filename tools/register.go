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
	// Providers may use ticketing, so tickets are offered to every organization.
	{category: "tickets", audience: AudienceAny, read: RegisterTickets, write: RegisterTicketWrites},
	{category: "catalog", audience: AudienceAny, read: RegisterPlans},
	{category: "catalog", audience: AudienceClient, read: RegisterMarketplace},
	{category: "provider", audience: AudienceProvider, read: RegisterProvider},
}

// Register adds the tool groups that are both enabled by config and relevant
// to org. Write tools are registered only when tools.disableWrite is false.
//
// When org is unknown only AudienceAny groups are registered, so a failed
// organization lookup never widens the tool surface.
func Register(s *server.MCPServer, svc *service.Service, cfg *config.Config, org backend.OrgType) {
	for _, g := range groups {
		if !cfg.CategoryEnabled(g.category) || !g.audience.Allows(org) {
			continue
		}
		g.read(s, svc)
		if g.write != nil && !cfg.Tools.DisableWrite {
			g.write(s, svc)
		}
	}
}
