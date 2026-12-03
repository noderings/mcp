package backend

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Fake is an in-memory Client for unit tests.
type Fake struct {
	mu                        sync.Mutex
	Identity                  *Identity
	Orgs                      []OrganizationSummary
	VMs                       []VMSummary
	Plans                     []PlanSummary
	TemplatePlans             []TemplatePlanSummary
	LastCreatePlan            *CreatePlanParams
	Regions                   []RegionSummary
	Offerings                 []MarketplaceOfferingSummary
	MarketplacePlans          []MarketplacePlanSummary
	Distros                   []DistroSummary
	SSHKeys                   []SSHKeySummary
	Zones                     []DNSZoneSummary
	Firewalls                 []FirewallRuleSetSummary
	Tickets                   []TicketSummary
	Nodes                     []NodeSummary
	Platforms                 []PlatformSummary
	Agents                    []AgentSummary
	Dashboard                 *DashboardSummary
	ProviderVMs               []ProviderVMSummary
	ProviderCustomers         []ProviderCustomerSummary
	Networks                  []NetworkSummary
	Prefixes                  []PrefixSummary
	VMTemplates               []VMTemplateSummary
	PreflightPlans            []PreflightPlanSummary
	Onboarding                *OnboardingChecklist
	NodePlacement             *NodePlacementPolicy
	LastCreateVM              *CreateVirtualMachineParams
	LastCreateDNSZone         string
	DNSRecords                []DNSRecordSummary
	GeoRecords                []DNSGeoRecord
	GeoLocations              []DNSGeoLocation
	LastUpsertDNSGeoRecord    *UpsertDNSGeoRecordParams
	UpsertDNSGeoRecordCalls   int
	DeleteDNSGeoRecordCalls   int
	GetOrganizationCalls      int
	GetVirtualMachineCalls    int
	GetFirewallRuleSetCalls   int
	GetDNSZoneCalls           int
	GetTicketCalls            int
	GetNodeCalls              int
	CreateVirtualMachineCalls int
	UpdatePowerCalls          int
	DeleteVirtualMachineCalls int
	LastDeleteVMID            string
	CreateSnapshotCalls       int
	CreateDNSZoneCalls        int
	CreateDNSRecordCalls      int
	DomainResults             []DomainSearchResult
	SearchDomainsQueries      []string
	TLDPrices                 []TLDPrice
	Domains                   []RegisteredDomain
	DomainEvents              []DomainEvent
	DomainContacts            []DomainContact
	DomainOrders              map[string]*DomainOrder
	domainOrderKeys           map[string]string
	LastCreateDomainOrder     *CreateDomainOrderParams
	CreateDomainOrderCalls    int
	PriceDomainOrderCalls     int
	LastRenewDomain           *RenewDomainParams
	RenewDomainCalls          int
	LastSetDomainDNSSEC       *SetDomainDNSSECParams
	DomainWriteCalls          int
	PriceErr                  error
	Err                       error
	HealthErr                 error
}

func (f *Fake) fail() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Err
}

func (f *Fake) GetIdentity(ctx context.Context) (*Identity, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	if f.Identity == nil {
		return &Identity{UserID: "sa-1", IsService: true}, nil
	}
	return f.Identity, nil
}

func (f *Fake) ListOrganizations(ctx context.Context) ([]OrganizationSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Orgs, nil
}

func (f *Fake) GetOrganization(ctx context.Context, id string) (*OrganizationSummary, error) {
	f.mu.Lock()
	f.GetOrganizationCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, o := range f.Orgs {
		if o.ID == id {
			return &o, nil
		}
	}
	return nil, errNotFound("organization")
}

func (f *Fake) ListVirtualMachines(ctx context.Context) ([]VMSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.VMs, nil
}

func (f *Fake) GetVirtualMachine(ctx context.Context, id string) (*VMSummary, error) {
	f.mu.Lock()
	f.GetVirtualMachineCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, v := range f.VMs {
		if v.ID == id {
			return &v, nil
		}
	}
	return nil, errNotFound("virtual_machine")
}

