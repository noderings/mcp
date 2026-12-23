package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"

	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type listPrefixesArgs struct {
	NetworkID string `json:"network_id,omitempty" jsonschema:"description=Network UUID from list_networks. Omit this and the tool tells you to call list_networks first."`
}

type prefixIDArgs struct {
	PrefixID string `json:"prefix_id" jsonschema:"required,description=Prefix UUID from list_prefixes"`
}

func RegisterProviderIPAM(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_networks", "List IPAM networks.",
		func(ctx context.Context, _ emptyArgs) ([]backend.NetworkSummary, error) {
			return svc.ListNetworks(ctx)
		},
		readOnlyOpts("list_networks")).Register(s)

	noderingsmcp.MustTool("list_prefixes", "List IPAM prefixes for one network. Pass network_id from list_networks. An empty network_id returns a note to call list_networks first.",
		func(ctx context.Context, args listPrefixesArgs) ([]backend.PrefixSummary, error) {
			return svc.ListPrefixes(ctx, args.NetworkID)
		},
		readOnlyOpts("list_prefixes")).Register(s)

	noderingsmcp.MustTool("get_prefix_utilization", "Get address utilization for one prefix.",
		func(ctx context.Context, args prefixIDArgs) (*backend.PrefixUtilization, error) {
			return svc.GetPrefixUtilization(ctx, args.PrefixID)
		},
		readOnlyOpts("get_prefix_utilization")).Register(s)
}
