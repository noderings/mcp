package backend

import (
	"context"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
)

func (c *grpcClient) GetPlatform(ctx context.Context, id string) (*PlatformSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.platforms.GetPlatform(ctx, &protov1.GetPlatformRequest{Id: id})
	if err != nil {
		return nil, err
	}
	p := resp.GetPlatform()
	if p == nil {
		return nil, errNotFound("platform")
	}
	summary := mapPlatform(p)
	return &summary, nil
}

func (c *grpcClient) GetRegion(ctx context.Context, id string) (*RegionSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.regions.GetRegion(ctx, &protov1.GetRegionRequest{Id: id})
	if err != nil {
		return nil, err
	}
	summary := mapRegion(resp)
	return &summary, nil
}

func (c *grpcClient) ListAgents(ctx context.Context) ([]AgentSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]AgentSummary, int32, error) {
		resp, err := c.agents.ListAgents(ctx, &protov1.ListAgentsRequest{Page: page, PageSize: defaultListPageSize})
		if err != nil {
			return nil, 0, err
		}
		out := make([]AgentSummary, 0, len(resp.GetAgents()))
		for _, a := range resp.GetAgents() {
			out = append(out, mapAgent(a.GetAgent()))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) GetAgent(ctx context.Context, id string) (*AgentSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.agents.GetAgent(ctx, &protov1.GetAgentRequest{Id: id})
	if err != nil {
		return nil, err
	}
	a := resp.GetAgent()
	if a == nil {
		return nil, errNotFound("agent")
	}
	summary := mapAgent(a)
	return &summary, nil
}

func (c *grpcClient) GetDashboardSummary(ctx context.Context) (*DashboardSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.dashboard.GetDashboardSummary(ctx, &protov1.GetDashboardSummaryRequest{})
	if err != nil {
		return nil, err
	}
	out := mapDashboardSummary(resp)
	return &out, nil
}

func (c *grpcClient) ListProviderVirtualMachines(ctx context.Context, in ListProviderVMsParams) ([]ProviderVMSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]ProviderVMSummary, int32, error) {
		pageSize := defaultListPageSize
		req := &protov1.ListDashboardVirtualMachinesRequest{VmPage: &page, VmPageSize: &pageSize}
		if in.NodeID != "" {
			req.NodeId = &in.NodeID
		}
		if in.RegionID != "" {
			req.RegionId = &in.RegionID
		}
		if in.PlatformID != "" {
			req.PlatformId = &in.PlatformID
		}
		if in.CustomerEmailContains != "" {
			req.CustomerEmailContains = &in.CustomerEmailContains
		}
		resp, err := c.dashboard.ListDashboardVirtualMachines(ctx, req)
		if err != nil {
			return nil, 0, err
		}
		out := make([]ProviderVMSummary, 0, len(resp.GetVirtualMachines()))
		for _, row := range resp.GetVirtualMachines() {
			out = append(out, mapProviderVM(row))
		}
		return out, resp.GetDashboardVmCountTotal(), nil
	})
}

func (c *grpcClient) ListProviderCustomers(ctx context.Context) ([]ProviderCustomerSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]ProviderCustomerSummary, int32, error) {
		pageSize := defaultListPageSize
		resp, err := c.customers.ListProviderCustomers(ctx, &protov1.ListProviderCustomersRequest{
			Page: &page, PageSize: &pageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]ProviderCustomerSummary, 0, len(resp.GetCustomers()))
		for _, row := range resp.GetCustomers() {
			out = append(out, mapProviderCustomer(row))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) GetProviderCustomer(ctx context.Context, clientOrganizationID string) (*ProviderCustomerSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.customers.GetProviderCustomer(ctx, &protov1.GetProviderCustomerRequest{ClientOrganizationId: clientOrganizationID})
	if err != nil {
		return nil, err
	}
	row := resp.GetCustomer()
	if row == nil {
		return nil, errNotFound("provider_customer")
	}
	summary := mapProviderCustomer(row)
	return &summary, nil
}

func (c *grpcClient) ListNetworks(ctx context.Context) ([]NetworkSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]NetworkSummary, int32, error) {
		resp, err := c.ipam.ListNetworks(ctx, &protov1.ListNetworksRequest{Page: page, PageSize: defaultListPageSize})
		if err != nil {
			return nil, 0, err
		}
		out := make([]NetworkSummary, 0, len(resp.GetNetworks()))
		for _, n := range resp.GetNetworks() {
			out = append(out, mapNetwork(n))
		}
		return out, resp.GetTotal(), nil
	})
}

func (c *grpcClient) ListPrefixes(ctx context.Context, networkID string) ([]PrefixSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]PrefixSummary, int32, error) {
		resp, err := c.ipam.ListPrefixes(ctx, &protov1.ListPrefixesRequest{
			Page: page, PageSize: defaultListPageSize, FilterNetworkId: networkID,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]PrefixSummary, 0, len(resp.GetPrefixes()))
		for _, p := range resp.GetPrefixes() {
			out = append(out, mapPrefix(p))
		}
		return out, resp.GetTotal(), nil
	})
}

