package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

// Service wraps a backend.Client with input validation, caller identity, and
// membership binding. It does not re-implement the backend permission matrix:
// get-by-id and writes require the UUID to appear in the SA's current list.
type Service struct {
	client    backend.Client
	orgID     string
	createVMs createVMKeyCache
	// Domain orders and renewals reuse the same per-intent key cache, so a
	// repeated tool call returns the existing order instead of a second one.
	domainOrders   createVMKeyCache
	domainRenewals createVMKeyCache
}

func New(client backend.Client) *Service {
	return NewWithOrganization(client, "")
}

func NewWithOrganization(client backend.Client, orgID string) *Service {
	return &Service{client: client, orgID: strings.TrimSpace(orgID)}
}

func (s *Service) withTimeout(ctx context.Context) context.Context {
	return ctx
}

func validateUUID(name, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("%s is required", name), "provide a UUID")
	}
	if _, err := uuid.Parse(value); err != nil {
		return toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("%s must be a UUID", name), "use a canonical UUID string")
	}
	return nil
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	return toolerr.Map(err)
}

func (s *Service) GetIdentity(ctx context.Context) (*backend.Identity, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.GetIdentity(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) ListOrganizations(ctx context.Context) ([]backend.OrganizationSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListOrganizations(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) GetOrganization(ctx context.Context, id string) (*backend.OrganizationSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	if err := s.requireOrganization(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.GetOrganization(s.withTimeout(ctx), id)
	return out, mapErr(err)
}

func (s *Service) ListVirtualMachines(ctx context.Context) ([]backend.VMSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListVirtualMachines(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) GetVirtualMachine(ctx context.Context, id string) (*backend.VMSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	if err := s.requireVM(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.GetVirtualMachine(s.withTimeout(ctx), id)
	return out, mapErr(err)
}

func (s *Service) ListSnapshots(ctx context.Context, vmID string) ([]backend.SnapshotSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("vm_id", vmID); err != nil {
		return nil, err
	}
	if err := s.requireVM(ctx, vmID); err != nil {
		return nil, err
	}
	out, err := s.client.ListSnapshots(s.withTimeout(ctx), vmID)
	return out, mapErr(err)
}

func (s *Service) ListBackups(ctx context.Context, vmID string) ([]backend.BackupSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("vm_id", vmID); err != nil {
		return nil, err
	}
	if err := s.requireVM(ctx, vmID); err != nil {
		return nil, err
	}
	out, err := s.client.ListBackups(s.withTimeout(ctx), vmID)
	return out, mapErr(err)
}

func (s *Service) ListFirewallRuleSets(ctx context.Context) ([]backend.FirewallRuleSetSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListFirewallRuleSets(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) GetFirewallRuleSet(ctx context.Context, id string) (*backend.FirewallRuleSetSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	if err := s.requireFirewall(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.GetFirewallRuleSet(s.withTimeout(ctx), id)
	return out, mapErr(err)
}

func (s *Service) ListDNSZones(ctx context.Context) ([]backend.DNSZoneSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListDNSZones(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) GetDNSZone(ctx context.Context, id string) (*backend.DNSZoneSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	if err := s.requireDNSZone(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.GetDNSZone(s.withTimeout(ctx), id)
	return out, mapErr(err)
}

func (s *Service) ListDNSRecords(ctx context.Context, zoneID string) ([]backend.DNSRecordSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("zone_id", zoneID); err != nil {
		return nil, err
	}
	if err := s.requireDNSZone(ctx, zoneID); err != nil {
		return nil, err
	}
	out, err := s.client.ListDNSRecords(s.withTimeout(ctx), zoneID)
	return out, mapErr(err)
}

func (s *Service) ListTickets(ctx context.Context) ([]backend.TicketSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListTickets(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) GetTicket(ctx context.Context, id string) (*backend.TicketSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	if err := s.requireTicket(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.GetTicket(s.withTimeout(ctx), id)
	return out, mapErr(err)
}

func (s *Service) ListPlans(ctx context.Context) ([]backend.PlanSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListPlans(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) ListMarketplaceOfferings(ctx context.Context, query string) ([]backend.MarketplaceOfferingSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	query, err := validateMarketplaceQuery(query)
	if err != nil {
		return nil, err
	}
	out, err := s.client.ListMarketplaceOfferings(s.withTimeout(ctx), query)
	return out, mapErr(err)
}

// GetMarketplacePlan returns a marketplace plan and the regions it supports.
func (s *Service) GetMarketplacePlan(ctx context.Context, planID string) (*backend.MarketplacePlanSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("plan_id", planID); err != nil {
		return nil, err
	}
	out, err := s.client.GetMarketplacePlan(s.withTimeout(ctx), strings.TrimSpace(planID))
	return out, mapErr(err)
}

// ListDistros returns the guest OS catalog; Distro is the create_virtual_machine value.
func (s *Service) ListDistros(ctx context.Context) ([]backend.DistroSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListDistros(s.withTimeout(ctx))
	return out, mapErr(err)
}

// ListSSHKeys returns the organization's SSH keys (UUID, name, fingerprint; never key material).
func (s *Service) ListSSHKeys(ctx context.Context) ([]backend.SSHKeySummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListSSHKeys(s.withTimeout(ctx))
	return out, mapErr(err)
}

// maxMarketplaceQueryLen mirrors the backend SearchMarketplaceRequest.query max_len.
const maxMarketplaceQueryLen = 500

// validateMarketplaceQuery enforces the backend contract locally so callers get an
// actionable error instead of an opaque backend "invalid argument".
func validateMarketplaceQuery(query string) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", toolerr.New(toolerr.CodeInvalid, "query is required", "describe what to search for, e.g. \"vps in germany with 2 vcpu\"")
	}
	if utf8.RuneCountInString(query) > maxMarketplaceQueryLen {
		return "", toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("query must be at most %d characters", maxMarketplaceQueryLen), "shorten the query")
	}
	return query, nil
}

func (s *Service) ListNodes(ctx context.Context) ([]backend.NodeSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListNodes(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) GetNode(ctx context.Context, id string) (*backend.NodeSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	if err := s.requireNode(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.GetNode(s.withTimeout(ctx), id)
	return out, mapErr(err)
}

func (s *Service) ListPlatforms(ctx context.Context) ([]backend.PlatformSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListPlatforms(s.withTimeout(ctx))
	return out, mapErr(err)
}

func (s *Service) ListRegions(ctx context.Context) ([]backend.RegionSummary, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	out, err := s.client.ListRegions(s.withTimeout(ctx))
	return out, mapErr(err)
}
