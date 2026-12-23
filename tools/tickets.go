package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"

	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

func RegisterTickets(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_tickets", "List support tickets.",
		func(ctx context.Context, _ emptyArgs) ([]backend.TicketSummary, error) {
			return svc.ListTickets(ctx)
		},
		readOnlyOpts("list_tickets")).Register(s)

	noderingsmcp.MustTool("get_ticket", "Get a support ticket by UUID.",
		func(ctx context.Context, args idArgs) (*backend.TicketSummary, error) {
			return svc.GetTicket(ctx, args.ID)
		},
		readOnlyOpts("get_ticket")).Register(s)
}

type createTicketArgs struct {
	Title   string `json:"title" jsonschema:"required,description=Ticket title (10-255 characters)"`
	Message string `json:"message" jsonschema:"required,description=Ticket message (10-16384 characters)"`
}

func RegisterTicketWrites(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("create_ticket", "Create a support ticket.",
		func(ctx context.Context, args createTicketArgs) (*backend.TicketSummary, error) {
			return svc.CreateTicket(ctx, args.Title, args.Message)
		},
		writeOpts("create_ticket", false, false)).Register(s)
}
