package tools_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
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
		tools.Register(s, service.New(&backend.Fake{}), &cfg, backend.OrgTypeClient)
	})
}

func TestListToolsEnabledCategories(t *testing.T) {
	identity := []string{"get_identity", "list_organizations", "get_organization"}
	vms := []string{
		"list_virtual_machines", "get_virtual_machine",
		"list_snapshots", "list_backups",
		"list_firewall_rulesets", "get_firewall_ruleset",
		"list_ssh_keys",
	}
	provider := []string{
		"list_nodes", "get_node", "list_platforms", "get_platform", "list_regions", "get_region",
		"list_agents", "get_agent", "get_dashboard_summary", "list_provider_virtual_machines",
		"list_provider_customers", "get_provider_customer", "list_networks", "list_prefixes",
		"get_prefix_utilization", "list_vm_templates", "list_preflight_checks",
		"get_provider_onboarding_checklist", "get_node_placement_policy", "list_template_plans",
	}
	writes := []string{
		"create_virtual_machine", "update_virtual_machine_power", "delete_virtual_machine", "create_snapshot",
		"create_dns_zone", "upsert_dns_record", "create_ticket",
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

	t.Run("all_for_client_org", func(t *testing.T) {
		names := listRegisteredTools(t, []string{"all"})
		for _, name := range identity {
			require.Contains(t, names, name)
		}
		for _, name := range vms {
			require.Contains(t, names, name)
		}
		for _, name := range provider {
			require.NotContains(t, names, name)
		}
		for _, name := range writes {
			require.NotContains(t, names, name)
		}
	})
}

// audienceTools is the expected tool set per organization type when every
// category is enabled and writes are off.
var (
	anyOrgTools = []string{
		"get_identity", "list_organizations", "get_organization",
		"list_tickets", "get_ticket",
		"list_plans", "list_distros",
	}
	clientOnlyTools = []string{
		"list_virtual_machines", "get_virtual_machine",
		"list_snapshots", "list_backups",
		"list_firewall_rulesets", "get_firewall_ruleset",
		"list_dns_zones", "get_dns_zone", "list_dns_records",
		"list_ssh_keys",
		"list_marketplace_offerings", "get_marketplace_plan",
	}
	providerOnlyTools = []string{
		"list_nodes", "get_node", "list_platforms", "get_platform", "list_regions", "get_region",
		"list_agents", "get_agent", "get_dashboard_summary", "list_provider_virtual_machines",
		"list_provider_customers", "get_provider_customer", "list_networks", "list_prefixes",
		"get_prefix_utilization", "list_vm_templates", "list_preflight_checks",
		"get_provider_onboarding_checklist", "get_node_placement_policy", "list_template_plans",
	}
)

func TestRegisterFiltersByOrgType(t *testing.T) {
	all := []string{"all"}

	t.Run("client", func(t *testing.T) {
		names := listRegisteredToolsFor(t, all, backend.OrgTypeClient)
		want := append(append([]string{}, anyOrgTools...), clientOnlyTools...)
		require.ElementsMatch(t, want, names)
	})

	t.Run("provider", func(t *testing.T) {
		names := listRegisteredToolsFor(t, all, backend.OrgTypeProvider)
		want := append(append([]string{}, anyOrgTools...), providerOnlyTools...)
		require.ElementsMatch(t, want, names)
		require.NotContains(t, names, "list_marketplace_offerings")
		require.NotContains(t, names, "get_marketplace_plan")
		require.NotContains(t, names, "list_ssh_keys")
	})

	t.Run("unknown_registers_only_org_agnostic_tools", func(t *testing.T) {
		names := listRegisteredToolsFor(t, all, backend.OrgTypeUnknown)
		require.ElementsMatch(t, anyOrgTools, names)
	})

	t.Run("category_gating_still_applies", func(t *testing.T) {
		names := listRegisteredToolsFor(t, []string{"catalog"}, backend.OrgTypeClient)
		require.ElementsMatch(t, []string{"list_plans", "list_distros", "list_marketplace_offerings", "get_marketplace_plan"}, names)

		names = listRegisteredToolsFor(t, []string{"catalog"}, backend.OrgTypeProvider)
		require.ElementsMatch(t, []string{"list_plans", "list_distros"}, names)
	})

	t.Run("provider_category_is_hidden_from_client_org", func(t *testing.T) {
		names := listRegisteredToolsFor(t, []string{"provider"}, backend.OrgTypeClient)
		require.Empty(t, names)
	})

	t.Run("writes_follow_audience", func(t *testing.T) {
		cfg := config.Default()
		cfg.Tools.Enabled = all
		cfg.Tools.DisableWrite = false

		provider := toolNames(listRegisteredMCPToolsFor(t, &cfg, backend.OrgTypeProvider))
		require.Contains(t, provider, "create_ticket")
		require.Contains(t, provider, "create_network")
		require.Contains(t, provider, "create_prefix")
		require.Contains(t, provider, "create_plan")
		require.NotContains(t, provider, "create_virtual_machine")
		require.NotContains(t, provider, "delete_virtual_machine")
		require.NotContains(t, provider, "upsert_dns_record")

		unknown := toolNames(listRegisteredMCPToolsFor(t, &cfg, backend.OrgTypeUnknown))
		require.Contains(t, unknown, "create_ticket")
		require.NotContains(t, unknown, "create_virtual_machine")

		client := toolNames(listRegisteredMCPToolsFor(t, &cfg, backend.OrgTypeClient))
		require.Contains(t, client, "create_virtual_machine")
		require.Contains(t, client, "delete_virtual_machine")
		require.Contains(t, client, "create_dns_zone")
		require.Contains(t, client, "upsert_dns_record")
		require.Contains(t, client, "create_ticket")
		require.NotContains(t, client, "create_network")
		require.NotContains(t, client, "create_plan")
	})
}

func TestRegisterReportsSkippedGroups(t *testing.T) {
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"all"}
	newServer := func() *server.MCPServer {
		return server.NewMCPServer("t", "0.0.1", server.WithToolCapabilities(true))
	}
	svc := service.New(&backend.Fake{})

	require.ElementsMatch(t,
		[]string{"vms(client)", "dns(client)", "catalog(client)", "provider(provider)"},
		tools.Register(newServer(), svc, &cfg, backend.OrgTypeUnknown))
	require.Equal(t, []string{"provider(provider)"},
		tools.Register(newServer(), svc, &cfg, backend.OrgTypeClient))

	cfg.Tools.Enabled = []string{"identity"}
	require.Empty(t, tools.Register(newServer(), svc, &cfg, backend.OrgTypeUnknown))
}

