package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"
	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

func RegisterProvider(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_nodes", "List provider nodes.",
		func(ctx context.Context, _ emptyArgs) ([]backend.NodeSummary, error) {
			return svc.ListNodes(ctx)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("get_node", "Get a provider node by UUID.",
		func(ctx context.Context, args idArgs) (*backend.NodeSummary, error) {
			return svc.GetNode(ctx, args.ID)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("list_platforms", "List platforms.",
		func(ctx context.Context, _ emptyArgs) ([]backend.PlatformSummary, error) {
			return svc.ListPlatforms(ctx)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("list_regions", "List regions.",
		func(ctx context.Context, _ emptyArgs) ([]backend.RegionSummary, error) {
			return svc.ListRegions(ctx)
		},
		readOnlyOpts()).Register(s)
}
