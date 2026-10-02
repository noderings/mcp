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

	ListNodes(ctx context.Context) ([]NodeSummary, error)
	GetNode(ctx context.Context, id string) (*NodeSummary, error)
	ListPlatforms(ctx context.Context) ([]PlatformSummary, error)
	ListRegions(ctx context.Context) ([]RegionSummary, error)

	CreateVirtualMachine(ctx context.Context, in CreateVirtualMachineParams) (*WriteResult, error)
	UpdateVirtualMachinePower(ctx context.Context, id, action string) (*VMSummary, error)
	CreateSnapshot(ctx context.Context, vmID, description string) (*WriteResult, error)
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

type MarketplaceOfferingSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider,omitempty"`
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
