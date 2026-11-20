package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
)

func (c *httpClient) GetPlatform(ctx context.Context, id string) (*PlatformSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetPlatformResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathPlatform, url.PathEscape(id)), nil, &resp); err != nil {
		return nil, err
	}
	p := resp.GetPlatform()
	if p == nil {
		return nil, errNotFound("platform")
	}
	summary := mapPlatform(p)
	return &summary, nil
}

func (c *httpClient) GetRegion(ctx context.Context, id string) (*RegionSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.Region
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathRegion, url.PathEscape(id)), nil, &resp); err != nil {
		return nil, err
	}
	summary := mapRegion(&resp)
	return &summary, nil
}

func (c *httpClient) ListAgents(ctx context.Context) ([]AgentSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]AgentSummary, int32, error) {
		var resp protov1.ListAgentsResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathAgents, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]AgentSummary, 0, len(resp.GetAgents()))
		for _, a := range resp.GetAgents() {
			out = append(out, mapAgent(a.GetAgent()))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) GetAgent(ctx context.Context, id string) (*AgentSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetAgentResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathAgent, url.PathEscape(id)), nil, &resp); err != nil {
		return nil, err
	}
	a := resp.GetAgent()
	if a == nil {
		return nil, errNotFound("agent")
	}
	summary := mapAgent(a)
	return &summary, nil
}

func (c *httpClient) GetDashboardSummary(ctx context.Context) (*DashboardSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetDashboardSummaryResponse
	if err := c.do(ctx, http.MethodGet, pathDashboardSummary, nil, &resp); err != nil {
		return nil, err
	}
	out := mapDashboardSummary(&resp)
	return &out, nil
}

func (c *httpClient) ListProviderVirtualMachines(ctx context.Context, in ListProviderVMsParams) ([]ProviderVMSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]ProviderVMSummary, int32, error) {
		q := url.Values{}
		q.Set("vmPage", strconv.FormatInt(int64(page), 10))
		q.Set("vmPageSize", strconv.FormatInt(int64(defaultListPageSize), 10))
		if in.NodeID != "" {
			q.Set("nodeId", in.NodeID)
		}
		if in.RegionID != "" {
			q.Set("regionId", in.RegionID)
		}
		if in.PlatformID != "" {
			q.Set("platformId", in.PlatformID)
		}
		if in.CustomerEmailContains != "" {
			q.Set("customerEmailContains", in.CustomerEmailContains)
		}
		var resp protov1.ListDashboardVirtualMachinesResponse
		if err := c.do(ctx, http.MethodGet, pathDashboardVMs+"?"+q.Encode(), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]ProviderVMSummary, 0, len(resp.GetVirtualMachines()))
		for _, row := range resp.GetVirtualMachines() {
			out = append(out, mapProviderVM(row))
		}
		return out, resp.GetDashboardVmCountTotal(), nil
	})
}

func (c *httpClient) ListProviderCustomers(ctx context.Context) ([]ProviderCustomerSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]ProviderCustomerSummary, int32, error) {
		var resp protov1.ListProviderCustomersResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathProviderCustomers, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]ProviderCustomerSummary, 0, len(resp.GetCustomers()))
		for _, row := range resp.GetCustomers() {
			out = append(out, mapProviderCustomer(row))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) GetProviderCustomer(ctx context.Context, clientOrganizationID string) (*ProviderCustomerSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetProviderCustomerResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathProviderCustomer, url.PathEscape(clientOrganizationID)), nil, &resp); err != nil {
		return nil, err
	}
	row := resp.GetCustomer()
	if row == nil {
		return nil, errNotFound("provider_customer")
	}
	summary := mapProviderCustomer(row)
	return &summary, nil
}

func (c *httpClient) ListNetworks(ctx context.Context) ([]NetworkSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]NetworkSummary, int32, error) {
		var resp protov1.ListNetworksResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathIPAMNetworks, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]NetworkSummary, 0, len(resp.GetNetworks()))
		for _, n := range resp.GetNetworks() {
			out = append(out, mapNetwork(n))
		}
		return out, resp.GetTotal(), nil
	})
}

func (c *httpClient) ListPrefixes(ctx context.Context, networkID string) ([]PrefixSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]PrefixSummary, int32, error) {
		q := url.Values{}
		q.Set("page", strconv.FormatInt(int64(page), 10))
		q.Set("pageSize", strconv.FormatInt(int64(defaultListPageSize), 10))
		q.Set("filterNetworkId", networkID)
		var resp protov1.ListPrefixesResponse
		if err := c.do(ctx, http.MethodGet, pathIPAMPrefixes+"?"+q.Encode(), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]PrefixSummary, 0, len(resp.GetPrefixes()))
		for _, p := range resp.GetPrefixes() {
			out = append(out, mapPrefix(p))
		}
		return out, resp.GetTotal(), nil
	})
}

func (c *httpClient) GetPrefix(ctx context.Context, id string) (*PrefixSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetPrefixResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathIPAMPrefix, url.PathEscape(id)), nil, &resp); err != nil {
		return nil, err
	}
	p := resp.GetPrefix()
	if p == nil {
		return nil, errNotFound("prefix")
	}
	summary := mapPrefix(p)
	return &summary, nil
}

