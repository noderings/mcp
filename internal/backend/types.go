package backend

import (
	"context"
	"time"
)

// Client is the Noderings API surface used by MCP tools (gRPC-backed).
type Client interface {
	GetIdentity(ctx context.Context) (*Identity, error)
	ListOrganizations(ctx context.Context) ([]OrganizationSummary, error)
	GetOrganization(ctx context.Context, id string) (*OrganizationSummary, error)

	ListVirtualMachines(ctx context.Context) ([]VMSummary, error)
	GetVirtualMachine(ctx context.Context, id string) (*VMSummary, error)
	ListSnapshots(ctx context.Context, vmID string) ([]SnapshotSummary, error)
	ListBackups(ctx context.Context, vmID string) ([]BackupSummary, error)
	ListFirewallRuleSets(ctx context.Context) ([]FirewallRuleSetSummary, error)
	GetFirewallRuleSet(ctx context.Context, id string) (*FirewallRuleSetSummary, error)

	ListDNSZones(ctx context.Context) ([]DNSZoneSummary, error)
	GetDNSZone(ctx context.Context, id string) (*DNSZoneSummary, error)
	ListDNSRecords(ctx context.Context, zoneID string) ([]DNSRecordSummary, error)
	ListDNSGeoRecords(ctx context.Context, zoneID string) ([]DNSGeoRecord, error)
	ListDNSGeoLocations(ctx context.Context, kind string) ([]DNSGeoLocation, error)
	CheckDNSGeoRecord(ctx context.Context, in CheckDNSGeoRecordParams) (*DNSGeoCheckResult, error)

	ListTickets(ctx context.Context) ([]TicketSummary, error)
	GetTicket(ctx context.Context, id string) (*TicketSummary, error)

	ListPlans(ctx context.Context) ([]PlanSummary, error)
	ListTemplatePlans(ctx context.Context) ([]TemplatePlanSummary, error)
	ListMarketplaceOfferings(ctx context.Context, query string) ([]MarketplaceOfferingSummary, error)
	GetMarketplacePlan(ctx context.Context, planID string) (*MarketplacePlanSummary, error)

	// ListDistros returns the guest OS catalog (MetadataService).
	ListDistros(ctx context.Context) ([]DistroSummary, error)
	// ListSSHKeys returns the organization's SSH keys without key material.
	ListSSHKeys(ctx context.Context) ([]SSHKeySummary, error)

	ListNodes(ctx context.Context) ([]NodeSummary, error)
	GetNode(ctx context.Context, id string) (*NodeSummary, error)
	ListPlatforms(ctx context.Context) ([]PlatformSummary, error)
	GetPlatform(ctx context.Context, id string) (*PlatformSummary, error)
	ListRegions(ctx context.Context) ([]RegionSummary, error)
	GetRegion(ctx context.Context, id string) (*RegionSummary, error)

	ListAgents(ctx context.Context) ([]AgentSummary, error)
	GetAgent(ctx context.Context, id string) (*AgentSummary, error)
	GetDashboardSummary(ctx context.Context) (*DashboardSummary, error)
	ListProviderVirtualMachines(ctx context.Context, in ListProviderVMsParams) ([]ProviderVMSummary, error)
	ListProviderCustomers(ctx context.Context) ([]ProviderCustomerSummary, error)
	GetProviderCustomer(ctx context.Context, clientOrganizationID string) (*ProviderCustomerSummary, error)

	ListNetworks(ctx context.Context) ([]NetworkSummary, error)
	ListPrefixes(ctx context.Context, networkID string) ([]PrefixSummary, error)
	GetPrefix(ctx context.Context, id string) (*PrefixSummary, error)
	GetPrefixUtilization(ctx context.Context, prefixID string) (*PrefixUtilization, error)

	ListVMTemplates(ctx context.Context) ([]VMTemplateSummary, error)
	ListPreflightChecks(ctx context.Context) ([]PreflightPlanSummary, error)
	GetProviderOnboardingChecklist(ctx context.Context) (*OnboardingChecklist, error)
	GetNodePlacementPolicy(ctx context.Context) (*NodePlacementPolicy, error)

	CreateVirtualMachine(ctx context.Context, in CreateVirtualMachineParams) (*WriteResult, error)
	UpdateVirtualMachinePower(ctx context.Context, id, action string) (*VMSummary, error)
	DeleteVirtualMachine(ctx context.Context, id string) (*WriteResult, error)
	CreateSnapshot(ctx context.Context, vmID, description string) (*WriteResult, error)
	CreateDNSZone(ctx context.Context, name string) (*DNSZoneSummary, error)
	CreateDNSRecord(ctx context.Context, in CreateDNSRecordParams) (*DNSRecordSummary, error)
	UpsertDNSGeoRecord(ctx context.Context, in UpsertDNSGeoRecordParams) (*DNSGeoRecord, error)
	DeleteDNSGeoRecord(ctx context.Context, zoneID, name, recordType string) (*WriteResult, error)
	CreateTicket(ctx context.Context, title, message string) (*TicketSummary, error)

	// Domain registrar. Checkout (payment) is not part of this surface: orders
	// are paid by a person in the portal.
	SearchDomains(ctx context.Context, query string, tlds []string, suggestions bool) ([]DomainSearchResult, error)
	CheckDomains(ctx context.Context, names []string) ([]DomainSearchResult, error)
	ListTLDPrices(ctx context.Context, featuredOnly bool) ([]TLDPrice, error)
	ListRegisteredDomains(ctx context.Context, in ListRegisteredDomainsParams) ([]RegisteredDomain, error)
	GetRegisteredDomain(ctx context.Context, name string) (*RegisteredDomain, error)
	ListDomainEvents(ctx context.Context, name string) ([]DomainEvent, error)
	ListDomainContacts(ctx context.Context, search string) ([]DomainContact, error)
	CreateDomainOrder(ctx context.Context, in CreateDomainOrderParams) (*DomainOrder, error)
	GetDomainOrder(ctx context.Context, id string) (*DomainOrder, error)
	PriceDomainOrder(ctx context.Context, id string) (*DomainQuote, error)
	RenewDomain(ctx context.Context, in RenewDomainParams) (*DomainOrder, error)
	SetDomainNameservers(ctx context.Context, name, mode string, nameservers []string) (*RegisteredDomain, error)
	SetDomainAutoRenew(ctx context.Context, in SetDomainAutoRenewParams) (*RegisteredDomain, error)
	SetDomainTransferLock(ctx context.Context, name string, locked bool) (*RegisteredDomain, error)
	SetDomainDNSSEC(ctx context.Context, in SetDomainDNSSECParams) (*RegisteredDomain, error)

	CreateNetwork(ctx context.Context, in CreateNetworkParams) (*WriteResult, error)
	CreatePrefix(ctx context.Context, in CreatePrefixParams) (*WriteResult, error)
	AddReservedIP(ctx context.Context, prefixID, ipAddress string) (*WriteResult, error)
	RemoveReservedIP(ctx context.Context, prefixID, ipAddress string) (*WriteResult, error)
	UpdateNodePlacementPolicy(ctx context.Context, in UpdateNodePlacementPolicyParams) (*NodePlacementPolicy, error)
	CreateVMTemplate(ctx context.Context, in CreateVMTemplateParams) (*WriteResult, error)
	CreatePlan(ctx context.Context, in CreatePlanParams) (*WriteResult, error)

	// HealthCheck probes Noderings MetadataService for optional readiness.
	HealthCheck(ctx context.Context) error

	Close() error
}

