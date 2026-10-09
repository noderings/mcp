package service

import (
	"context"
	"strings"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func (s *Service) authorize(ctx context.Context) error {
	if _, err := auth.FromContext(ctx); err != nil {
		return toolerr.New(toolerr.CodeUnauthenticated, "authentication required", "")
	}
	return nil
}

func errNotFound() error {
	return toolerr.New(toolerr.CodeNotFound, "resource not found", "")
}

func listed[T any](items []T, id string, getID func(T) string) bool {
	id = strings.TrimSpace(id)
	for _, item := range items {
		if getID(item) == id {
			return true
		}
	}
	return false
}

func (s *Service) requireOrganization(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if s.orgID != "" && id != s.orgID {
		return errNotFound()
	}
	orgs, err := s.client.ListOrganizations(s.withTimeout(ctx))
	if err != nil {
		return mapErr(err)
	}
	if !listed(orgs, id, func(o backend.OrganizationSummary) string { return o.ID }) {
		return errNotFound()
	}
	return nil
}

func (s *Service) requireVM(ctx context.Context, id string) error {
	vms, err := s.client.ListVirtualMachines(s.withTimeout(ctx))
	if err != nil {
		return mapErr(err)
	}
	if !listed(vms, id, func(v backend.VMSummary) string { return v.ID }) {
		return errNotFound()
	}
	return nil
}

func (s *Service) requireFirewall(ctx context.Context, id string) error {
	sets, err := s.client.ListFirewallRuleSets(s.withTimeout(ctx))
	if err != nil {
		return mapErr(err)
	}
	if !listed(sets, id, func(r backend.FirewallRuleSetSummary) string { return r.ID }) {
		return errNotFound()
	}
	return nil
}

func (s *Service) requireDNSZone(ctx context.Context, id string) error {
	zones, err := s.client.ListDNSZones(s.withTimeout(ctx))
	if err != nil {
		return mapErr(err)
	}
	if !listed(zones, id, func(z backend.DNSZoneSummary) string { return z.ID }) {
		return errNotFound()
	}
	return nil
}

func (s *Service) requireTicket(ctx context.Context, id string) error {
	tickets, err := s.client.ListTickets(s.withTimeout(ctx))
	if err != nil {
		return mapErr(err)
	}
	if !listed(tickets, id, func(t backend.TicketSummary) string { return t.ID }) {
		return errNotFound()
	}
	return nil
}

func (s *Service) requireNode(ctx context.Context, id string) error {
	nodes, err := s.client.ListNodes(s.withTimeout(ctx))
	if err != nil {
		return mapErr(err)
	}
	if !listed(nodes, id, func(n backend.NodeSummary) string { return n.ID }) {
		return errNotFound()
	}
	return nil
}

// requirePlanRegion checks that planID is a marketplace plan deployable in
// regionID. Clients cannot list provider regions or provider plans, so the
// marketplace plan lookup is the authoritative source for both IDs.
func (s *Service) requirePlanRegion(ctx context.Context, planID, regionID string) error {
	plan, err := s.client.GetMarketplacePlan(s.withTimeout(ctx), strings.TrimSpace(planID))
	if err != nil {
		return mapErr(err)
	}
	if !listed(plan.Regions, regionID, func(r backend.PlanRegionSummary) string { return r.RegionID }) {
		return toolerr.New(toolerr.CodeNotFound, "region not available for this plan",
			"use get_marketplace_plan to list the regions this plan supports")
	}
	return nil
}

// requireSSHKeys checks that every key UUID belongs to the caller's organization.
func (s *Service) requireSSHKeys(ctx context.Context, ids []string) error {
	keys, err := s.client.ListSSHKeys(s.withTimeout(ctx))
	if err != nil {
		return mapErr(err)
	}
	for _, id := range ids {
		if !listed(keys, id, func(k backend.SSHKeySummary) string { return k.ID }) {
			return toolerr.New(toolerr.CodeNotFound, "ssh key not found",
				"use list_ssh_keys to find the UUIDs of your SSH keys")
		}
	}
	return nil
}
