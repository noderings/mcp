package backend

import (
	"strings"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
)

func mapPlatform(p *protov1.Platform) PlatformSummary {
	if p == nil {
		return PlatformSummary{}
	}
	return PlatformSummary{
		ID:            p.GetId(),
		Name:          p.GetName(),
		Driver:        p.GetDriver().String(),
		ServiceStatus: p.GetServiceStatus().String(),
		EndpointURL:   p.GetEndpointUrl(),
	}
}

func mapAgent(a *protov1.Agent) AgentSummary {
	if a == nil {
		return AgentSummary{}
	}
	return AgentSummary{
		ID:                  a.GetId(),
		Name:                a.GetName(),
		Status:              a.GetServiceStatus().String(),
		GatewayRegion:       a.GetGatewayRegion().String(),
		PublicIP:            a.GetAgentPublicIp(),
		Provisioned:         a.GetProvisioned(),
		InboundPeeringState: a.GetInboundPeeringState().String(),
		HypervisorDriver:    a.GetHypervisorDriver().String(),
	}
}

func mapDashboardSummary(resp *protov1.GetDashboardSummaryResponse) DashboardSummary {
	out := DashboardSummary{
		ByRegion:      []DashboardRegionBreakdown{},
		PlanBreakdown: []DashboardPlanBreakdown{},
	}
	if resp == nil {
		return out
	}
	out.ActiveVMTotal = resp.GetActiveVmTotal()
	out.ActiveCustomerTotal = resp.GetActiveCustomerTotal()
	out.NodeTotal = resp.GetNodeTotal()
	if t := resp.GetTickets(); t != nil {
		out.Tickets = DashboardSummaryTickets{
			OpenLast7d:                             t.GetOpenLast_7D(),
			EscalatedLast7d:                        t.GetEscalatedLast_7D(),
			SLAFirstResponseBreaches:               t.GetSlaFirstResponseBreaches(),
			TotalInWindow:                          t.GetTotalInWindow(),
			OpenNeedingProviderFirstResponseLast7d: t.GetOpenNeedingProviderFirstResponseLast_7D(),
		}
	}
	for _, r := range resp.GetByRegion() {
		if r == nil {
			continue
		}
		out.ByRegion = append(out.ByRegion, DashboardRegionBreakdown{
			RegionID:            r.GetRegionId(),
			RegionLabel:         r.GetRegionLabel(),
			ActiveVMCount:       r.GetActiveVmCount(),
			ActiveCustomerCount: r.GetActiveCustomerCount(),
			NodeCount:           r.GetNodeCount(),
		})
	}
	for _, p := range resp.GetPlanBreakdown() {
		if p == nil {
			continue
		}
		out.PlanBreakdown = append(out.PlanBreakdown, DashboardPlanBreakdown{
			PlanID:                  p.GetPlanId(),
			Name:                    p.GetName(),
			Code:                    p.GetCode(),
			ActiveSubscriptionCount: p.GetActiveSubscriptionCount(),
		})
	}
	return out
}

func mapProviderVM(row *protov1.DashboardVirtualMachineRow) ProviderVMSummary {
	if row == nil {
		return ProviderVMSummary{}
	}
	return ProviderVMSummary{
		ID:                   row.GetId(),
		Hostname:             row.GetHostname(),
		CPU:                  row.GetCpu(),
		MemoryMB:             row.GetMemoryMb(),
		StorageMB:            row.GetStorageMb(),
		Distro:               row.GetDistro().String(),
		ClientOrganizationID: row.GetClientOrganizationId(),
		ClientContactEmail:   row.GetClientContactEmail(),
		IPv4:                 row.GetIpv4Address(),
		IPv6:                 row.GetIpv6Address(),
		ComplianceHeld:       row.GetComplianceHeld(),
	}
}

func mapProviderCustomer(row *protov1.ProviderCustomerRow) ProviderCustomerSummary {
	if row == nil {
		return ProviderCustomerSummary{}
	}
	return ProviderCustomerSummary{
		OrganizationID:   row.GetOrganizationId(),
		OrganizationName: row.GetOrganizationName(),
		Email:            row.GetEmail(),
		FirstName:        row.GetFirstName(),
		LastName:         row.GetLastName(),
		VMActivityStatus: row.GetVmActivityStatus().String(),
		PurchasesBlocked: row.GetPurchasesBlocked(),
	}
}

func mapNetwork(n *protov1.Network) NetworkSummary {
	if n == nil {
		return NetworkSummary{}
	}
	dns := append([]string(nil), n.GetDnsServers()...)
	if dns == nil {
		dns = []string{}
	}
	return NetworkSummary{
		ID:               n.GetId(),
		Name:             n.GetName(),
		DNSServers:       dns,
		MacAddressPrefix: n.GetMacAddressPrefix(),
	}
}