type Identity struct {
	UserID string `json:"user_id"`
	Email  string `json:"email,omitempty"`
	Name   string `json:"name,omitempty"`
	OrgID  string `json:"organization_id,omitempty"`
	// OrgType is "client" or "provider"; empty when it cannot be determined.
	OrgType   OrgType `json:"organization_type,omitempty"`
	IsService bool    `json:"is_service_account"`
}

type OrganizationSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
	// Type is "client" or "provider"; empty when the backend did not report one.
	Type OrgType `json:"type,omitempty"`
}

type VMSummary struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status,omitempty"`
	Region string `json:"region,omitempty"`
	// IPv4 and IPv6 are the primary addresses from GetVirtualMachine / ListVirtualMachines.
	// Empty when the platform has not allocated one. Private and ULA addresses are included.
	IPv4 string `json:"ipv4,omitempty"`
	IPv6 string `json:"ipv6,omitempty"`
	// Capabilities are the optional features this VM's provider supports, such as
	// guest_firewall, snapshots, or on_demand_backup. Always present, possibly empty.
	// Which hypervisor runs the VM is deliberately not exposed.
	Capabilities []string `json:"capabilities"`
}

// Capability names a client may see in VMSummary.Capabilities.
const (
	CapabilityGuestFirewall  = "guest_firewall"
	CapabilitySnapshots      = "snapshots"
	CapabilityOnDemandBackup = "on_demand_backup"
)

