package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"
	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type marketplaceArgs struct {
	Query string `json:"query,omitempty" jsonschema:"description=Optional search query"`
}

func RegisterCatalog(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_plans", "List subscription plans.",
		func(ctx context.Context, _ emptyArgs) ([]backend.PlanSummary, error) {
			return svc.ListPlans(ctx)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("list_marketplace_offerings", "List marketplace offerings (optional query).",
		func(ctx context.Context, args marketplaceArgs) ([]backend.MarketplaceOfferingSummary, error) {
			return svc.ListMarketplaceOfferings(ctx, args.Query)
		},
		readOnlyOpts()).Register(s)
}