func TestAudienceAllows(t *testing.T) {
	cases := []struct {
		audience tools.Audience
		org      backend.OrgType
		want     bool
	}{
		{tools.AudienceAny, backend.OrgTypeClient, true},
		{tools.AudienceAny, backend.OrgTypeProvider, true},
		{tools.AudienceAny, backend.OrgTypeUnknown, true},
		{tools.AudienceClient, backend.OrgTypeClient, true},
		{tools.AudienceClient, backend.OrgTypeProvider, false},
		{tools.AudienceClient, backend.OrgTypeUnknown, false},
		{tools.AudienceProvider, backend.OrgTypeProvider, true},
		{tools.AudienceProvider, backend.OrgTypeClient, false},
		{tools.AudienceProvider, backend.OrgTypeUnknown, false},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, tc.audience.Allows(tc.org), "%s vs %s", tc.audience, tc.org)
	}
}

func TestWriteToolsGatedByDisableWrite(t *testing.T) {
	writes := []string{
		"create_virtual_machine", "update_virtual_machine_power", "delete_virtual_machine", "create_snapshot",
		"create_dns_zone", "upsert_dns_record", "create_ticket",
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
		require.Contains(t, create.Description, "price and billing period")
		require.Contains(t, create.Description, "only after the user explicitly asked to buy that plan")
		require.Contains(t, create.Description, "tell the user to open the URL and approve in their bank app, then call create_virtual_machine again with the same arguments")
		require.Equal(t, "object", create.InputSchema.Type)
		require.Equal(t, "object", create.OutputSchema.Type)
		require.Contains(t, create.InputSchema.Properties, "ssh_key_ids")
		require.NotContains(t, create.InputSchema.Properties, "idempotency_key")
		require.Contains(t, create.InputSchema.Required, "hostname")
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
		require.NotContains(t, names, "create_dns_zone")
		require.NotContains(t, names, "upsert_dns_record")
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

	planID := "11111111-1111-1111-1111-111111111111"
	regionID := "22222222-2222-2222-2222-222222222222"
	keyID := "33333333-3333-3333-3333-333333333333"
	zoneID := "55555555-5555-5555-5555-555555555555"
	fake.MarketplacePlans = []backend.MarketplacePlanSummary{{
		ID: planID, Code: "SC-GC-1C-1G-20",
		Regions: []backend.PlanRegionSummary{{RegionID: regionID, City: "Frankfurt", Country: "Germany"}},
	}}
	fake.SSHKeys = []backend.SSHKeySummary{{ID: keyID, Name: "laptop"}}
	fake.Zones = []backend.DNSZoneSummary{{ID: zoneID, Name: "example.com"}}

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "create_virtual_machine",
			Arguments: map[string]any{
				"hostname":    "web-1",
				"plan_id":     planID,
				"region_id":   regionID,
				"distro":      "DISTRO_UBUNTU_24_04",
				"ssh_key_ids": []string{keyID},
			},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.NotNil(t, fake.LastCreateVM)
	require.Equal(t, []string{keyID}, fake.LastCreateVM.SSHKeyIDs)
	require.Equal(t, "web-1", fake.LastCreateVM.Hostname)
	vmID := fake.LastCreateVM.IdempotencyKey
	require.NoError(t, uuid.Validate(vmID))

	res, err = c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "update_virtual_machine_power",
			Arguments: map[string]any{
				"id":     vmID,
				"action": "start",
			},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	res, err = c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "create_snapshot",
			Arguments: map[string]any{"vm_id": vmID, "description": "nightly"},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	res, err = c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "delete_virtual_machine",
			Arguments: map[string]any{"id": vmID},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.Equal(t, 1, fake.DeleteVirtualMachineCalls)
	require.Equal(t, vmID, fake.LastDeleteVMID)

	res, err = c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "create_dns_zone",
			Arguments: map[string]any{"name": "newzone.example"},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.Equal(t, 1, fake.CreateDNSZoneCalls)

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

func TestCallCreateVirtualMachineOmitsIdempotencyKey(t *testing.T) {
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"vms"}
	cfg.Tools.DisableWrite = false
	planID := "11111111-1111-1111-1111-111111111111"
	regionID := "22222222-2222-2222-2222-222222222222"
	keyID := "33333333-3333-3333-3333-333333333333"
	fake := &backend.Fake{
		MarketplacePlans: []backend.MarketplacePlanSummary{{
			ID:      planID,
			Regions: []backend.PlanRegionSummary{{RegionID: regionID, City: "Frankfurt", Country: "Germany"}},
		}},
		SSHKeys: []backend.SSHKeySummary{{ID: keyID, Name: "laptop"}},
	}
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

	args := map[string]any{
		"hostname":    "web-1",
		"plan_id":     planID,
		"region_id":   regionID,
		"distro":      "DISTRO_UBUNTU_24_04",
		"ssh_key_ids": []string{keyID},
	}
	res, err := c.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "create_virtual_machine", Arguments: args}})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.NotNil(t, fake.LastCreateVM)
	minted := fake.LastCreateVM.IdempotencyKey
	require.NoError(t, uuid.Validate(minted))

	res, err = c.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "create_virtual_machine", Arguments: args}})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.Equal(t, minted, fake.LastCreateVM.IdempotencyKey)
	require.Equal(t, 2, fake.CreateVirtualMachineCalls)
}

