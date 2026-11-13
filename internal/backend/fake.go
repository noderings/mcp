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
	Regions                   []RegionSummary
	Offerings                 []MarketplaceOfferingSummary
	MarketplacePlans          []MarketplacePlanSummary
	Distros                   []DistroSummary
	SSHKeys                   []SSHKeySummary
	Zones                     []DNSZoneSummary
	Firewalls                 []FirewallRuleSetSummary
	Tickets                   []TicketSummary
	Nodes                     []NodeSummary
	LastCreateVM              *CreateVirtualMachineParams
	LastCreateDNSZone         string
	DNSRecords                []DNSRecordSummary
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
	return nil, f.fail()
}
func (f *Fake) ListRegions(ctx context.Context) ([]RegionSummary, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	return f.Regions, nil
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
	f.VMs = append(f.VMs, VMSummary{ID: in.IdempotencyKey, Name: in.Hostname, Status: "PENDING"})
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

func (f *Fake) HealthCheck(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.HealthErr
}

func (f *Fake) Close() error { return nil }
