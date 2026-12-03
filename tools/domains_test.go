package tools_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
	mcpserver "github.com/noderings/mcp/internal/mcp"
	"github.com/noderings/mcp/internal/service"
	"github.com/noderings/mcp/tools"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func domainClient(t *testing.T, fake *backend.Fake) *client.Client {
	t.Helper()
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"domains"}
	cfg.Tools.DisableWrite = false
	s := mcpserver.NewServer(mcpserver.Options{
		Name: "t", Version: "0.0.1", Logger: zerolog.Nop(), StdioIdentity: true,
	})
	tools.Register(s, service.New(fake), &cfg, backend.OrgTypeClient)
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
	return c
}

func call(t *testing.T, c *client.Client, name string, args map[string]any) (*mcp.CallToolResult, map[string]any) {
	t.Helper()
	res, err := c.CallTool(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Name: name, Arguments: args}})
	require.NoError(t, err)
	out := map[string]any{}
	if res.StructuredContent != nil {
		b, err := json.Marshal(res.StructuredContent)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(b, &out))
	}
	return res, out
}

func TestDomainToolsFlow(t *testing.T) {
	fake := &backend.Fake{
		DomainResults: []backend.DomainSearchResult{
			{Name: "evergreencoffee.com", TLD: "com", Availability: "available", Currency: "USD", FirstYearPrice: "10.46", RenewalPrice: "10.46"},
		},
		Domains: []backend.RegisteredDomain{{ID: "d-1", Name: "example.com", State: "active", TransferLock: true}},
	}
	c := domainClient(t, fake)

	res, out := call(t, c, "search_domains", map[string]any{"keywords": []string{"evergreen coffee"}})
	require.False(t, res.IsError)
	items := out["items"].([]any)
	require.Len(t, items, 1)
	require.Equal(t, "available", items[0].(map[string]any)["availability"])

	res, out = call(t, c, "create_domain_order", map[string]any{"names": []string{"evergreencoffee.com"}})
	require.False(t, res.IsError)
	require.Equal(t, false, out["charged"])
	require.Contains(t, out["checkout_url"], "https://noderings.com/domains/checkout/")
	require.Equal(t, 1, fake.CreateDomainOrderCalls)

	// Unlocking never reaches the backend.
	res, _ = call(t, c, "set_domain_transfer_lock", map[string]any{"name": "example.com", "locked": false})
	require.True(t, res.IsError)
	require.Zero(t, fake.DomainWriteCalls)

	// Turning auto-renew on without consent never reaches the backend.
	res, _ = call(t, c, "set_domain_auto_renew", map[string]any{"name": "example.com", "auto_renew": true})
	require.True(t, res.IsError)
	require.Zero(t, fake.DomainWriteCalls)
}

func TestDomainToolSchemasHaveNoSecrets(t *testing.T) {
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"domains"}
	cfg.Tools.DisableWrite = false
	for _, tool := range listRegisteredMCPTools(t, &cfg) {
		for _, banned := range []string{"auth_code", "reauth_token", "payment_method_id", "idempotency_key", "client_secret"} {
			require.NotContains(t, tool.InputSchema.Properties, banned, tool.Name)
			b, err := json.Marshal(tool.OutputSchema)
			require.NoError(t, err)
			require.NotContains(t, string(b), banned, tool.Name)
		}
	}
}

func TestDomainOrderToolsAreOmittedAsPaid(t *testing.T) {
	require.True(t, tools.IsPaidCreate("create_domain_order"))
	require.True(t, tools.IsPaidCreate("renew_domain"))
}
