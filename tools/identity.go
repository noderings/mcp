package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"
	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type emptyArgs struct{}

type idArgs struct {
	ID string `json:"id" jsonschema:"required,description=Resource UUID"`
}

func RegisterIdentity(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("get_identity", "Get the authenticated Noderings identity (service account).",
		func(ctx context.Context, _ emptyArgs) (*backend.Identity, error) {
			return svc.GetIdentity(ctx)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("list_organizations", "List organizations visible to the service account.",
		func(ctx context.Context, _ emptyArgs) ([]backend.OrganizationSummary, error) {
			return svc.ListOrganizations(ctx)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("get_organization", "Get an organization by UUID.",
		func(ctx context.Context, args idArgs) (*backend.OrganizationSummary, error) {
			return svc.GetOrganization(ctx, args.ID)
		},
		readOnlyOpts()).Register(s)
}
