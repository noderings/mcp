package service

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"unicode/utf8"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func (s *Service) GetPlatform(ctx context.Context, id string) (*backend.PlatformSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	if err := s.requirePlatform(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.GetPlatform(s.withTimeout(ctx), strings.TrimSpace(id))
	return out, mapErr(err)
}

func (s *Service) GetRegion(ctx context.Context, id string) (*backend.RegionSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	if err := s.requireRegion(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.GetRegion(s.withTimeout(ctx), strings.TrimSpace(id))
	return out, mapErr(err)
}

func (s *Service) ListAgents(ctx context.Context) ([]backend.AgentSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListAgents(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) GetAgent(ctx context.Context, id string) (*backend.AgentSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	if err := s.requireAgent(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.GetAgent(s.withTimeout(ctx), strings.TrimSpace(id))
	return out, mapErr(err)
}

func (s *Service) GetDashboardSummary(ctx context.Context) (*backend.DashboardSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.GetDashboardSummary(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) ListProviderVirtualMachines(ctx context.Context, in backend.ListProviderVMsParams) ([]backend.ProviderVMSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if in.NodeID != "" {
		if err := validateUUID("node_id", in.NodeID); err != nil {
			return nil, err
		}
	}
	if in.RegionID != "" {
		if err := validateUUID("region_id", in.RegionID); err != nil {
			return nil, err
		}
	}
	if in.PlatformID != "" {
		if err := validateUUID("platform_id", in.PlatformID); err != nil {
			return nil, err
		}
	}
	email := strings.TrimSpace(in.CustomerEmailContains)
	if utf8.RuneCountInString(email) > 320 {
		return nil, toolerr.New(toolerr.CodeInvalid, "customer_email must be at most 320 characters", "")
	}
	out, err := s.client.ListProviderVirtualMachines(s.withTimeout(ctx), backend.ListProviderVMsParams{
		NodeID: strings.TrimSpace(in.NodeID), RegionID: strings.TrimSpace(in.RegionID),
		PlatformID: strings.TrimSpace(in.PlatformID), CustomerEmailContains: email,
	})
	return out, mapErr(err)
}

func (s *Service) ListProviderCustomers(ctx context.Context) ([]backend.ProviderCustomerSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListProviderCustomers(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) GetProviderCustomer(ctx context.Context, clientOrganizationID string) (*backend.ProviderCustomerSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("client_organization_id", clientOrganizationID); err != nil {
		return nil, err
	}
	if err := s.requireProviderCustomer(ctx, clientOrganizationID); err != nil {
		return nil, err
	}
	out, err := s.client.GetProviderCustomer(s.withTimeout(ctx), strings.TrimSpace(clientOrganizationID))
	return out, mapErr(err)
}

func (s *Service) ListNetworks(ctx context.Context) ([]backend.NetworkSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListNetworks(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) ListPrefixes(ctx context.Context, networkID string) ([]backend.PrefixSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	networkID = strings.TrimSpace(networkID)
	if networkID == "" {
		return nil, toolerr.New(
			toolerr.CodeInvalid,
			"network_id is required",
			"call list_networks, then call list_prefixes with one of those network ids",
		)
	}
	if err := validateUUID("network_id", networkID); err != nil {
		return nil, err
	}
	if err := s.requireNetwork(ctx, networkID); err != nil {
		return nil, err
	}
	out, err := s.client.ListPrefixes(s.withTimeout(ctx), networkID)
	return out, mapErr(err)
}

func (s *Service) GetPrefixUtilization(ctx context.Context, prefixID string) (*backend.PrefixUtilization, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("prefix_id", prefixID); err != nil {
		return nil, err
	}
	if err := s.requirePrefix(ctx, prefixID); err != nil {
		return nil, err
	}
	out, err := s.client.GetPrefixUtilization(s.withTimeout(ctx), strings.TrimSpace(prefixID))
	return out, mapErr(err)
}

func (s *Service) ListVMTemplates(ctx context.Context) ([]backend.VMTemplateSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListVMTemplates(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) ListPreflightChecks(ctx context.Context) ([]backend.PreflightPlanSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListPreflightChecks(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) ListTemplatePlans(ctx context.Context, code string) ([]backend.TemplatePlanSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListTemplatePlans(s.withTimeout(ctx))
	if err != nil {
		return nil, mapErr(err)
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return out, nil
	}
	filtered := make([]backend.TemplatePlanSummary, 0)
	for _, plan := range out {
		if strings.EqualFold(strings.TrimSpace(plan.Code), code) {
			filtered = append(filtered, plan)
		}
	}
	return filtered, nil
}

func (s *Service) GetProviderOnboardingChecklist(ctx context.Context) (*backend.OnboardingChecklist, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.GetProviderOnboardingChecklist(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) GetNodePlacementPolicy(ctx context.Context) (*backend.NodePlacementPolicy, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.GetNodePlacementPolicy(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) requirePlatform(ctx context.Context, id string) error {
	items, err := s.client.ListPlatforms(s.withTimeout(ctx))
	if err != nil {
		return mapPrecheckErr(err, "PlatformService.ListPlatforms")
	}
	if !listed(items, id, func(p backend.PlatformSummary) string { return p.ID }) {
		return toolerr.New(toolerr.CodeNotFound, "platform not found", "use list_platforms to find platform UUIDs")
	}
	return nil
}

func (s *Service) requireRegion(ctx context.Context, id string) error {
	items, err := s.client.ListRegions(s.withTimeout(ctx))
	if err != nil {
		return mapPrecheckErr(err, "RegionService.ListRegions")
	}
	if !listed(items, id, func(r backend.RegionSummary) string { return r.ID }) {
		return toolerr.New(toolerr.CodeNotFound, "region not found", "use list_regions to find region UUIDs")
	}
	return nil
}

func (s *Service) requireAgent(ctx context.Context, id string) error {
	items, err := s.client.ListAgents(s.withTimeout(ctx))
	if err != nil {
		return mapPrecheckErr(err, "AgentService.ListAgents")
	}
	if !listed(items, id, func(a backend.AgentSummary) string { return a.ID }) {
		return toolerr.New(toolerr.CodeNotFound, "agent not found", "use list_agents to find agent UUIDs")
	}
	return nil
}

func (s *Service) requireProviderCustomer(ctx context.Context, id string) error {
	items, err := s.client.ListProviderCustomers(s.withTimeout(ctx))
	if err != nil {
		return mapPrecheckErr(err, "ProviderCustomerService.ListProviderCustomers")
	}
	if !listed(items, id, func(c backend.ProviderCustomerSummary) string { return c.OrganizationID }) {
		return toolerr.New(toolerr.CodeNotFound, "provider customer not found", "use list_provider_customers to find organization UUIDs")
	}
	return nil
}

func (s *Service) requireNetwork(ctx context.Context, id string) error {
	items, err := s.client.ListNetworks(s.withTimeout(ctx))
	if err != nil {
		return mapPrecheckErr(err, "IPAMService.ListNetworks")
	}
	if !listed(items, id, func(n backend.NetworkSummary) string { return n.ID }) {
		return toolerr.New(toolerr.CodeNotFound, "network not found", "use list_networks to find network UUIDs")
	}
	return nil
}

func (s *Service) requirePrefix(ctx context.Context, id string) error {
	_, err := s.client.GetPrefix(s.withTimeout(ctx), id)
	if err != nil {
		return mapPrecheckErr(err, "IPAMService.GetPrefix")
	}
	return nil
}

func parsePrefixCIDR(cidr string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(strings.TrimSpace(cidr))
	if err != nil {
		return netip.Prefix{}, toolerr.New(toolerr.CodeInvalid, "cidr is invalid", "use CIDR notation, for example 10.0.0.0/24")
	}
	return p.Masked(), nil
}

func addressInPrefix(prefix netip.Prefix, addr, field string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("%s is required", field), "")
	}
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("%s is not a valid IP address", field), "")
	}
	if !prefix.Contains(ip) {
		return toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("%s must be inside the prefix CIDR", field), "")
	}
	return nil
}

func validateDNSServers(servers []string) ([]string, error) {
	out := make([]string, 0, len(servers))
	seen := map[string]struct{}{}
	for _, raw := range servers {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if net.ParseIP(s) == nil {
			return nil, toolerr.New(toolerr.CodeInvalid, "dns_servers must contain IP addresses", "example: 8.8.8.8")
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out, nil
}

func validateMacPrefix(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return "", toolerr.New(toolerr.CodeInvalid, "mac_address_prefix must be XX:XX:XX", "")
	}
	for _, p := range parts {
		if len(p) != 2 {
			return "", toolerr.New(toolerr.CodeInvalid, "mac_address_prefix must be XX:XX:XX", "")
		}
		for _, c := range p {
			switch {
			case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
			default:
				return "", toolerr.New(toolerr.CodeInvalid, "mac_address_prefix must be hexadecimal", "")
			}
		}
	}
	return strings.ToUpper(s), nil
}