// HasCapability reports whether the VM's provider supports c.
func (v VMSummary) HasCapability(c string) bool {
	for _, got := range v.Capabilities {
		if got == c {
			return true
		}
	}
	return false
}

type SnapshotSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	VMID  string `json:"vm_id,omitempty"`
	State string `json:"state,omitempty"`
}

type BackupSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	VMID  string `json:"vm_id,omitempty"`
	State string `json:"state,omitempty"`
}

type FirewallRuleSetSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type DNSZoneSummary struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status,omitempty"`
	// Nameservers are the authoritative servers the registrar must delegate to.
	Nameservers []string `json:"nameservers,omitempty"`
}

type DNSRecordSummary struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Content string `json:"content,omitempty"`
	TTL     int64  `json:"ttl,omitempty"`
}

type TicketSummary struct {
	ID       string `json:"id"`
	Subject  string `json:"subject"`
	Status   string `json:"status,omitempty"`
	Priority string `json:"priority,omitempty"`
}

type PlanSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TemplatePlanSummary is a provider template that CreatePlan can clone.
// It carries no prices.
type TemplatePlanSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Code     string `json:"code,omitempty"`
	Currency string `json:"currency,omitempty"`
}

// MarketplaceOfferingSummary is one marketplace search hit. ID is the plan_id
// and RegionID the region_id to pass to create_virtual_machine.
type MarketplaceOfferingSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider,omitempty"`
	RegionID string `json:"region_id,omitempty"`
	Region   string `json:"region,omitempty"`
	VCPUs    int32  `json:"vcpus,omitempty"`
	RAMGB    int32  `json:"ram_gb,omitempty"`
	DiskGB   int32  `json:"disk_gb,omitempty"`
}

// PlanRegionSummary is a region in which a marketplace plan can be deployed.
type PlanRegionSummary struct {
	RegionID string `json:"region_id"`
	City     string `json:"city,omitempty"`
	Country  string `json:"country,omitempty"`
}

// MarketplacePlanSummary is a marketplace plan with the regions it supports.
type MarketplacePlanSummary struct {
	ID       string              `json:"id"`
	Code     string              `json:"code,omitempty"`
	Provider string              `json:"provider,omitempty"`
	VCPUs    int32               `json:"vcpus,omitempty"`
	RAMGB    int32               `json:"ram_gb,omitempty"`
	DiskGB   int32               `json:"disk_gb,omitempty"`
	Regions  []PlanRegionSummary `json:"regions"`
}

// DistroSummary is one guest OS catalog entry. Distro is the enum name to pass
// as create_virtual_machine.distro.
type DistroSummary struct {
	Distro    string `json:"distro"`
	Family    string `json:"family,omitempty"`
	Name      string `json:"name,omitempty"`
	Version   string `json:"version,omitempty"`
	Label     string `json:"label"`
	IsDefault bool   `json:"is_default,omitempty"`
}

// SSHKeySummary identifies an SSH key by UUID. The public key is deliberately omitted.
type SSHKeySummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	KeyType     string `json:"key_type,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

type NodeSummary struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status,omitempty"`
}

type PlatformSummary struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Driver        string `json:"driver,omitempty"`
	ServiceStatus string `json:"service_status,omitempty"`
	EndpointURL   string `json:"endpoint_url,omitempty"`
}

type RegionSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Code string `json:"code,omitempty"`
}

