package tools_test

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
	mcpserver "github.com/noderings/mcp/internal/mcp"
	"github.com/noderings/mcp/internal/service"
	"github.com/noderings/mcp/tools"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func TestRegisterCategories(t *testing.T) {
	cfg := config.Default()
	cfg.Backend.GRPCAddress = "127.0.0.1:1"
	cfg.Backend.Token = "x"
	cfg.Tools.Enabled = []string{"identity", "vms"}
	s := server.NewMCPServer("t", "0.0.1", server.WithToolCapabilities(true))
	require.NotPanics(t, func() {
		tools.Register(s, service.New(&backend.Fake{}), &cfg)
	})
}

func TestListToolsEnabledCategories(t *testing.T) {
	identity := []string{"get_identity", "list_organizations", "get_organization"}
	vms := []string{
		"list_virtual_machines", "get_virtual_machine",
		"list_snapshots", "list_backups",
		"list_firewall_rulesets", "get_firewall_ruleset",
	}
	provider := []string{"list_nodes", "get_node", "list_platforms", "list_regions"}
	writes := []string{
		"create_virtual_machine", "update_virtual_machine_power", "create_snapshot",
		"upsert_dns_record", "create_ticket",
	}

	t.Run("identity_and_vms", func(t *testing.T) {
		names := listRegisteredTools(t, []string{"identity", "vms"})
		want := make([]string, 0, len(identity)+len(vms))
		want = append(want, identity...)
		want = append(want, vms...)
		require.ElementsMatch(t, want, names)
		for _, name := range provider {
			require.NotContains(t, names, name)
		}
		for _, name := range writes {
			require.NotContains(t, names, name)
		}
	})

	t.Run("identity_only", func(t *testing.T) {
		names := listRegisteredTools(t, []string{"identity"})
		require.ElementsMatch(t, identity, names)
	})

	t.Run("all_includes_provider", func(t *testing.T) {
		names := listRegisteredTools(t, []string{"all"})
		for _, name := range identity {
			require.Contains(t, names, name)
		}
		for _, name := range vms {
			require.Contains(t, names, name)
		}
		for _, name := range provider {
			require.Contains(t, names, name)
		}
		for _, name := range writes {
			require.NotContains(t, names, name)
		}
	})
}

func TestWriteToolsGatedByDisableWrite(t *testing.T) {
	writes := []string{
		"create_virtual_machine", "update_virtual_machine_power", "create_snapshot",
		"upsert_dns_record", "create_ticket",
	}

	t.Run("enabled_when_disable_write_false", func(t *testing.T) {
		cfg := config.Default()
		cfg.Tools.Enabled = []string{"all"}
		cfg.Tools.DisableWrite = false
		listed := listRegisteredMCPTools(t, &cfg)
		names := toolNames(listed)
		for _, name := range writes {
			require.Contains(t, names, name)
		}
		var create mcp.Tool
		for _, tool := range listed {
			if tool.Name == "create_virtual_machine" {
				create = tool
				break
			}
		}
		require.Equal(t, "create_virtual_machine", create.Name)
		require.Equal(t, "object", create.InputSchema.Type)
		require.Equal(t, "object", create.OutputSchema.Type)
		require.Contains(t, create.InputSchema.Properties, "ssh_key_ids")
		require.NotContains(t, create.InputSchema.Properties, "password")
		require.NotContains(t, create.InputSchema.Properties, "user_data")
		require.NotContains(t, create.InputSchema.Properties, "cloud_init_user_data_id")
		require.Contains(t, create.OutputSchema.Properties, "success")
	})

	t.Run("writes_follow_category", func(t *testing.T) {
		cfg := config.Default()
		cfg.Tools.Enabled = []string{"identity"}
		cfg.Tools.DisableWrite = false
		names := toolNames(listRegisteredMCPTools(t, &cfg))
		require.NotContains(t, names, "create_virtual_machine")
		require.NotContains(t, names, "create_ticket")
		require.NotContains(t, names, "create_dns_record")
	})
}

func TestCallWriteTools(t *testing.T) {
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"vms", "dns", "tickets"}
	cfg.Tools.DisableWrite = false
	fake := &backend.Fake{}
	s := mcpserver.NewServer(mcpserver.Options{
		Name: "t", Version: "0.0.1", Logger: zerolog.Nop(), StdioIdentity: true,
	})
	tools.Register(s, service.New(fake), &cfg)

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

	planID := "11111111-1111-1111-1111-111111111111"
	regionID := "22222222-2222-2222-2222-222222222222"
	keyID := "33333333-3333-3333-3333-333333333333"
	idem := "44444444-4444-4444-4444-444444444444"
	zoneID := "55555555-5555-5555-5555-555555555555"
	fake.Plans = []backend.PlanSummary{{ID: planID, Name: "plan"}}
	fake.Regions = []backend.RegionSummary{{ID: regionID, Name: "eu"}}
	fake.Zones = []backend.DNSZoneSummary{{ID: zoneID, Name: "example.com"}}

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "create_virtual_machine",
			Arguments: map[string]any{
				"hostname":        "web-1",
				"plan_id":         planID,
				"region_id":       regionID,
				"distro":          "DISTRO_UBUNTU_24_04",
				"ssh_key_ids":     []string{keyID},
				"idempotency_key": idem,
			},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.NotNil(t, fake.LastCreateVM)
	require.Equal(t, []string{keyID}, fake.LastCreateVM.SSHKeyIDs)
	require.Equal(t, "web-1", fake.LastCreateVM.Hostname)

	res, err = c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "update_virtual_machine_power",
			Arguments: map[string]any{
				"id":     idem,
				"action": "start",
			},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	res, err = c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "create_snapshot",
			Arguments: map[string]any{"vm_id": idem, "description": "nightly"},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	res, err = c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "upsert_dns_record",
			Arguments: map[string]any{
				"zone_id": zoneID,
				"name":    "www",
				"type":    "A",
				"content": "1.2.3.4",
				"ttl":     300,
			},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	res, err = c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "create_ticket",
			Arguments: map[string]any{
				"title":   "Need help with VM",
				"message": "The instance will not boot after snapshot restore.",
			},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)
}

