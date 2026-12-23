package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func testCtx() context.Context {
	return auth.WithIdentity(context.Background(), auth.Identity{Subject: "test", Source: "stdio"})
}

func TestUUIDValidationInvalid(t *testing.T) {
	// Backend errors must not leak through: validation happens first.
	svc := New(&backend.Fake{Err: status.Error(codes.Internal, "backend must not run")})
	ctx := testCtx()

	type call struct {
		name string
		fn   func(id string) error
	}
	calls := []call{
		{"GetOrganization", func(id string) error { _, err := svc.GetOrganization(ctx, id); return err }},
		{"GetVirtualMachine", func(id string) error { _, err := svc.GetVirtualMachine(ctx, id); return err }},
		{"DeleteVirtualMachine", func(id string) error { _, err := svc.DeleteVirtualMachine(ctx, id); return err }},
		{"ListSnapshots", func(id string) error { _, err := svc.ListSnapshots(ctx, id); return err }},
		{"ListBackups", func(id string) error { _, err := svc.ListBackups(ctx, id); return err }},
		{"GetFirewallRuleSet", func(id string) error { _, err := svc.GetFirewallRuleSet(ctx, id); return err }},
		{"GetDNSZone", func(id string) error { _, err := svc.GetDNSZone(ctx, id); return err }},
		{"ListDNSRecords", func(id string) error { _, err := svc.ListDNSRecords(ctx, id); return err }},
		{"GetTicket", func(id string) error { _, err := svc.GetTicket(ctx, id); return err }},
		{"GetNode", func(id string) error { _, err := svc.GetNode(ctx, id); return err }},
	}
	bads := []struct {
		name, id string
	}{
		{"empty", ""},
		{"whitespace", "   "},
		{"not_uuid", "not-a-uuid"},
		{"path", "../etc/passwd"},
		{"meta_chars", "'; DROP TABLE orgs;--"},
		{"digits", "123"},
	}

	for _, c := range calls {
		for _, bad := range bads {
			t.Run(c.name+"/"+bad.name, func(t *testing.T) {
				te := requireToolErr(t, c.fn(bad.id), toolerr.CodeInvalid)
				require.NotContains(t, te.Message, "backend must not run")
				require.NotContains(t, te.Hint, "backend must not run")
			})
		}
	}
}

func TestListMarketplaceOfferingsQueryValidation(t *testing.T) {
	// The backend requires a 1-500 char query; reject locally so the caller gets an
	// actionable error and the backend is never reached.
	svc := New(&backend.Fake{Err: status.Error(codes.Internal, "backend must not run")})
	ctx := testCtx()

	for _, tc := range []struct {
		name  string
		query string
	}{
		{"empty", ""},
		{"whitespace", "  \t\n "},
		{"too_long", strings.Repeat("a", maxMarketplaceQueryLen+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.ListMarketplaceOfferings(ctx, tc.query)
			te := requireToolErr(t, err, toolerr.CodeInvalid)
			require.NotContains(t, te.Message, "backend must not run")
		})
	}

	t.Run("max_length_is_accepted_and_trimmed", func(t *testing.T) {
		ok := New(&backend.Fake{})
		_, err := ok.ListMarketplaceOfferings(ctx, "  "+strings.Repeat("a", maxMarketplaceQueryLen)+"  ")
		require.NoError(t, err)
	})
}

func TestGetOrganizationRequiresMembership(t *testing.T) {
	fake := &backend.Fake{}
	svc := New(fake)
	id := uuid.NewString()

	te := requireToolErr(t, errOnly(svc.GetOrganization(testCtx(), id)), toolerr.CodeNotFound)
	require.NotContains(t, te.Message, "backend")
	require.Equal(t, 0, fake.GetOrganizationCalls)
}

func TestServiceRequiresIdentity(t *testing.T) {
	fake := &backend.Fake{
		VMs: []backend.VMSummary{{ID: uuid.NewString(), Name: "web"}},
	}
	svc := New(fake)
	te := requireToolErr(t, errOnly(svc.GetVirtualMachine(context.Background(), fake.VMs[0].ID)), toolerr.CodeUnauthenticated)
	require.Equal(t, 0, fake.GetVirtualMachineCalls)
	require.NotContains(t, te.Message, "backend")
}

func TestGetVirtualMachineUnlistedDoesNotCallGet(t *testing.T) {
	fake := &backend.Fake{}
	svc := New(fake)
	te := requireToolErr(t, errOnly(svc.GetVirtualMachine(testCtx(), uuid.NewString())), toolerr.CodeNotFound)
	require.Equal(t, 0, fake.GetVirtualMachineCalls)
	require.NotContains(t, te.Message, "backend")
}

func TestGetOrganizationPinnedRejectsOtherID(t *testing.T) {
	pin := uuid.NewString()
	other := uuid.NewString()
	fake := &backend.Fake{
		Orgs: []backend.OrganizationSummary{{ID: other, Name: "other"}},
	}
	svc := NewWithOrganization(fake, pin)
	_ = requireToolErr(t, errOnly(svc.GetOrganization(testCtx(), other)), toolerr.CodeNotFound)
	require.Equal(t, 0, fake.GetOrganizationCalls)
}

