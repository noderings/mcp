package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"

	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type listTemplatePlansArgs struct {
	Code string `json:"code,omitempty" jsonschema:"description=Optional template code\\, for example SC-GC-1C-1G-20"`
}

func RegisterProvider(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_nodes", "List provider nodes.",
		func(ctx context.Context, _ emptyArgs) ([]backend.NodeSummary, error) {
			return svc.ListNodes(ctx)
		},
		readOnlyOpts("list_nodes")).Register(s)

	noderingsmcp.MustTool("get_node", "Get a provider node by UUID.",
		func(ctx context.Context, args idArgs) (*backend.NodeSummary, error) {
			return svc.GetNode(ctx, args.ID)
		},
		readOnlyOpts("get_node")).Register(s)

	noderingsmcp.MustTool("list_platforms", "List platforms.",
		func(ctx context.Context, _ emptyArgs) ([]backend.PlatformSummary, error) {
			return svc.ListPlatforms(ctx)
		},
		readOnlyOpts("list_platforms")).Register(s)

	noderingsmcp.MustTool("list_regions", "List regions.",
		func(ctx context.Context, _ emptyArgs) ([]backend.RegionSummary, error) {
			return svc.ListRegions(ctx)
		},
		readOnlyOpts("list_regions")).Register(s)

	noderingsmcp.MustTool("get_platform", "Get a platform by UUID. Includes driver, service status, and endpoint URL.",
		func(ctx context.Context, args idArgs) (*backend.PlatformSummary, error) {
			return svc.GetPlatform(ctx, args.ID)
		},
		readOnlyOpts("get_platform")).Register(s)

	noderingsmcp.MustTool("get_region", "Get a region by UUID.",
		func(ctx context.Context, args idArgs) (*backend.RegionSummary, error) {
			return svc.GetRegion(ctx, args.ID)
		},
		readOnlyOpts("get_region")).Register(s)

	noderingsmcp.MustTool("list_agents", "List provider agents. Does not return peering configuration or install commands.",
		func(ctx context.Context, _ emptyArgs) ([]backend.AgentSummary, error) {
			return svc.ListAgents(ctx)
		},
		readOnlyOpts("list_agents")).Register(s)

	noderingsmcp.MustTool("get_agent", "Get a provider agent by UUID. Does not return peering configuration or error text.",
		func(ctx context.Context, args idArgs) (*backend.AgentSummary, error) {
			return svc.GetAgent(ctx, args.ID)
		},
		readOnlyOpts("get_agent")).Register(s)

	noderingsmcp.MustTool("list_vm_templates", "List VM templates. template_id is the hypervisor template id already present on the node.",
		func(ctx context.Context, _ emptyArgs) ([]backend.VMTemplateSummary, error) {
			return svc.ListVMTemplates(ctx)
		},
		readOnlyOpts("list_vm_templates")).Register(s)

	noderingsmcp.MustTool("list_preflight_checks", "List marketplace preflight status for provider plans.",
		func(ctx context.Context, _ emptyArgs) ([]backend.PreflightPlanSummary, error) {
			return svc.ListPreflightChecks(ctx)
		},
		readOnlyOpts("list_preflight_checks")).Register(s)

	noderingsmcp.MustTool("list_template_plans", "List template plans a provider can clone. These are not subscription tiers. Pass code to narrow the list. Use an id from here as create_plan.plan_id. Prices are not returned.",
		func(ctx context.Context, args listTemplatePlansArgs) ([]backend.TemplatePlanSummary, error) {
			return svc.ListTemplatePlans(ctx, args.Code)
		},
		readOnlyOpts("list_template_plans")).Register(s)

	noderingsmcp.MustTool("get_provider_onboarding_checklist", "Get the provider onboarding checklist.",
		func(ctx context.Context, _ emptyArgs) (*backend.OnboardingChecklist, error) {
			return svc.GetProviderOnboardingChecklist(ctx)
		},
		readOnlyOpts("get_provider_onboarding_checklist")).Register(s)

	noderingsmcp.MustTool("get_node_placement_policy", "Get the node placement policy. Read this before update_node_placement_policy; that call replaces the whole policy.",
		func(ctx context.Context, _ emptyArgs) (*backend.NodePlacementPolicy, error) {
			return svc.GetNodePlacementPolicy(ctx)
		},
		readOnlyOpts("get_node_placement_policy")).Register(s)

	RegisterProviderFleet(s, svc)
	RegisterProviderIPAM(s, svc)
}
