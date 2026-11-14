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

	ListTickets(ctx context.Context) ([]TicketSummary, error)
	GetTicket(ctx context.Context, id string) (*TicketSummary, error)

	ListPlans(ctx context.Context) ([]PlanSummary, error)
	ListMarketplaceOfferings(ctx context.Context, query string) ([]MarketplaceOfferingSummary, error)
	GetMarketplacePlan(ctx context.Context, planID string) (*MarketplacePlanSummary, error)

	// ListDistros returns the guest OS catalog (MetadataService).
	ListDistros(ctx context.Context) ([]DistroSummary, error)
	// ListSSHKeys returns the organization's SSH keys without key material.
	ListSSHKeys(ctx context.Context) ([]SSHKeySummary, error)

	ListNodes(ctx context.Context) ([]NodeSummary, error)
	GetNode(ctx context.Context, id string) (*NodeSummary, error)
	ListPlatforms(ctx context.Context) ([]PlatformSummary, error)
	ListRegions(ctx context.Context) ([]RegionSummary, error)

	CreateVirtualMachine(ctx context.Context, in CreateVirtualMachineParams) (*WriteResult, error)
	UpdateVirtualMachinePower(ctx context.Context, id, action string) (*VMSummary, error)
	DeleteVirtualMachine(ctx context.Context, id string) (*WriteResult, error)
	CreateSnapshot(ctx context.Context, vmID, description string) (*WriteResult, error)
	CreateDNSZone(ctx context.Context, name string) (*DNSZoneSummary, error)
	CreateDNSRecord(ctx context.Context, in CreateDNSRecordParams) (*DNSRecordSummary, error)
	CreateTicket(ctx context.Context, title, message string) (*TicketSummary, error)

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
	ID   string `json:"id"`
	Name string `json:"name"`
}

type RegionSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Code string `json:"code,omitempty"`
}

// WriteResult is the compact outcome of a mutating RPC that returns SuccessResponse.
type WriteResult struct {
	Success bool `json:"success"`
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
