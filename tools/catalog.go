package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"
	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type marketplaceArgs struct {
	Query string `json:"query" jsonschema:"required,description=Natural-language search query (1-500 chars) e.g. vps in germany with 2 vcpu"`
}

// RegisterPlans registers the subscription plan catalog (any organization type).
func RegisterPlans(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_plans", "List subscription plans.",
		func(ctx context.Context, _ emptyArgs) ([]backend.PlanSummary, error) {
			return svc.ListPlans(ctx)
		},
		readOnlyOpts()).Register(s)
}

// RegisterMarketplace registers marketplace search (client organizations only:
// the backend refuses marketplace reads for provider organizations).
func RegisterMarketplace(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_marketplace_offerings", "Search marketplace offerings with a natural-language query.",
		func(ctx context.Context, args marketplaceArgs) ([]backend.MarketplaceOfferingSummary, error) {
			return svc.ListMarketplaceOfferings(ctx, args.Query)
		},
		readOnlyOpts()).Register(s)
}
