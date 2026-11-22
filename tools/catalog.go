package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"
	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type planIDArgs struct {
	PlanID string `json:"plan_id" jsonschema:"required,description=Marketplace plan UUID (the id from list_marketplace_offerings)"`
}

type marketplaceArgs struct {
	Query string `json:"query" jsonschema:"required,description=Natural-language search query (1-500 chars) e.g. vps in germany with 2 vcpu"`
}

// RegisterPlans registers the subscription plan catalog (any organization type).
func RegisterPlans(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_plans", "List Noderings subscription plans (billing tiers). Not the plan_id for create_virtual_machine; use list_marketplace_offerings for that. Not the plan_id for create_plan; use list_template_plans for that.",
		func(ctx context.Context, _ emptyArgs) ([]backend.PlanSummary, error) {
			return svc.ListPlans(ctx)
		},
		readOnlyOpts()).Register(s)
}

// RegisterCatalog registers the organization-agnostic catalog reads: the
// subscription plans and the guest OS list.
func RegisterCatalog(s *server.MCPServer, svc *service.Service) {
	RegisterPlans(s, svc)
	RegisterDistros(s, svc)
}

// RegisterDistros registers the guest OS catalog (any organization type).
func RegisterDistros(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_distros", "List guest operating systems. Use the distro value as create_virtual_machine.distro.",
		func(ctx context.Context, _ emptyArgs) ([]backend.DistroSummary, error) {
			return svc.ListDistros(ctx)
		},
		readOnlyOpts()).Register(s)
}

// RegisterMarketplace registers marketplace search (client organizations only:
// the backend refuses marketplace reads for provider organizations).
func RegisterMarketplace(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_marketplace_offerings", "Search marketplace offerings with a natural-language query. Returns both usage-based and fixed-price plans. Each row includes the plan_id (id), region_id, billing_type, price, currency, and billing_period for create_virtual_machine. A billing_type of subscription is a fixed price charged up front for that billing_period.",
		func(ctx context.Context, args marketplaceArgs) ([]backend.MarketplaceOfferingSummary, error) {
			return svc.ListMarketplaceOfferings(ctx, args.Query)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("get_marketplace_plan", "Get a marketplace plan by UUID with the regions it can be deployed in (region_id values for create_virtual_machine).",
		func(ctx context.Context, args planIDArgs) (*backend.MarketplacePlanSummary, error) {
			return svc.GetMarketplacePlan(ctx, args.PlanID)
		},
		readOnlyOpts()).Register(s)
}
