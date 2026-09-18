package tools

import (
	"github.com/mark3labs/mcp-go/server"
	"github.com/noderings/mcp/internal/config"
	"github.com/noderings/mcp/internal/service"
)

// Register adds enabled tool categories to the MCP server.
// Write tools are registered only when tools.disableWrite is false.
func Register(s *server.MCPServer, svc *service.Service, cfg *config.Config) {
	if cfg.CategoryEnabled("identity") {
		RegisterIdentity(s, svc)
	}
	if cfg.CategoryEnabled("vms") {
		RegisterVMs(s, svc)
		if !cfg.Tools.DisableWrite {
			RegisterVMWrites(s, svc)
		}
	}
	if cfg.CategoryEnabled("dns") {
		RegisterDNS(s, svc)
		if !cfg.Tools.DisableWrite {
			RegisterDNSWrites(s, svc)
		}
	}
	if cfg.CategoryEnabled("tickets") {
		RegisterTickets(s, svc)
		if !cfg.Tools.DisableWrite {
			RegisterTicketWrites(s, svc)
		}
	}
	if cfg.CategoryEnabled("catalog") {
		RegisterCatalog(s, svc)
	}
	if cfg.CategoryEnabled("provider") {
		RegisterProvider(s, svc)
	}
}