func TestCallCreateVirtualMachineRequiresActionKeepsIdempotencyKey(t *testing.T) {
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"vms"}
	cfg.Tools.DisableWrite = false
	planID := "11111111-1111-1111-1111-111111111111"
	regionID := "22222222-2222-2222-2222-222222222222"
	keyID := "33333333-3333-3333-3333-333333333333"
	confirmURL := "https://app.noderings.com/billing/confirm-vm-purchase/aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	fake := &backend.Fake{
		MarketplacePlans: []backend.MarketplacePlanSummary{{
			ID:      planID,
			Regions: []backend.PlanRegionSummary{{RegionID: regionID, City: "Frankfurt", Country: "Germany"}},
		}},
		SSHKeys: []backend.SSHKeySummary{{ID: keyID, Name: "laptop"}},
		CreateVMResults: []backend.CreateVirtualMachineResult{
			{Status: "requires_action", Amount: "12.00", Currency: "EUR", ConfirmationURL: confirmURL},
			{Success: true},
		},
	}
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

	args := map[string]any{
		"hostname":    "web-1",
		"plan_id":     planID,
		"region_id":   regionID,
		"distro":      "DISTRO_UBUNTU_24_04",
		"ssh_key_ids": []string{keyID},
	}
	res, err := c.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "create_virtual_machine", Arguments: args}})
	require.NoError(t, err)
	require.False(t, res.IsError)
	waiting := decodeCreateVMResult(t, res)
	require.Equal(t, "requires_action", waiting.Status)
	require.Equal(t, "12.00", waiting.Amount)
	require.Equal(t, "EUR", waiting.Currency)
	require.Equal(t, confirmURL, waiting.ConfirmationURL)
	require.NotContains(t, waiting.ConfirmationURL, "secret")
	encoded, err := json.Marshal(res)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "client_secret")
	require.NotContains(t, string(encoded), "idempotency")
	minted := fake.LastCreateVM.IdempotencyKey

	res, err = c.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "create_virtual_machine", Arguments: args}})
	require.NoError(t, err)
	require.False(t, res.IsError)
	done := decodeCreateVMResult(t, res)
	require.True(t, done.Success)
	require.Empty(t, done.Status)
	require.Equal(t, minted, fake.LastCreateVM.IdempotencyKey)
	require.Equal(t, 2, fake.CreateVirtualMachineCalls)
}