func (f *Fake) ListSnapshots(ctx context.Context, vmID string) ([]SnapshotSummary, error) {
	return nil, f.fail()
}
func (f *Fake) ListBackups(ctx context.Context, vmID string) ([]BackupSummary, error) {
	return nil, f.fail()
}
func (f *Fake) ListFirewallRuleSets(ctx context.Context) ([]FirewallRuleSetSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Firewalls, nil
}
func (f *Fake) GetFirewallRuleSet(ctx context.Context, id string) (*FirewallRuleSetSummary, error) {
	f.mu.Lock()
	f.GetFirewallRuleSetCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, r := range f.Firewalls {
		if r.ID == id {
			return &r, nil
		}
	}
	return nil, errNotFound("firewall_ruleset")
}
func (f *Fake) ListDNSZones(ctx context.Context) ([]DNSZoneSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Zones, nil
}
func (f *Fake) GetDNSZone(ctx context.Context, id string) (*DNSZoneSummary, error) {
	f.mu.Lock()
	f.GetDNSZoneCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, z := range f.Zones {
		if z.ID == id {
			return &z, nil
		}
	}
	return nil, errNotFound("dns_zone")
}
func (f *Fake) ListDNSRecords(ctx context.Context, zoneID string) ([]DNSRecordSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = zoneID
	out := make([]DNSRecordSummary, len(f.DNSRecords))
	copy(out, f.DNSRecords)
	return out, nil
}
func (f *Fake) ListTickets(ctx context.Context) ([]TicketSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Tickets, nil
}
func (f *Fake) GetTicket(ctx context.Context, id string) (*TicketSummary, error) {
	f.mu.Lock()
	f.GetTicketCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, t := range f.Tickets {
		if t.ID == id {
			return &t, nil
		}
	}
	return nil, errNotFound("ticket")
}
func (f *Fake) ListPlans(ctx context.Context) ([]PlanSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Plans, nil
}
func (f *Fake) ListTemplatePlans(ctx context.Context) ([]TemplatePlanSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.TemplatePlans, nil
}
func (f *Fake) CreatePlan(ctx context.Context, in CreatePlanParams) (*WriteResult, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	copied := in
	copied.NodeIDs = append([]string(nil), in.NodeIDs...)
	f.LastCreatePlan = &copied
	return &WriteResult{Success: true}, nil
}
func (f *Fake) ListMarketplaceOfferings(ctx context.Context, query string) ([]MarketplaceOfferingSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Offerings, nil
}
func (f *Fake) GetMarketplacePlan(ctx context.Context, planID string) (*MarketplacePlanSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, p := range f.MarketplacePlans {
		if p.ID == planID {
			return &p, nil
		}
	}
	return nil, errNotFound("marketplace_plan")
}
func (f *Fake) ListDistros(ctx context.Context) ([]DistroSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Distros, nil
}
func (f *Fake) ListSSHKeys(ctx context.Context) ([]SSHKeySummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.SSHKeys, nil
}
func (f *Fake) ListNodes(ctx context.Context) ([]NodeSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Nodes, nil
}
func (f *Fake) GetNode(ctx context.Context, id string) (*NodeSummary, error) {
	f.mu.Lock()
	f.GetNodeCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, n := range f.Nodes {
		if n.ID == id {
			return &n, nil
		}
	}
	return nil, errNotFound("node")
}
func (f *Fake) ListPlatforms(ctx context.Context) ([]PlatformSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Platforms, nil
}
func (f *Fake) GetPlatform(ctx context.Context, id string) (*PlatformSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, p := range f.Platforms {
		if p.ID == id {
			return &p, nil
		}
	}
	return nil, errNotFound("platform")
}
func (f *Fake) ListRegions(ctx context.Context) ([]RegionSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Regions, nil
}
func (f *Fake) GetRegion(ctx context.Context, id string) (*RegionSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, r := range f.Regions {
		if r.ID == id {
			return &r, nil
		}
	}
	return nil, errNotFound("region")
}

func (f *Fake) CreateVirtualMachine(ctx context.Context, in CreateVirtualMachineParams) (*WriteResult, error) {
	f.mu.Lock()
	f.CreateVirtualMachineCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := in
	if in.SSHKeyIDs != nil {
		cp.SSHKeyIDs = append([]string(nil), in.SSHKeyIDs...)
	}
	f.LastCreateVM = &cp
	f.VMs = append(f.VMs, VMSummary{
		ID: in.IdempotencyKey, Name: in.Hostname, Status: "PENDING",
		Capabilities: []string{CapabilityGuestFirewall, CapabilitySnapshots, CapabilityOnDemandBackup},
	})
	return &WriteResult{Success: true}, nil
}

