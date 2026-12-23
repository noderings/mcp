package mcpserver

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func TestOAuthToolFilterByOrgType(t *testing.T) {
	all := []mcp.Tool{
		{Name: "get_identity"},
		{Name: "list_virtual_machines"},
		{Name: "list_nodes"},
		{Name: "create_virtual_machine"},
	}

	t.Run("client", func(t *testing.T) {
		ctx := auth.WithIdentity(context.Background(), auth.Identity{
			Subject: "fp", Source: "oauth", OrgType: "client", OrgID: "o1", UserID: "u1",
		})
		got := oauthToolFilter(ctx, all)
		names := toolNames(got)
		require.Contains(t, names, "get_identity")
		require.Contains(t, names, "list_virtual_machines")
		require.Contains(t, names, "create_virtual_machine")
		require.NotContains(t, names, "list_nodes")
	})

	t.Run("provider", func(t *testing.T) {
		ctx := auth.WithIdentity(context.Background(), auth.Identity{
			Subject: "fp", Source: "oauth", OrgType: "provider", OrgID: "o1", UserID: "u1",
		})
		got := oauthToolFilter(ctx, all)
		names := toolNames(got)
		require.Contains(t, names, "get_identity")
		require.Contains(t, names, "list_nodes")
		require.NotContains(t, names, "list_virtual_machines")
		require.NotContains(t, names, "create_virtual_machine")
	})

	t.Run("unknown_oauth_type", func(t *testing.T) {
		ctx := auth.WithIdentity(context.Background(), auth.Identity{
			Subject: "fp", Source: "oauth", OrgType: "weird", OrgID: "o1", UserID: "u1",
		})
		got := oauthToolFilter(ctx, all)
		names := toolNames(got)
		require.Equal(t, []string{"get_identity"}, names)
	})

	t.Run("no_identity_lists_catalog", func(t *testing.T) {
		got := oauthToolFilter(context.Background(), all)
		require.Equal(t, toolNames(all), toolNames(got))
	})

	t.Run("non_oauth_identity_is_unknown_org", func(t *testing.T) {
		ctx := auth.WithIdentity(context.Background(), auth.Identity{
			Subject: "fp", Source: "http-bearer",
		})
		got := oauthToolFilter(ctx, all)
		require.Equal(t, []string{"get_identity"}, toolNames(got))
	})
}

func TestOAuthToolCallGuardForbidden(t *testing.T) {
	guard := oauthToolCallGuard(func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		t.Fatal("handler must not run")
		return nil, nil
	})
	ctx := auth.WithIdentity(context.Background(), auth.Identity{
		Subject: "fp", Source: "oauth", OrgType: "client", OrgID: "o1", UserID: "u1",
	})
	res, err := guard(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "list_nodes"}})
	require.NoError(t, err)
	require.True(t, res.IsError)
	text := mcp.GetTextFromContent(res.Content[0])
	require.Contains(t, text, string(toolerr.CodeForbidden))
}

func toolNames(tools []mcp.Tool) []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

func TestOmitPaidCreateFilter(t *testing.T) {
	all := []mcp.Tool{
		{Name: "get_identity"},
		{Name: "list_virtual_machines"},
		{Name: "create_virtual_machine"},
	}
	got := omitPaidCreate(all)
	names := toolNames(got)
	require.Equal(t, []string{"get_identity", "list_virtual_machines"}, names)
}

func TestChatGPTToolFilterStillAppliesOrgAndOmitsPaidCreate(t *testing.T) {
	all := []mcp.Tool{
		{Name: "get_identity"},
		{Name: "list_virtual_machines"},
		{Name: "create_virtual_machine"},
		{Name: "list_nodes"},
	}
	filter := composeToolFilter(Options{OAuthToolFilter: true, OmitPaidCreate: true})
	ctx := auth.WithIdentity(context.Background(), auth.Identity{
		Subject: "fp", Source: "oauth", OrgType: "client", OrgID: "o1", UserID: "u1",
	})
	names := toolNames(filter(ctx, all))
	require.Contains(t, names, "get_identity")
	require.Contains(t, names, "list_virtual_machines")
	require.NotContains(t, names, "create_virtual_machine")
	require.NotContains(t, names, "list_nodes")
}

func TestPaidCreateCallGuardForbidden(t *testing.T) {
	guard := paidCreateCallGuard(func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		t.Fatal("handler must not run")
		return nil, nil
	})
	res, err := guard(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "create_virtual_machine"}})
	require.NoError(t, err)
	require.True(t, res.IsError)
	text := mcp.GetTextFromContent(res.Content[0])
	require.Contains(t, text, string(toolerr.CodeForbidden))
}