func (c *grpcClient) GetPrefix(ctx context.Context, id string) (*PrefixSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.ipam.GetPrefix(ctx, &protov1.GetPrefixRequest{Id: id})
	if err != nil {
		return nil, err
	}
	p := resp.GetPrefix()
	if p == nil {
		return nil, errNotFound("prefix")
	}
	summary := mapPrefix(p)
	return &summary, nil
}

func (c *grpcClient) GetPrefixUtilization(ctx context.Context, prefixID string) (*PrefixUtilization, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.ipam.GetPrefixUtilization(ctx, &protov1.GetPrefixUtilizationRequest{PrefixId: prefixID})
	if err != nil {
		return nil, err
	}
	out := mapPrefixUtilization(resp)
	return &out, nil
}

func (c *grpcClient) ListVMTemplates(ctx context.Context) ([]VMTemplateSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]VMTemplateSummary, int32, error) {
		resp, err := c.vmTemplates.ListVMTemplates(ctx, &protov1.ListVMTemplatesRequest{Page: page, PageSize: defaultListPageSize})
		if err != nil {
			return nil, 0, err
		}
		out := make([]VMTemplateSummary, 0, len(resp.GetVmTemplates()))
		for _, t := range resp.GetVmTemplates() {
			out = append(out, mapVMTemplate(t))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) ListPreflightChecks(ctx context.Context) ([]PreflightPlanSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]PreflightPlanSummary, int32, error) {
		pageSize := defaultListPageSize
		resp, err := c.preflight.ListPreflightChecks(ctx, &protov1.ListPreflightChecksRequest{Page: &page, PageSize: &pageSize})
		if err != nil {
			return nil, 0, err
		}
		out := make([]PreflightPlanSummary, 0, len(resp.GetPlans()))
		for _, p := range resp.GetPlans() {
			out = append(out, mapPreflightPlan(p))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) GetProviderOnboardingChecklist(ctx context.Context) (*OnboardingChecklist, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.onboarding.GetProviderOnboardingChecklist(ctx, &protov1.GetProviderOnboardingChecklistRequest{})
	if err != nil {
		return nil, err
	}
	out := mapOnboardingChecklist(resp)
	return &out, nil
}

func (c *grpcClient) GetNodePlacementPolicy(ctx context.Context) (*NodePlacementPolicy, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.nodePlacement.GetNodePlacementPolicy(ctx, &protov1.GetNodePlacementPolicyRequest{})
	if err != nil {
		return nil, err
	}
	out := mapNodePlacementPolicy(resp.GetPolicy())
	return &out, nil
}

func (c *grpcClient) CreateNetwork(ctx context.Context, in CreateNetworkParams) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.ipam.CreateNetwork(ctx, &protov1.CreateNetworkRequest{
		Name: in.Name, Description: in.Description, DnsServers: in.DNSServers, MacAddressPrefix: in.MacAddressPrefix,
	})
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *grpcClient) CreatePrefix(ctx context.Context, in CreatePrefixParams) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.ipam.CreatePrefix(ctx, &protov1.CreatePrefixRequest{
		NetworkId: in.NetworkID, Cidr: in.CIDR, Gateway: in.Gateway, ReservedIps: in.ReservedIPs,
		AllocationStrategy: allocationStrategyProto(in.AllocationStrategy), Description: in.Description,
		VmAssignmentPrefixLength: in.VMAssignmentPrefixLength,
	})
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *grpcClient) AddReservedIP(ctx context.Context, prefixID, ipAddress string) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.ipam.AddReservedIP(ctx, &protov1.AddReservedIPRequest{PrefixId: prefixID, IpAddress: ipAddress})
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *grpcClient) RemoveReservedIP(ctx context.Context, prefixID, ipAddress string) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.ipam.RemoveReservedIP(ctx, &protov1.RemoveReservedIPRequest{PrefixId: prefixID, IpAddress: ipAddress})
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *grpcClient) UpdateNodePlacementPolicy(ctx context.Context, in UpdateNodePlacementPolicyParams) (*NodePlacementPolicy, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	overrides := make([]*protov1.NodePlacementRegionOverride, 0, len(in.RegionOverrides))
	for _, o := range in.RegionOverrides {
		overrides = append(overrides, &protov1.NodePlacementRegionOverride{
			RegionId: o.RegionID, Strategy: nodePlacementStrategyProto(o.Strategy),
		})
	}
	resp, err := c.nodePlacement.UpdateNodePlacementPolicy(ctx, &protov1.UpdateNodePlacementPolicyRequest{
		DefaultStrategy: nodePlacementStrategyProto(in.DefaultStrategy), RegionOverrides: overrides,
	})
	if err != nil {
		return nil, err
	}
	out := mapNodePlacementPolicy(resp.GetPolicy())
	return &out, nil
}

func (c *grpcClient) CreateVMTemplate(ctx context.Context, in CreateVMTemplateParams) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.vmTemplates.CreateVMTemplate(ctx, &protov1.CreateVMTemplateRequest{
		Name: in.Name, Distro: distroProto(in.Distro), TemplateId: in.TemplateID, NodeId: in.NodeID,
		CloudInitTemplateId: in.CloudInitTemplateID,
	})
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}