func (f *Fake) UpdateVirtualMachinePower(ctx context.Context, id, action string) (*VMSummary, error) {
	f.mu.Lock()
	f.UpdatePowerCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, v := range f.VMs {
		if v.ID == id {
			f.VMs[i].Status = action
			out := f.VMs[i]
			return &out, nil
		}
	}
	return nil, errNotFound("virtual_machine")
}

func (f *Fake) DeleteVirtualMachine(ctx context.Context, id string) (*WriteResult, error) {
	f.mu.Lock()
	f.DeleteVirtualMachineCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, v := range f.VMs {
		if v.ID == id {
			f.VMs = append(f.VMs[:i], f.VMs[i+1:]...)
			f.LastDeleteVMID = id
			return &WriteResult{Success: true}, nil
		}
	}
	return nil, errNotFound("virtual_machine")
}

func (f *Fake) CreateSnapshot(ctx context.Context, vmID, description string) (*WriteResult, error) {
	f.mu.Lock()
	f.CreateSnapshotCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	_ = vmID
	_ = description
	return &WriteResult{Success: true}, nil
}

func (f *Fake) CreateDNSZone(ctx context.Context, name string) (*DNSZoneSummary, error) {
	f.mu.Lock()
	f.CreateDNSZoneCalls++
	f.LastCreateDNSZone = name
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, z := range f.Zones {
		if z.Name == name {
			return nil, status.Error(codes.AlreadyExists, "Domain already hosted.")
		}
	}
	zone := DNSZoneSummary{ID: uuid.NewString(), Name: name, Status: "DNS_ZONE_STATE_PENDING_NS"}
	f.Zones = append(f.Zones, zone)
	return &zone, nil
}

func (f *Fake) CreateDNSRecord(ctx context.Context, in CreateDNSRecordParams) (*DNSRecordSummary, error) {
	f.mu.Lock()
	f.CreateDNSRecordCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	rec := DNSRecordSummary{ID: in.Name, Name: in.Name, Type: in.Type, Content: in.Content, TTL: in.TTL}
	f.mu.Lock()
	f.DNSRecords = append(f.DNSRecords, rec)
	f.mu.Unlock()
	return &rec, nil
}

func (f *Fake) CreateTicket(ctx context.Context, title, message string) (*TicketSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	_ = message
	return &TicketSummary{ID: "ticket-1", Subject: title, Status: "OPEN"}, nil
}