func (c *httpClient) GetPrefixUtilization(ctx context.Context, prefixID string) (*PrefixUtilization, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetPrefixUtilizationResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathIPAMPrefixUtil, url.PathEscape(prefixID)), nil, &resp); err != nil {
		return nil, err
	}
	out := mapPrefixUtilization(&resp)
	return &out, nil
}

func (c *httpClient) ListVMTemplates(ctx context.Context) ([]VMTemplateSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]VMTemplateSummary, int32, error) {
		var resp protov1.ListVMTemplatesResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathVMTemplates, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]VMTemplateSummary, 0, len(resp.GetVmTemplates()))
		for _, t := range resp.GetVmTemplates() {
			out = append(out, mapVMTemplate(t))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) ListPreflightChecks(ctx context.Context) ([]PreflightPlanSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]PreflightPlanSummary, int32, error) {
		q := url.Values{}
		q.Set("page", strconv.FormatInt(int64(page), 10))
		q.Set("pageSize", strconv.FormatInt(int64(defaultListPageSize), 10))
		var resp protov1.ListPreflightChecksResponse
		if err := c.do(ctx, http.MethodGet, pathPreflightChecks+"?"+q.Encode(), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]PreflightPlanSummary, 0, len(resp.GetPlans()))
		for _, p := range resp.GetPlans() {
			out = append(out, mapPreflightPlan(p))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) GetProviderOnboardingChecklist(ctx context.Context) (*OnboardingChecklist, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetProviderOnboardingChecklistResponse
	if err := c.do(ctx, http.MethodGet, pathOnboardingCheck, nil, &resp); err != nil {
		return nil, err
	}
	out := mapOnboardingChecklist(&resp)
	return &out, nil
}

func (c *httpClient) GetNodePlacementPolicy(ctx context.Context) (*NodePlacementPolicy, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetNodePlacementPolicyResponse
	if err := c.do(ctx, http.MethodGet, pathNodePlacement, nil, &resp); err != nil {
		return nil, err
	}
	out := mapNodePlacementPolicy(resp.GetPolicy())
	return &out, nil
}

func (c *httpClient) CreateNetwork(ctx context.Context, in CreateNetworkParams) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	req := &protov1.CreateNetworkRequest{
		Name: in.Name, Description: in.Description, DnsServers: in.DNSServers, MacAddressPrefix: in.MacAddressPrefix,
	}
	var resp protov1.SuccessResponse
	if err := c.do(ctx, http.MethodPost, pathIPAMNetworks, req, &resp); err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *httpClient) CreatePrefix(ctx context.Context, in CreatePrefixParams) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	req := &protov1.CreatePrefixRequest{
		NetworkId: in.NetworkID, Cidr: in.CIDR, Gateway: in.Gateway, ReservedIps: in.ReservedIPs,
		AllocationStrategy: allocationStrategyProto(in.AllocationStrategy), Description: in.Description,
		VmAssignmentPrefixLength: in.VMAssignmentPrefixLength,
	}
	var resp protov1.SuccessResponse
	if err := c.do(ctx, http.MethodPost, pathIPAMPrefixes, req, &resp); err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *httpClient) AddReservedIP(ctx context.Context, prefixID, ipAddress string) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	req := &protov1.AddReservedIPRequest{PrefixId: prefixID, IpAddress: ipAddress}
	var resp protov1.SuccessResponse
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf(pathIPAMReservedIP, url.PathEscape(prefixID)), req, &resp); err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *httpClient) RemoveReservedIP(ctx context.Context, prefixID, ipAddress string) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	path := fmt.Sprintf(pathIPAMReservedIPDel, url.PathEscape(prefixID), url.PathEscape(ipAddress))
	var resp protov1.SuccessResponse
	if err := c.do(ctx, http.MethodDelete, path, nil, &resp); err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *httpClient) UpdateNodePlacementPolicy(ctx context.Context, in UpdateNodePlacementPolicyParams) (*NodePlacementPolicy, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	overrides := make([]*protov1.NodePlacementRegionOverride, 0, len(in.RegionOverrides))
	for _, o := range in.RegionOverrides {
		overrides = append(overrides, &protov1.NodePlacementRegionOverride{
			RegionId: o.RegionID, Strategy: nodePlacementStrategyProto(o.Strategy),
		})
	}
	req := &protov1.UpdateNodePlacementPolicyRequest{
		DefaultStrategy: nodePlacementStrategyProto(in.DefaultStrategy), RegionOverrides: overrides,
	}
	var resp protov1.UpdateNodePlacementPolicyResponse
	if err := c.do(ctx, http.MethodPut, pathNodePlacement, req, &resp); err != nil {
		return nil, err
	}
	out := mapNodePlacementPolicy(resp.GetPolicy())
	return &out, nil
}

func (c *httpClient) CreateVMTemplate(ctx context.Context, in CreateVMTemplateParams) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	req := &protov1.CreateVMTemplateRequest{
		Name: in.Name, Distro: distroProto(in.Distro), TemplateId: in.TemplateID, NodeId: in.NodeID,
		CloudInitTemplateId: in.CloudInitTemplateID,
	}
	var resp protov1.SuccessResponse
	if err := c.do(ctx, http.MethodPost, pathVMTemplate, req, &resp); err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}
