package tools_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
	mcpserver "github.com/noderings/mcp/internal/mcp"
	"github.com/noderings/mcp/internal/service"
	"github.com/noderings/mcp/tools"
)

func poolToolClient(t *testing.T, fake *backend.Fake) *client.Client {
	t.Helper()
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"dns"}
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

func callPoolTool(t *testing.T, c *client.Client, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := c.CallTool(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Name: name, Arguments: args}})
	require.NoError(t, err)
	return res
}

// structured decodes a tool's structured result.
func structured(t *testing.T, res *mcp.CallToolResult, out any) {
	t.Helper()
	require.False(t, res.IsError, "%v", res.Content)
	b, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, out))
}

func TestCallDNSPoolTools(t *testing.T) {
	const zoneID = "55555555-5555-5555-5555-555555555555"
	fake := &backend.Fake{Zones: []backend.DNSZoneSummary{{ID: zoneID, Name: "example.com"}}}
	c := poolToolClient(t, fake)

	var created backend.DNSPoolDetail
	structured(t, callPoolTool(t, c, "create_dns_pool", map[string]any{
		"zone_id": zoneID,
		"name":    "app",
		"type":    "A",
		"ttl":     60,
		"endpoints": []any{
			map[string]any{"address": "203.0.113.10", "label": "primary"},
			map[string]any{"address": "203.0.113.20", "label": "backup", "priority": 2},
		},
	}), &created)
	id := created.Pool.ID
	require.NotEmpty(t, id)
	require.Equal(t, 1, fake.CreateDNSPoolCalls)
	require.Equal(t, []string{"203.0.113.10"}, created.Pool.Published)

	var list backend.DNSPoolList
	structured(t, callPoolTool(t, c, "list_dns_pools", map[string]any{}), &list)
	require.True(t, list.Available)
	require.Len(t, list.Pools, 1)
	require.Equal(t, 10, list.Plan.MaxPools)

	// Changing one setting keeps the rest of the pool, endpoints included.
	var updated backend.DNSPoolDetail
	structured(t, callPoolTool(t, c, "update_dns_pool", map[string]any{"id": id, "ttl": 120}), &updated)
	require.Equal(t, int64(120), updated.Pool.TTL)
	require.True(t, updated.Pool.Enabled)
	require.Len(t, updated.Pool.Endpoints, 2)

	var steered backend.DNSPoolDetail
	structured(t, callPoolTool(t, c, "update_dns_pool_steering", map[string]any{"id": id, "action": "drain", "endpoint": "203.0.113.10"}), &steered)
	require.Equal(t, []string{"203.0.113.20"}, steered.Pool.Published)
	require.True(t, fake.LastUpdateDNSPool.Endpoints[0].Drained)

	structured(t, callPoolTool(t, c, "update_dns_pool_steering", map[string]any{"id": id, "action": "undrain", "endpoint": "203.0.113.10"}), &steered)
	structured(t, callPoolTool(t, c, "update_dns_pool_steering", map[string]any{"id": id, "action": "force", "endpoint": "203.0.113.20"}), &steered)
	require.Equal(t, "forced", steered.Pool.Status)
	structured(t, callPoolTool(t, c, "update_dns_pool_steering", map[string]any{"id": id, "action": "unforce"}), &steered)
	require.Equal(t, "healthy", steered.Pool.Status)

	var got backend.DNSPoolDetail
	structured(t, callPoolTool(t, c, "get_dns_pool", map[string]any{"id": id}), &got)
	require.Equal(t, "app.example.com", got.Pool.FQDN)
	require.NotNil(t, got.Events)

	res := callPoolTool(t, c, "create_dns_pool", map[string]any{
		"zone_id": zoneID, "name": "app", "type": "A",
		"endpoints": []any{map[string]any{"address": "10.0.0.1"}},
	})
	require.True(t, res.IsError)
	require.Contains(t, mcp.GetTextFromContent(res.Content[0]), "public")
	require.Equal(t, 1, fake.CreateDNSPoolCalls)

	var deleted backend.WriteResult
	structured(t, callPoolTool(t, c, "delete_dns_pool", map[string]any{"id": id}), &deleted)
	require.True(t, deleted.Success)
	require.False(t, fake.LastDeleteDNSPoolRecord, "the record stays unless delete_record is set")
	require.Empty(t, fake.DNSPools)
}

func TestDNSPoolToolsWithoutEarlyAccess(t *testing.T) {
	fake := &backend.Fake{DNSPoolsClosed: true}
	c := poolToolClient(t, fake)

	var list backend.DNSPoolList
	structured(t, callPoolTool(t, c, "list_dns_pools", map[string]any{}), &list)
	require.False(t, list.Available)
	require.Contains(t, list.Note, "early access")

	res := callPoolTool(t, c, "get_dns_pool", map[string]any{"id": "55555555-5555-5555-5555-555555555555"})
	require.True(t, res.IsError)
	require.Contains(t, mcp.GetTextFromContent(res.Content[0]), "forbidden")
}

// Every tool that changes what a pool answers says how fast that reaches
// visitors, and none claims to proxy traffic.
func TestDNSPoolToolDescriptionsAreHonest(t *testing.T) {
	c := poolToolClient(t, &backend.Fake{})
	listed, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	require.NoError(t, err)
	seen := 0
	for _, tool := range listed.Tools {
		if !strings.Contains(tool.Name, "dns_pool") {
			continue
		}
		seen++
		require.NotContains(t, strings.ToLower(tool.Description), "instantly", tool.Name)
		switch tool.Name {
		case "create_dns_pool", "update_dns_pool", "update_dns_pool_steering":
			require.Contains(t, tool.Description, "not a proxy", tool.Name)
			require.Contains(t, tool.Description, "one to two minutes", tool.Name)
			require.Contains(t, tool.Description, "never instant", tool.Name)
		}
	}
	require.Equal(t, 6, seen)
}