func TestCallWriteToolWhenDisabled(t *testing.T) {
	names := listRegisteredTools(t, []string{"all"})
	require.NotContains(t, names, "create_virtual_machine")

	cfg := config.Default()
	cfg.Tools.Enabled = []string{"vms"}
	s := server.NewMCPServer("t", "0.0.1", server.WithToolCapabilities(true))
	tools.Register(s, service.New(&backend.Fake{}), &cfg)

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

	_, err = c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "create_virtual_machine",
			Arguments: map[string]any{
				"hostname": "web-1",
			},
		},
	})
	require.Error(t, err)
}

func TestCallWriteToolRejectsUnknownFields(t *testing.T) {
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"vms"}
	cfg.Tools.DisableWrite = false
	s := mcpserver.NewServer(mcpserver.Options{
		Name: "t", Version: "0.0.1", Logger: zerolog.Nop(), StdioIdentity: true,
	})
	tools.Register(s, service.New(&backend.Fake{
		Plans:   []backend.PlanSummary{{ID: "11111111-1111-1111-1111-111111111111", Name: "plan"}},
		Regions: []backend.RegionSummary{{ID: "22222222-2222-2222-2222-222222222222", Name: "eu"}},
	}), &cfg)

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

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "create_virtual_machine",
			Arguments: map[string]any{
				"hostname":        "web-1",
				"plan_id":         "11111111-1111-1111-1111-111111111111",
				"region_id":       "22222222-2222-2222-2222-222222222222",
				"distro":          "DISTRO_UBUNTU_24_04",
				"ssh_key_ids":     []string{"33333333-3333-3333-3333-333333333333"},
				"idempotency_key": "44444444-4444-4444-4444-444444444444",
				"password":        "must-not-be-accepted",
			},
		},
	})
	require.NoError(t, err)
	require.True(t, res.IsError)
	text := mcp.GetTextFromContent(res.Content[0])
	require.NotContains(t, text, "must-not-be-accepted")
	require.Contains(t, text, "invalid")
}

func TestToolAnnotations(t *testing.T) {
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"all"}
	cfg.Tools.DisableWrite = false
	listed := listRegisteredMCPTools(t, &cfg)

	writes := map[string]struct {
		destructive bool
		idempotent  bool
	}{
		"create_virtual_machine":       {false, true},
		"update_virtual_machine_power": {true, false},
		"create_snapshot":              {false, false},
		"upsert_dns_record":            {true, true},
		"create_ticket":                {false, false},
	}

	require.NotEmpty(t, listed)
	for _, tool := range listed {
		require.NotNil(t, tool.Annotations.ReadOnlyHint, tool.Name)
		require.NotNil(t, tool.Annotations.DestructiveHint, tool.Name)
		require.NotNil(t, tool.Annotations.IdempotentHint, tool.Name)
		require.NotNil(t, tool.Annotations.OpenWorldHint, tool.Name)
		require.True(t, *tool.Annotations.OpenWorldHint, tool.Name)
		if w, ok := writes[tool.Name]; ok {
			require.False(t, *tool.Annotations.ReadOnlyHint, tool.Name)
			require.Equal(t, w.destructive, *tool.Annotations.DestructiveHint, tool.Name)
			require.Equal(t, w.idempotent, *tool.Annotations.IdempotentHint, tool.Name)
			continue
		}
		require.True(t, *tool.Annotations.ReadOnlyHint, tool.Name)
		require.False(t, *tool.Annotations.DestructiveHint, tool.Name)
		require.True(t, *tool.Annotations.IdempotentHint, tool.Name)
	}
}

func listRegisteredTools(t *testing.T, enabled []string) []string {
	t.Helper()
	cfg := config.Default()
	cfg.Tools.Enabled = enabled
	return toolNames(listRegisteredMCPTools(t, &cfg))
}

func listRegisteredMCPTools(t *testing.T, cfg *config.Config) []mcp.Tool {
	t.Helper()
	s := server.NewMCPServer("t", "0.0.1", server.WithToolCapabilities(true))
	tools.Register(s, service.New(&backend.Fake{}), cfg)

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
	require.NotNil(t, listed)

	for _, tool := range listed.Tools {
		require.Equal(t, "object", tool.InputSchema.Type, tool.Name)
		require.Equal(t, "object", tool.OutputSchema.Type, tool.Name)
		require.NotEmpty(t, tool.OutputSchema.Properties, tool.Name)
	}
	return listed.Tools
}

func toolNames(tools []mcp.Tool) []string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	return names
}