type AgentSummary struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Status              string `json:"status,omitempty"`
	GatewayRegion       string `json:"gateway_region,omitempty"`
	PublicIP            string `json:"public_ip,omitempty"`
	Provisioned         bool   `json:"provisioned,omitempty"`
	InboundPeeringState string `json:"inbound_peering_state,omitempty"`
	HypervisorDriver    string `json:"hypervisor_driver,omitempty"`
}

type DashboardSummaryTickets struct {
	OpenLast7d                             int32 `json:"open_last_7d"`
	EscalatedLast7d                        int32 `json:"escalated_last_7d"`
	SLAFirstResponseBreaches               int32 `json:"sla_first_response_breaches"`
	TotalInWindow                          int32 `json:"total_in_window"`
	OpenNeedingProviderFirstResponseLast7d int32 `json:"open_needing_provider_first_response_last_7d"`
}

type DashboardRegionBreakdown struct {
	RegionID            string `json:"region_id"`
	RegionLabel         string `json:"region_label,omitempty"`
	ActiveVMCount       int32  `json:"active_vm_count"`
	ActiveCustomerCount int32  `json:"active_customer_count"`
	NodeCount           int32  `json:"node_count"`
}

type DashboardPlanBreakdown struct {
	PlanID                  string `json:"plan_id"`
	Name                    string `json:"name"`
	Code                    string `json:"code,omitempty"`
	ActiveSubscriptionCount int32  `json:"active_subscription_count"`
}

type DashboardSummary struct {
	Tickets             DashboardSummaryTickets    `json:"tickets"`
	ByRegion            []DashboardRegionBreakdown `json:"by_region"`
	ActiveVMTotal       int32                      `json:"active_vm_total"`
	ActiveCustomerTotal int32                      `json:"active_customer_total"`
	NodeTotal           int32                      `json:"node_total"`
	PlanBreakdown       []DashboardPlanBreakdown   `json:"plan_breakdown"`
}

type ListProviderVMsParams struct {
	NodeID                string
	RegionID              string
	PlatformID            string
	CustomerEmailContains string
}

type ProviderVMSummary struct {
	ID                   string `json:"id"`
	Hostname             string `json:"hostname"`
	CPU                  int32  `json:"cpu,omitempty"`
	MemoryMB             int32  `json:"memory_mb,omitempty"`
	StorageMB            int32  `json:"storage_mb,omitempty"`
	Distro               string `json:"distro,omitempty"`
	ClientOrganizationID string `json:"client_organization_id,omitempty"`
	ClientContactEmail   string `json:"client_contact_email,omitempty"`
	IPv4                 string `json:"ipv4,omitempty"`
	IPv6                 string `json:"ipv6,omitempty"`
	ComplianceHeld       bool   `json:"compliance_held,omitempty"`
}

type ProviderCustomerSummary struct {
	OrganizationID   string `json:"organization_id"`
	OrganizationName string `json:"organization_name,omitempty"`
	Email            string `json:"email,omitempty"`
	FirstName        string `json:"first_name,omitempty"`
	LastName         string `json:"last_name,omitempty"`
	VMActivityStatus string `json:"vm_activity_status,omitempty"`
	PurchasesBlocked bool   `json:"purchases_blocked,omitempty"`
}

type NetworkSummary struct {
	ID               string   `json:"id"`
	Name             string   `json:"name,omitempty"`
	DNSServers       []string `json:"dns_servers,omitempty"`
	MacAddressPrefix string   `json:"mac_address_prefix,omitempty"`
}

type PrefixSummary struct {
	ID                       string   `json:"id"`
	CIDR                     string   `json:"cidr"`
	Gateway                  string   `json:"gateway,omitempty"`
	NetworkID                string   `json:"network_id,omitempty"`
	AllocationStrategy       string   `json:"allocation_strategy,omitempty"`
	ReservedCount            int      `json:"reserved_count"`
	ReservedIPs              []string `json:"reserved_ips,omitempty"`
	ReservedPrefixes         []string `json:"reserved_prefixes,omitempty"`
	Description              string   `json:"description,omitempty"`
	VMAssignmentPrefixLength int32    `json:"vm_assignment_prefix_length,omitempty"`
}

