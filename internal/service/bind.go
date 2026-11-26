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
	_, err := s.lookupVM(ctx, id)
	return err
}

// lookupVM returns the caller's VM summary, or not_found when the VM is not in
// the caller's list.
func (s *Service) lookupVM(ctx context.Context, id string) (backend.VMSummary, error) {
	vms, err := s.client.ListVirtualMachines(s.withTimeout(ctx))
	if err != nil {
		return backend.VMSummary{}, mapErr(err)
	}
	id = strings.TrimSpace(id)
	for _, v := range vms {
		if v.ID == id {
			return v, nil
		}
	}
	return backend.VMSummary{}, errNotFound()
}

// requireCapability fails with failed_precondition when the VM's provider does
// not support feature. The message never names the hypervisor.
func requireCapability(vm backend.VMSummary, capability, feature string) error {
	if vm.HasCapability(capability) {
		return nil
	}
	return toolerr.New(toolerr.CodeFailedPrecondition,
		feature+" are not supported for this virtual machine",
		"its provider does not offer this feature; check capabilities in get_virtual_machine")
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

// mapPrecheckErr maps a backend error from a pre-validation lookup. Permission
// failures name the RPC the service account needs, so a missing role is not
// mistaken for a problem with the create call itself.
func mapPrecheckErr(err error, rpc string) error {
	te := toolerr.Map(err)
	if te.Code == toolerr.CodeForbidden {
		te.Hint = "service account needs read on " + rpc
	}
	return te
}

// requirePlanRegion checks that planID is a marketplace plan deployable in
// regionID. Clients cannot list provider regions or provider plans, so the
// marketplace plan lookup is the authoritative source for both IDs.
func (s *Service) requirePlanRegion(ctx context.Context, planID, regionID string) error {
	plan, err := s.client.GetMarketplacePlan(s.withTimeout(ctx), strings.TrimSpace(planID))
	if err != nil {
		te := toolerr.Map(err)
		if te.Code == toolerr.CodeNotFound {
			return toolerr.New(toolerr.CodeNotFound, "marketplace plan not found",
				"use list_marketplace_offerings to find a plan_id")
		}
		return mapPrecheckErr(err, "MarketplaceService.GetMarketplacePlan")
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
		return mapPrecheckErr(err, "SSHKeyService.ListSSHKeys")
	}
	for _, id := range ids {
		if !listed(keys, id, func(k backend.SSHKeySummary) string { return k.ID }) {
			return toolerr.New(toolerr.CodeNotFound, "ssh key not found",
				"use list_ssh_keys to find the UUIDs of your SSH keys")
		}
	}
	return nil
}
