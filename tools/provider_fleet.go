package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"

	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type listProviderVMsArgs struct {
	NodeID        string `json:"node_id,omitempty" jsonschema:"description=Optional node UUID filter"`
	RegionID      string `json:"region_id,omitempty" jsonschema:"description=Optional region UUID filter"`
	PlatformID    string `json:"platform_id,omitempty" jsonschema:"description=Optional platform UUID filter"`
	CustomerEmail string `json:"customer_email,omitempty" jsonschema:"description=Optional case-insensitive substring of the customer contact email"`
}

type providerCustomerArgs struct {
	ClientOrganizationID string `json:"client_organization_id" jsonschema:"required,description=Customer organization UUID from list_provider_customers"`
}

func RegisterProviderFleet(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("get_dashboard_summary", "Summarize the provider fleet: active VMs, customers, nodes, tickets, and region and plan breakdowns.",
		func(ctx context.Context, _ emptyArgs) (*backend.DashboardSummary, error) {
			return svc.GetDashboardSummary(ctx)
		},
		readOnlyOpts("get_dashboard_summary")).Register(s)

	noderingsmcp.MustTool("list_provider_virtual_machines", "List guest virtual machines running on this provider. This is the provider view; it does not include MAC addresses.",
		func(ctx context.Context, args listProviderVMsArgs) ([]backend.ProviderVMSummary, error) {
			return svc.ListProviderVirtualMachines(ctx, backend.ListProviderVMsParams{
				NodeID: args.NodeID, RegionID: args.RegionID, PlatformID: args.PlatformID,
				CustomerEmailContains: args.CustomerEmail,
			})
		},
		readOnlyOpts("list_provider_virtual_machines")).Register(s)

	noderingsmcp.MustTool("list_provider_customers", "List customer organizations that have purchased from this provider. Does not include payment details.",
		func(ctx context.Context, _ emptyArgs) ([]backend.ProviderCustomerSummary, error) {
			return svc.ListProviderCustomers(ctx)
		},
		readOnlyOpts("list_provider_customers")).Register(s)

	noderingsmcp.MustTool("get_provider_customer", "Get one customer organization by UUID. Does not include payment details or billing amounts.",
		func(ctx context.Context, args providerCustomerArgs) (*backend.ProviderCustomerSummary, error) {
			return svc.GetProviderCustomer(ctx, args.ClientOrganizationID)
		},
		readOnlyOpts("get_provider_customer")).Register(s)
}