type PrefixUtilization struct {
	TotalIPs            int32   `json:"total_ips"`
	AllocatedCount      int32   `json:"allocated_count"`
	ReservedCount       int32   `json:"reserved_count"`
	AvailableCount      int32   `json:"available_count"`
	UtilizationPercent  float64 `json:"utilization_percent"`
	CapacityUnitLabel   string  `json:"capacity_unit_label,omitempty"`
	CapacityIsOpenEnded bool    `json:"capacity_is_open_ended,omitempty"`
}

type VMTemplateSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Distro     string `json:"distro,omitempty"`
	TemplateID int32  `json:"template_id"`
	NodeID     string `json:"node_id"`
}

type PreflightPlanSummary struct {
	PlanID           string `json:"plan_id,omitempty"`
	PlanCode         string `json:"plan_code,omitempty"`
	PlanName         string `json:"plan_name,omitempty"`
	MarketplaceReady bool   `json:"marketplace_ready"`
	SummaryNote      string `json:"summary_note,omitempty"`
}

type OnboardingStepSummary struct {
	Code       string `json:"code"`
	Title      string `json:"title,omitempty"`
	Completed  bool   `json:"completed"`
	ActionPath string `json:"action_path,omitempty"`
	Hint       string `json:"hint,omitempty"`
}

type OnboardingChecklist struct {
	Onboarded       bool                    `json:"onboarded"`
	NextStep        string                  `json:"next_step,omitempty"`
	ProgressMessage string                  `json:"progress_message,omitempty"`
	CompletedCount  int32                   `json:"completed_count"`
	TotalCount      int32                   `json:"total_count"`
	Steps           []OnboardingStepSummary `json:"steps,omitempty"`
}

type NodePlacementRegionOverride struct {
	RegionID string `json:"region_id"`
	Strategy string `json:"strategy"`
}

type NodePlacementPolicy struct {
	DefaultStrategy string                        `json:"default_strategy"`
	RegionOverrides []NodePlacementRegionOverride `json:"region_overrides"`
}

// WriteResult is the compact outcome of a mutating RPC that returns SuccessResponse.
type WriteResult struct {
	Success bool `json:"success"`
	// ID of the created object, when the call creates one and the backend returns it.
	ID string `json:"id,omitempty"`
}

// CreateVirtualMachineParams is the constrained create-VM input (no passwords).
type CreateVirtualMachineParams struct {
	Hostname       string
	PlanID         string
	RegionID       string
	Distro         string
	SSHKeyIDs      []string
	IdempotencyKey string
}

// CreateDNSRecordParams is the constrained DNS upsert input.
type CreateDNSRecordParams struct {
	ZoneID         string
	Name           string
	Type           string
	Content        string
	TTL            int64
	AllowOverwrite bool
}

type CreateNetworkParams struct {
	Name             string
	Description      string
	DNSServers       []string
	MacAddressPrefix string
}

type CreatePrefixParams struct {
	NetworkID                string
	CIDR                     string
	Gateway                  string
	ReservedIPs              []string
	AllocationStrategy       string
	Description              string
	VMAssignmentPrefixLength int32
}

type UpdateNodePlacementPolicyParams struct {
	DefaultStrategy string
	RegionOverrides []NodePlacementRegionOverride
}

type CreateVMTemplateParams struct {
	Name                string
	Distro              string
	TemplateID          int32
	NodeID              string
	CloudInitTemplateID string
}

// CreatePlanParams clones a template plan. Price, CPU, and credit-policy
// overrides are intentionally absent so a tool call cannot publish new prices.
type CreatePlanParams struct {
	TemplatePlanID string
	RegionID       string
	NodeIDs        []string
	Currency       string
}

// DialOptions configures the gRPC (preferred) or HTTP-gateway backend connection.
type DialOptions struct {
	Address        string
	HTTPURL        string
	TokenSource    TokenGetter
	OrganizationID string
	TLSCAFile      string
	TLSServerName  string
	TLSInsecure    bool
	Timeout        time.Duration
}

// TokenGetter returns the current SA token (reread-capable).
type TokenGetter interface {
	Get() (string, error)
}
