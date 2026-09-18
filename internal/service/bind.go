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

func (s *Service) requirePlan(ctx context.Context, id string) error {
	plans, err := s.client.ListPlans(s.withTimeout(ctx))
	if err != nil {
		return mapErr(err)
	}
	if !listed(plans, id, func(p backend.PlanSummary) string { return p.ID }) {
		return errNotFound()
	}
	return nil
}

func (s *Service) requireRegion(ctx context.Context, id string) error {
	regions, err := s.client.ListRegions(s.withTimeout(ctx))
	if err != nil {
		return mapErr(err)
	}
	if !listed(regions, id, func(r backend.RegionSummary) string { return r.ID }) {
		return errNotFound()
	}
	return nil
}