func decodeCreateVMResult(t *testing.T, res *mcp.CallToolResult) backend.CreateVirtualMachineResult {
	t.Helper()
	raw, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	var out backend.CreateVirtualMachineResult
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func TestCallWriteToolWhenDisabled(t *testing.T) {
	names := listRegisteredTools(t, []string{"all"})
	require.NotContains(t, names, "create_virtual_machine")

	cfg := config.Default()
	cfg.Tools.Enabled = []string{"vms"}
	s := server.NewMCPServer("t", "0.0.1", server.WithToolCapabilities(true))
	tools.Register(s, service.New(&backend.Fake{}), &cfg, backend.OrgTypeClient)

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
	}), &cfg, backend.OrgTypeClient)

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
				"hostname":    "web-1",
				"plan_id":     "11111111-1111-1111-1111-111111111111",
				"region_id":   "22222222-2222-2222-2222-222222222222",
				"distro":      "DISTRO_UBUNTU_24_04",
				"ssh_key_ids": []string{"33333333-3333-3333-3333-333333333333"},
				"password":    "must-not-be-accepted",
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
	// Client and provider sets overlap on org-agnostic tools; together they cover every tool.
	listed := append(
		listRegisteredMCPToolsFor(t, &cfg, backend.OrgTypeClient),
		listRegisteredMCPToolsFor(t, &cfg, backend.OrgTypeProvider)...,
	)

	writes := map[string]struct {
		destructive bool
		idempotent  bool
	}{
		"create_virtual_machine":       {false, true},
		"update_virtual_machine_power": {true, false},
		"delete_virtual_machine":       {true, true},
		"create_snapshot":              {false, false},
		"create_dns_zone":              {false, false},
		"upsert_dns_record":            {true, true},
		"create_ticket":                {false, false},
		"create_network":               {false, false},
		"create_prefix":                {false, false},
		"add_reserved_ip":              {false, false},
		"remove_reserved_ip":           {false, false},
		"update_node_placement_policy": {false, true},
		"create_vm_template":           {false, false},
		"create_plan":                  {false, false},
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

// listRegisteredTools lists tools for a client organization.
func listRegisteredTools(t *testing.T, enabled []string) []string {
	t.Helper()
	return listRegisteredToolsFor(t, enabled, backend.OrgTypeClient)
}

func listRegisteredToolsFor(t *testing.T, enabled []string, org backend.OrgType) []string {
	t.Helper()
	cfg := config.Default()
	cfg.Tools.Enabled = enabled
	return toolNames(listRegisteredMCPToolsFor(t, &cfg, org))
}

// listRegisteredMCPTools lists tools for a client organization.
func listRegisteredMCPTools(t *testing.T, cfg *config.Config) []mcp.Tool {
	t.Helper()
	return listRegisteredMCPToolsFor(t, cfg, backend.OrgTypeClient)
}

func listRegisteredMCPToolsFor(t *testing.T, cfg *config.Config, org backend.OrgType) []mcp.Tool {
	t.Helper()
	s := server.NewMCPServer("t", "0.0.1", server.WithToolCapabilities(true))
	tools.Register(s, service.New(&backend.Fake{}), cfg, org)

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