func TestNotFound(t *testing.T) {
	svc := New(&backend.Fake{})
	ctx := testCtx()
	id := uuid.NewString()

	_ = requireToolErr(t, errOnly(svc.GetOrganization(ctx, id)), toolerr.CodeNotFound)
	_ = requireToolErr(t, errOnly(svc.GetVirtualMachine(ctx, id)), toolerr.CodeNotFound)
	_ = requireToolErr(t, errOnly(svc.GetFirewallRuleSet(ctx, id)), toolerr.CodeNotFound)
	_ = requireToolErr(t, errOnly(svc.GetDNSZone(ctx, id)), toolerr.CodeNotFound)
	_ = requireToolErr(t, errOnly(svc.GetTicket(ctx, id)), toolerr.CodeNotFound)
	_ = requireToolErr(t, errOnly(svc.GetNode(ctx, id)), toolerr.CodeNotFound)
}

func TestEmptyLists(t *testing.T) {
	vmID := uuid.NewString()
	zoneID := uuid.NewString()
	empty := New(&backend.Fake{})
	svc := New(&backend.Fake{
		VMs:   []backend.VMSummary{{ID: vmID, Name: "web"}},
		Zones: []backend.DNSZoneSummary{{ID: zoneID, Name: "example.com"}},
	})
	ctx := testCtx()

	orgs, err := empty.ListOrganizations(ctx)
	require.NoError(t, err)
	require.Empty(t, orgs)

	vms, err := empty.ListVirtualMachines(ctx)
	require.NoError(t, err)
	require.Empty(t, vms)

	snaps, err := svc.ListSnapshots(ctx, vmID)
	require.NoError(t, err)
	require.Empty(t, snaps)

	backups, err := svc.ListBackups(ctx, vmID)
	require.NoError(t, err)
	require.Empty(t, backups)

	rulesets, err := empty.ListFirewallRuleSets(ctx)
	require.NoError(t, err)
	require.Empty(t, rulesets)

	zones, err := empty.ListDNSZones(ctx)
	require.NoError(t, err)
	require.Empty(t, zones)

	records, err := svc.ListDNSRecords(ctx, zoneID)
	require.NoError(t, err)
	require.Empty(t, records)

	tickets, err := empty.ListTickets(ctx)
	require.NoError(t, err)
	require.Empty(t, tickets)

	plans, err := empty.ListPlans(ctx)
	require.NoError(t, err)
	require.Empty(t, plans)

	offerings, err := empty.ListMarketplaceOfferings(ctx, "vps")
	require.NoError(t, err)
	require.Empty(t, offerings)

	nodes, err := empty.ListNodes(ctx)
	require.NoError(t, err)
	require.Empty(t, nodes)

	platforms, err := empty.ListPlatforms(ctx)
	require.NoError(t, err)
	require.Empty(t, platforms)

	regions, err := empty.ListRegions(ctx)
	require.NoError(t, err)
	require.Empty(t, regions)
}

func TestLookupsAndDefaultIdentity(t *testing.T) {
	orgID := uuid.NewString()
	vmID := uuid.NewString()
	org := backend.OrganizationSummary{ID: orgID, Name: "acme", Slug: "acme"}
	vm := backend.VMSummary{ID: vmID, Name: "web", Status: "running", Region: "eu"}
	svc := New(&backend.Fake{
		Orgs: []backend.OrganizationSummary{org},
		VMs:  []backend.VMSummary{vm},
	})
	ctx := testCtx()

	id, err := svc.GetIdentity(ctx)
	require.NoError(t, err)
	require.Equal(t, "sa-1", id.UserID)
	require.True(t, id.IsService)

	gotOrg, err := svc.GetOrganization(ctx, orgID)
	require.NoError(t, err)
	require.Equal(t, org, *gotOrg)

	gotVM, err := svc.GetVirtualMachine(ctx, vmID)
	require.NoError(t, err)
	require.Equal(t, vm, *gotVM)

	orgs, err := svc.ListOrganizations(ctx)
	require.NoError(t, err)
	require.Equal(t, []backend.OrganizationSummary{org}, orgs)

	vms, err := svc.ListVirtualMachines(ctx)
	require.NoError(t, err)
	require.Equal(t, []backend.VMSummary{vm}, vms)
}

func TestMapGRPCStatus(t *testing.T) {
	detail := "raw grpc detail must not leak"
	tests := []struct {
		name string
		code codes.Code
		want toolerr.Code
	}{
		{"unauthenticated", codes.Unauthenticated, toolerr.CodeUnauthenticated},
		{"forbidden", codes.PermissionDenied, toolerr.CodeForbidden},
		{"not_found", codes.NotFound, toolerr.CodeNotFound},
		{"invalid", codes.InvalidArgument, toolerr.CodeInvalid},
		{"unavailable", codes.Unavailable, toolerr.CodeBackend},
		{"internal", codes.Internal, toolerr.CodeBackend},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := New(&backend.Fake{Err: status.Error(tt.code, detail)})
			te := requireToolErr(t, errOnly(svc.ListOrganizations(testCtx())), tt.want)
			require.NotContains(t, te.Message, detail)
			require.NotContains(t, te.Hint, detail)
			require.NotContains(t, te.Error(), detail)
		})
	}
}

func requireToolErr(t *testing.T, err error, code toolerr.Code) toolerr.Error {
	t.Helper()
	require.Error(t, err)
	var te toolerr.Error
	require.ErrorAs(t, err, &te)
	require.Equal(t, code, te.Code)
	return te
}

func errOnly[T any](_ T, err error) error {
	return err
}