func (f *Fake) ListAgents(ctx context.Context) ([]AgentSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Agents, nil
}
func (f *Fake) GetAgent(ctx context.Context, id string) (*AgentSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, a := range f.Agents {
		if a.ID == id {
			return &a, nil
		}
	}
	return nil, errNotFound("agent")
}
func (f *Fake) GetDashboardSummary(ctx context.Context) (*DashboardSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	if f.Dashboard == nil {
		return &DashboardSummary{ByRegion: []DashboardRegionBreakdown{}, PlanBreakdown: []DashboardPlanBreakdown{}}, nil
	}
	return f.Dashboard, nil
}
func (f *Fake) ListProviderVirtualMachines(ctx context.Context, in ListProviderVMsParams) ([]ProviderVMSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	_ = in
	return f.ProviderVMs, nil
}
func (f *Fake) ListProviderCustomers(ctx context.Context) ([]ProviderCustomerSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.ProviderCustomers, nil
}
func (f *Fake) GetProviderCustomer(ctx context.Context, clientOrganizationID string) (*ProviderCustomerSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, c := range f.ProviderCustomers {
		if c.OrganizationID == clientOrganizationID {
			return &c, nil
		}
	}
	return nil, errNotFound("provider_customer")
}
func (f *Fake) ListNetworks(ctx context.Context) ([]NetworkSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Networks, nil
}
func (f *Fake) ListPrefixes(ctx context.Context, networkID string) ([]PrefixSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	out := make([]PrefixSummary, 0, len(f.Prefixes))
	for _, p := range f.Prefixes {
		if p.NetworkID == networkID {
			out = append(out, p)
		}
	}
	return out, nil
}
func (f *Fake) GetPrefix(ctx context.Context, id string) (*PrefixSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, p := range f.Prefixes {
		if p.ID == id {
			return &p, nil
		}
	}
	return nil, errNotFound("prefix")
}
func (f *Fake) GetPrefixUtilization(ctx context.Context, prefixID string) (*PrefixUtilization, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	for _, p := range f.Prefixes {
		if p.ID == prefixID {
			return &PrefixUtilization{TotalIPs: 254, AvailableCount: 200, ReservedCount: int32(p.ReservedCount)}, nil
		}
	}
	return nil, errNotFound("prefix")
}
func (f *Fake) ListVMTemplates(ctx context.Context) ([]VMTemplateSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.VMTemplates, nil
}
func (f *Fake) ListPreflightChecks(ctx context.Context) ([]PreflightPlanSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.PreflightPlans, nil
}
func (f *Fake) GetProviderOnboardingChecklist(ctx context.Context) (*OnboardingChecklist, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	if f.Onboarding == nil {
		return &OnboardingChecklist{Steps: []OnboardingStepSummary{}}, nil
	}
	return f.Onboarding, nil
}
func (f *Fake) GetNodePlacementPolicy(ctx context.Context) (*NodePlacementPolicy, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	if f.NodePlacement == nil {
		return &NodePlacementPolicy{DefaultStrategy: "NODE_PLACEMENT_STRATEGY_FIRST_STABLE", RegionOverrides: []NodePlacementRegionOverride{}}, nil
	}
	return f.NodePlacement, nil
}
func (f *Fake) CreateNetwork(ctx context.Context, in CreateNetworkParams) (*WriteResult, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Networks = append(f.Networks, NetworkSummary{ID: uuid.NewString(), Name: in.Name, DNSServers: append([]string(nil), in.DNSServers...), MacAddressPrefix: in.MacAddressPrefix})
	return &WriteResult{Success: true}, nil
}
func (f *Fake) CreatePrefix(ctx context.Context, in CreatePrefixParams) (*WriteResult, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Prefixes = append(f.Prefixes, PrefixSummary{
		ID: uuid.NewString(), CIDR: in.CIDR, Gateway: in.Gateway, NetworkID: in.NetworkID,
		AllocationStrategy: in.AllocationStrategy, ReservedIPs: append([]string(nil), in.ReservedIPs...), ReservedCount: len(in.ReservedIPs),
	})
	return &WriteResult{Success: true}, nil
}
func (f *Fake) AddReservedIP(ctx context.Context, prefixID, ipAddress string) (*WriteResult, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, p := range f.Prefixes {
		if p.ID == prefixID {
			f.Prefixes[i].ReservedIPs = append(f.Prefixes[i].ReservedIPs, ipAddress)
			f.Prefixes[i].ReservedCount = len(f.Prefixes[i].ReservedIPs)
			return &WriteResult{Success: true}, nil
		}
	}
	return nil, errNotFound("prefix")
}
func (f *Fake) RemoveReservedIP(ctx context.Context, prefixID, ipAddress string) (*WriteResult, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, p := range f.Prefixes {
		if p.ID != prefixID {
			continue
		}
		kept := make([]string, 0, len(p.ReservedIPs))
		for _, ip := range p.ReservedIPs {
			if ip != ipAddress {
				kept = append(kept, ip)
			}
		}
		f.Prefixes[i].ReservedIPs = kept
		f.Prefixes[i].ReservedCount = len(kept)
		return &WriteResult{Success: true}, nil
	}
	return nil, errNotFound("prefix")
}
func (f *Fake) UpdateNodePlacementPolicy(ctx context.Context, in UpdateNodePlacementPolicyParams) (*NodePlacementPolicy, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	out := NodePlacementPolicy{DefaultStrategy: in.DefaultStrategy, RegionOverrides: append([]NodePlacementRegionOverride(nil), in.RegionOverrides...)}
	if out.RegionOverrides == nil {
		out.RegionOverrides = []NodePlacementRegionOverride{}
	}
	f.mu.Lock()
	f.NodePlacement = &out
	f.mu.Unlock()
	return &out, nil
}
func (f *Fake) CreateVMTemplate(ctx context.Context, in CreateVMTemplateParams) (*WriteResult, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.VMTemplates = append(f.VMTemplates, VMTemplateSummary{ID: uuid.NewString(), Name: in.Name, Distro: in.Distro, TemplateID: in.TemplateID, NodeID: in.NodeID})
	return &WriteResult{Success: true}, nil
}

func (f *Fake) HealthCheck(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.HealthErr
}

func (f *Fake) Close() error { return nil }
