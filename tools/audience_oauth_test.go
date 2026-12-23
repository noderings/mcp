package tools

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
	"github.com/noderings/mcp/internal/service"
)

func TestToolAudienceTableCoversClientAndProvider(t *testing.T) {
	client, ok := ToolAudience("list_virtual_machines")
	require.True(t, ok)
	require.Equal(t, AudienceClient, client)
	create, ok := ToolAudience("create_virtual_machine")
	require.True(t, ok)
	require.Equal(t, AudienceClient, create)
	provider, ok := ToolAudience("list_nodes")
	require.True(t, ok)
	require.Equal(t, AudienceProvider, provider)
	identity, ok := ToolAudience("get_identity")
	require.True(t, ok)
	require.Equal(t, AudienceAny, identity)

	require.True(t, client.Allows(backend.OrgTypeClient))
	require.False(t, client.Allows(backend.OrgTypeProvider))
	require.True(t, provider.Allows(backend.OrgTypeProvider))
	require.False(t, provider.Allows(backend.OrgTypeClient))
	require.True(t, identity.Allows(backend.OrgTypeUnknown))

	_, ok = ToolAudience("not_a_tool")
	require.False(t, ok)
}

func TestRegisterAllIncludesBothAudiences(t *testing.T) {
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"all"}
	cfg.Tools.DisableWrite = true
	s := server.NewMCPServer("test", "0.0.0", server.WithToolCapabilities(true))
	RegisterAll(s, service.New(&backend.Fake{}), &cfg)

	c, err := client.NewInProcessClient(s)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	ctx := context.Background()
	require.NoError(t, c.Start(ctx))
	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "test-client", Version: "0.0.1"}
	_, err = c.Initialize(ctx, initReq)
	require.NoError(t, err)
	listed, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	require.NoError(t, err)

	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	require.Contains(t, names, "list_virtual_machines")
	require.Contains(t, names, "list_nodes")
}
