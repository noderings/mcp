package service

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"unicode/utf8"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func (s *Service) CreateNetwork(ctx context.Context, in backend.CreateNetworkParams) (*backend.WriteResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	if name != "" && (utf8.RuneCountInString(name) > 255) {
		return nil, toolerr.New(toolerr.CodeInvalid, "name must be at most 255 characters", "")
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > 500 {
		return nil, toolerr.New(toolerr.CodeInvalid, "description must be at most 500 characters", "")
	}
	dns, err := validateDNSServers(in.DNSServers)
	if err != nil {
		return nil, err
	}
	mac, err := validateMacPrefix(in.MacAddressPrefix)
	if err != nil {
		return nil, err
	}
	out, err := s.client.CreateNetwork(s.withTimeout(ctx), backend.CreateNetworkParams{
		Name: name, Description: desc, DNSServers: dns, MacAddressPrefix: mac,
	})
	if err != nil {
		return nil, toolerr.MapKeepingInvalidMessage(err)
	}
	return out, nil
}

func (s *Service) CreatePrefix(ctx context.Context, in backend.CreatePrefixParams) (*backend.WriteResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	prefix, err := parsePrefixCIDR(in.CIDR)
	if err != nil {
		return nil, err
	}
	networkID := strings.TrimSpace(in.NetworkID)
	if err := validateUUID("network_id", networkID); err != nil {
		return nil, err
	}
	if err := s.requireNetwork(ctx, networkID); err != nil {
		return nil, err
	}
	gateway := strings.TrimSpace(in.Gateway)
	if gateway != "" {
		if err := addressInPrefix(prefix, gateway, "gateway"); err != nil {
			return nil, err
		}
	}
	reserved := make([]string, 0, len(in.ReservedIPs))
	seen := map[string]struct{}{}
	for _, raw := range in.ReservedIPs {
		ip := strings.TrimSpace(raw)
		if ip == "" {
			continue
		}
		if err := addressInPrefix(prefix, ip, "reserved_ips"); err != nil {
			return nil, err
		}
		if _, ok := seen[ip]; ok {
			continue
		}
		seen[ip] = struct{}{}
		reserved = append(reserved, ip)
	}
	strategy := ""
	if strings.TrimSpace(in.AllocationStrategy) != "" {
		canonical, ok := backend.CanonicalAllocationStrategy(in.AllocationStrategy)
		if !ok {
			return nil, toolerr.New(toolerr.CodeInvalid, "allocation_strategy is invalid",
				"use ALLOCATION_STRATEGY_SEQUENTIAL, ALLOCATION_STRATEGY_RANDOM, ALLOCATION_STRATEGY_FIRST_AVAILABLE, or ALLOCATION_STRATEGY_LAST_AVAILABLE")
		}
		strategy = canonical
	}
	if prefix.Addr().Is6() {
		assignment := int(in.VMAssignmentPrefixLength)
		if assignment <= prefix.Bits() || assignment > 128 {
			return nil, toolerr.New(toolerr.CodeInvalid,
				"vm_assignment_prefix_length must be greater than the prefix length and at most 128",
				"for a /48, 64 is valid")
		}
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > 500 {
		return nil, toolerr.New(toolerr.CodeInvalid, "description must be at most 500 characters", "")
	}
	out, err := s.client.CreatePrefix(s.withTimeout(ctx), backend.CreatePrefixParams{
		NetworkID: networkID, CIDR: prefix.String(), Gateway: gateway, ReservedIPs: reserved,
		AllocationStrategy: strategy, Description: desc, VMAssignmentPrefixLength: in.VMAssignmentPrefixLength,
	})
	if err != nil {
		return nil, toolerr.MapKeepingInvalidMessage(err)
	}
	return out, nil
}

func (s *Service) AddReservedIP(ctx context.Context, prefixID, ipAddress string) (*backend.WriteResult, error) {
	prefix, cidr, err := s.prefixForReservation(ctx, prefixID)
	if err != nil {
		return nil, err
	}
	if err := addressInPrefix(cidr, ipAddress, "ip_address"); err != nil {
		return nil, err
	}
	out, err := s.client.AddReservedIP(s.withTimeout(ctx), prefix.ID, strings.TrimSpace(ipAddress))
	if err != nil {
		return nil, toolerr.MapKeepingInvalidMessage(err)
	}
	return out, nil
}

func (s *Service) RemoveReservedIP(ctx context.Context, prefixID, ipAddress string) (*backend.WriteResult, error) {
	prefix, cidr, err := s.prefixForReservation(ctx, prefixID)
	if err != nil {
		return nil, err
	}
	if err := addressInPrefix(cidr, ipAddress, "ip_address"); err != nil {
		return nil, err
	}
	out, err := s.client.RemoveReservedIP(s.withTimeout(ctx), prefix.ID, strings.TrimSpace(ipAddress))
	if err != nil {
		return nil, toolerr.MapKeepingInvalidMessage(err)
	}
	return out, nil
}

func (s *Service) prefixForReservation(ctx context.Context, prefixID string) (*backend.PrefixSummary, netip.Prefix, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, netip.Prefix{}, err
	}
	if err := validateUUID("prefix_id", prefixID); err != nil {
		return nil, netip.Prefix{}, err
	}
	prefix, err := s.client.GetPrefix(s.withTimeout(ctx), strings.TrimSpace(prefixID))
	if err != nil {
		return nil, netip.Prefix{}, mapPrecheckErr(err, "IPAMService.GetPrefix")
	}
	cidr, err := parsePrefixCIDR(prefix.CIDR)
	if err != nil {
		return nil, netip.Prefix{}, toolerr.New(toolerr.CodeInternal, "stored prefix CIDR is invalid", "")
	}
	return prefix, cidr, nil
}

func (s *Service) UpdateNodePlacementPolicy(ctx context.Context, in backend.UpdateNodePlacementPolicyParams) (*backend.NodePlacementPolicy, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	strategy, ok := backend.CanonicalNodePlacementStrategy(in.DefaultStrategy)
	if !ok {
		return nil, toolerr.New(toolerr.CodeInvalid, "default_strategy is invalid",
			"use NODE_PLACEMENT_STRATEGY_FIRST_STABLE, NODE_PLACEMENT_STRATEGY_ROUND_ROBIN, NODE_PLACEMENT_STRATEGY_LEAST_ASSIGNED_VMS, or NODE_PLACEMENT_STRATEGY_RANDOM")
	}
	overrides := make([]backend.NodePlacementRegionOverride, 0, len(in.RegionOverrides))
	seen := map[string]struct{}{}
	for _, o := range in.RegionOverrides {
		if err := validateUUID("region_id", o.RegionID); err != nil {
			return nil, err
		}
		if err := s.requireRegion(ctx, o.RegionID); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(o.RegionID)
		if _, dup := seen[id]; dup {
			return nil, toolerr.New(toolerr.CodeInvalid, "region_id is duplicated", "include each region once")
		}
		seen[id] = struct{}{}
		ov, ok := backend.CanonicalNodePlacementStrategy(o.Strategy)
		if !ok {
			return nil, toolerr.New(toolerr.CodeInvalid, "region override strategy is invalid", "")
		}
		overrides = append(overrides, backend.NodePlacementRegionOverride{RegionID: id, Strategy: ov})
	}
	out, err := s.client.UpdateNodePlacementPolicy(s.withTimeout(ctx), backend.UpdateNodePlacementPolicyParams{
		DefaultStrategy: strategy, RegionOverrides: overrides,
	})
	if err != nil {
		return nil, toolerr.MapKeepingInvalidMessage(err)
	}
	return out, nil
}

func (s *Service) CreateVMTemplate(ctx context.Context, in backend.CreateVMTemplateParams) (*backend.WriteResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(in.Name)
	n := utf8.RuneCountInString(name)
	if n < 3 || n > 255 {
		return nil, toolerr.New(toolerr.CodeInvalid, "name must be between 3 and 255 characters", "")
	}
	distro, ok := backend.CanonicalDistro(in.Distro)
	if !ok {
		return nil, toolerr.New(toolerr.CodeInvalid, "distro is invalid", "use a distro value from list_distros, for example DISTRO_UBUNTU_24_04")
	}
	if in.TemplateID < 100 || in.TemplateID > 999999999 {
		return nil, toolerr.New(toolerr.CodeInvalid, "template_id must be between 100 and 999999999", "Proxmox template ids start at 100")
	}
	if err := validateUUID("node_id", in.NodeID); err != nil {
		return nil, err
	}
	if err := validateUUID("cloud_init_template_id", in.CloudInitTemplateID); err != nil {
		return nil, err
	}
	if err := s.requireNode(ctx, in.NodeID); err != nil {
		return nil, err
	}
	out, err := s.client.CreateVMTemplate(s.withTimeout(ctx), backend.CreateVMTemplateParams{
		Name: name, Distro: distro, TemplateID: in.TemplateID, NodeID: strings.TrimSpace(in.NodeID),
		CloudInitTemplateID: strings.TrimSpace(in.CloudInitTemplateID),
	})
	if err != nil {
		return nil, toolerr.MapKeepingInvalidMessage(err)
	}
	return out, nil
}

const maxCreatePlanNodes = 32

func (s *Service) CreatePlan(ctx context.Context, in backend.CreatePlanParams) (*backend.WriteResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	currency, err := normalizePlanCurrency(in.Currency)
	if err != nil {
		return nil, err
	}
	if err := validateUUID("plan_id", in.TemplatePlanID); err != nil {
		return nil, err
	}
	tpl, err := s.requireTemplatePlan(ctx, in.TemplatePlanID)
	if err != nil {
		return nil, err
	}
	templateCurrency := strings.ToUpper(strings.TrimSpace(tpl.Currency))
	if templateCurrency != "" && currency != templateCurrency {
		return nil, toolerr.New(toolerr.CodeInvalid,
			"currency must match the template currency",
			"this template uses "+templateCurrency)
	}
	if err := validateUUID("region_id", in.RegionID); err != nil {
		return nil, err
	}
	if err := s.requireRegion(ctx, in.RegionID); err != nil {
		return nil, err
	}
	nodeIDs, err := normalizePlanNodeIDs(in.NodeIDs)
	if err != nil {
		return nil, err
	}
	nodes, err := s.client.ListNodes(s.withTimeout(ctx))
	if err != nil {
		return nil, mapPrecheckErr(err, "NodeService.ListNodes")
	}
	for _, id := range nodeIDs {
		if !listed(nodes, id, func(n backend.NodeSummary) string { return n.ID }) {
			return nil, toolerr.New(toolerr.CodeNotFound, "node not found", "use list_nodes to find node UUIDs")
		}
	}
	out, err := s.client.CreatePlan(s.withTimeout(ctx), backend.CreatePlanParams{
		TemplatePlanID: strings.TrimSpace(in.TemplatePlanID),
		RegionID:       strings.TrimSpace(in.RegionID),
		NodeIDs:        nodeIDs,
		Currency:       currency,
	})
	if err != nil {
		return nil, toolerr.MapKeepingInvalidMessage(err)
	}
	return out, nil
}

func (s *Service) requireTemplatePlan(ctx context.Context, id string) (backend.TemplatePlanSummary, error) {
	items, err := s.client.ListTemplatePlans(s.withTimeout(ctx))
	if err != nil {
		return backend.TemplatePlanSummary{}, mapPrecheckErr(err, "PlanService.ListPlans")
	}
	id = strings.TrimSpace(id)
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	return backend.TemplatePlanSummary{}, toolerr.New(toolerr.CodeNotFound, "template plan not found", "use list_template_plans to find template plan UUIDs")
}

func normalizePlanNodeIDs(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := map[string]struct{}{}
	for _, item := range raw {
		id := strings.TrimSpace(item)
		if id == "" {
			continue
		}
		if err := validateUUID("node_id", id); err != nil {
			return nil, err
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if len(out) > maxCreatePlanNodes {
			return nil, toolerr.New(toolerr.CodeInvalid,
				fmt.Sprintf("node_ids must contain at most %d nodes", maxCreatePlanNodes),
				"pass node UUIDs from list_nodes")
		}
	}
	if len(out) == 0 {
		return nil, toolerr.New(toolerr.CodeInvalid, "node_ids is required", "pass at least one node UUID from list_nodes")
	}
	return out, nil
}

func normalizePlanCurrency(raw string) (string, error) {
	currency := strings.ToUpper(strings.TrimSpace(raw))
	if len(currency) != 3 {
		return "", toolerr.New(toolerr.CodeInvalid, "currency must be a 3-letter ISO code", "for example EUR")
	}
	for _, c := range currency {
		if c < 'A' || c > 'Z' {
			return "", toolerr.New(toolerr.CodeInvalid, "currency must be a 3-letter ISO code", "for example EUR")
		}
	}
	return currency, nil
}