func mapPrefix(p *protov1.Prefix) PrefixSummary {
	if p == nil {
		return PrefixSummary{}
	}
	reserved := append([]string(nil), p.GetReservedIps()...)
	if reserved == nil {
		reserved = []string{}
	}
	return PrefixSummary{
		ID:                       p.GetId(),
		CIDR:                     p.GetCidr(),
		Gateway:                  p.GetGateway(),
		NetworkID:                p.GetNetworkId(),
		AllocationStrategy:       p.GetAllocationStrategy().String(),
		ReservedCount:            len(reserved),
		ReservedIPs:              reserved,
		Description:              p.GetDescription(),
		VMAssignmentPrefixLength: p.GetVmAssignmentPrefixLength(),
	}
}

func mapPrefixUtilization(resp *protov1.GetPrefixUtilizationResponse) PrefixUtilization {
	if resp == nil {
		return PrefixUtilization{}
	}
	return PrefixUtilization{
		TotalIPs:            resp.GetTotalIps(),
		AllocatedCount:      resp.GetAllocatedCount(),
		ReservedCount:       resp.GetReservedCount(),
		AvailableCount:      resp.GetAvailableCount(),
		UtilizationPercent:  resp.GetUtilizationPercent(),
		CapacityUnitLabel:   resp.GetCapacityUnitLabel(),
		CapacityIsOpenEnded: resp.GetCapacityIsOpenEnded(),
	}
}

func mapVMTemplate(t *protov1.VMTemplate) VMTemplateSummary {
	if t == nil {
		return VMTemplateSummary{}
	}
	return VMTemplateSummary{
		ID:         t.GetId(),
		Name:       t.GetName(),
		Distro:     t.GetDistro().String(),
		TemplateID: t.GetTemplateId(),
		NodeID:     t.GetNodeId(),
	}
}

func mapPreflightPlan(p *protov1.PlanPreflightView) PreflightPlanSummary {
	if p == nil {
		return PreflightPlanSummary{}
	}
	return PreflightPlanSummary{
		PlanID:           p.GetPlanId(),
		PlanCode:         p.GetPlanCode(),
		PlanName:         p.GetPlanName(),
		MarketplaceReady: p.GetMarketplaceReady(),
		SummaryNote:      p.GetSummaryNote(),
	}
}

func mapOnboardingChecklist(resp *protov1.GetProviderOnboardingChecklistResponse) OnboardingChecklist {
	out := OnboardingChecklist{Steps: []OnboardingStepSummary{}}
	if resp == nil {
		return out
	}
	out.Onboarded = resp.GetOnboarded()
	out.NextStep = resp.GetNextStep().String()
	out.ProgressMessage = resp.GetProgressMessage()
	out.CompletedCount = resp.GetCompletedCount()
	out.TotalCount = resp.GetTotalCount()
	for _, step := range resp.GetSteps() {
		if step == nil {
			continue
		}
		out.Steps = append(out.Steps, OnboardingStepSummary{
			Code:       step.GetCode().String(),
			Title:      step.GetTitle(),
			Completed:  step.GetCompleted(),
			ActionPath: step.GetActionPath(),
			Hint:       step.GetHint(),
		})
	}
	return out
}

func mapNodePlacementPolicy(p *protov1.NodePlacementPolicy) NodePlacementPolicy {
	out := NodePlacementPolicy{RegionOverrides: []NodePlacementRegionOverride{}}
	if p == nil {
		return out
	}
	out.DefaultStrategy = p.GetDefaultStrategy().String()
	for _, o := range p.GetRegionOverrides() {
		if o == nil {
			continue
		}
		out.RegionOverrides = append(out.RegionOverrides, NodePlacementRegionOverride{
			RegionID: o.GetRegionId(),
			Strategy: o.GetStrategy().String(),
		})
	}
	return out
}

func CanonicalAllocationStrategy(name string) (string, bool) {
	n := strings.ToUpper(strings.TrimSpace(name))
	v, ok := protov1.AllocationStrategy_value[n]
	if !ok || protov1.AllocationStrategy(v) == protov1.AllocationStrategy_ALLOCATION_STRATEGY_UNSPECIFIED {
		return "", false
	}
	return n, true
}

func CanonicalNodePlacementStrategy(name string) (string, bool) {
	n := strings.ToUpper(strings.TrimSpace(name))
	v, ok := protov1.NodePlacementStrategy_value[n]
	if !ok || protov1.NodePlacementStrategy(v) == protov1.NodePlacementStrategy_NODE_PLACEMENT_STRATEGY_UNSPECIFIED {
		return "", false
	}
	return n, true
}

func allocationStrategyProto(name string) protov1.AllocationStrategy {
	if name == "" {
		return protov1.AllocationStrategy_ALLOCATION_STRATEGY_UNSPECIFIED
	}
	return protov1.AllocationStrategy(protov1.AllocationStrategy_value[name])
}

func nodePlacementStrategyProto(name string) protov1.NodePlacementStrategy {
	return protov1.NodePlacementStrategy(protov1.NodePlacementStrategy_value[name])
}

func distroProto(name string) protov1.Distro {
	return protov1.Distro(protov1.Distro_value[name])
}
