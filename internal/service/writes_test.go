package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func validCreateVM(t *testing.T) backend.CreateVirtualMachineParams {
	t.Helper()
	return backend.CreateVirtualMachineParams{
		Hostname:       "web-1",
		PlanID:         uuid.NewString(),
		RegionID:       uuid.NewString(),
		Distro:         "DISTRO_UBUNTU_24_04",
		SSHKeyIDs:      []string{uuid.NewString()},
		IdempotencyKey: uuid.NewString(),
	}
}

func withCatalog(fake *backend.Fake, in backend.CreateVirtualMachineParams) *backend.Fake {
	fake.MarketplacePlans = []backend.MarketplacePlanSummary{{
		ID:      in.PlanID,
		Regions: []backend.PlanRegionSummary{{RegionID: in.RegionID, City: "Frankfurt", Country: "Germany"}},
	}}
	for _, id := range in.SSHKeyIDs {
		fake.SSHKeys = append(fake.SSHKeys, backend.SSHKeySummary{ID: id, Name: "key"})
	}
	return fake
}

func TestCreateVirtualMachine(t *testing.T) {
	ctx := testCtx()
	in := validCreateVM(t)
	fake := withCatalog(&backend.Fake{}, in)
	svc := New(fake)

	out, err := svc.CreateVirtualMachine(ctx, in)
	require.NoError(t, err)
	require.True(t, out.Success)
	require.NotNil(t, fake.LastCreateVM)
	require.Equal(t, "web-1", fake.LastCreateVM.Hostname)
	require.Equal(t, "DISTRO_UBUNTU_24_04", fake.LastCreateVM.Distro)
	require.Len(t, fake.LastCreateVM.SSHKeyIDs, 1)

	got, err := svc.GetVirtualMachine(ctx, in.IdempotencyKey)
	require.NoError(t, err)
	require.Equal(t, "web-1", got.Name)
}

func TestCreateVirtualMachineMintsIdempotencyKeyWhenOmitted(t *testing.T) {
	ctx := testCtx()
	in := validCreateVM(t)
	in.IdempotencyKey = ""
	fake := withCatalog(&backend.Fake{}, in)
	svc := New(fake)

	_, err := svc.CreateVirtualMachine(ctx, in)
	require.NoError(t, err)
	require.NotNil(t, fake.LastCreateVM)
	minted := fake.LastCreateVM.IdempotencyKey
	require.NoError(t, uuid.Validate(minted))

	in.IdempotencyKey = "  "
	_, err = svc.CreateVirtualMachine(ctx, in)
	require.NoError(t, err)
	require.Equal(t, minted, fake.LastCreateVM.IdempotencyKey)
	require.Equal(t, 2, fake.CreateVirtualMachineCalls)

	in.Hostname = "web-2"
	_, err = svc.CreateVirtualMachine(ctx, in)
	require.NoError(t, err)
	require.NotEqual(t, minted, fake.LastCreateVM.IdempotencyKey)
}

func TestCreateVirtualMachineIdempotencyKeyPassThrough(t *testing.T) {
	ctx := testCtx()
	in := validCreateVM(t)
	want := in.IdempotencyKey
	fake := withCatalog(&backend.Fake{}, in)
	_, err := New(fake).CreateVirtualMachine(ctx, in)
	require.NoError(t, err)
	require.Equal(t, want, fake.LastCreateVM.IdempotencyKey)
}

func TestCreateVirtualMachineReusesKeyAcrossSSHKeyOrder(t *testing.T) {
	ctx := testCtx()
	in := validCreateVM(t)
	in.IdempotencyKey = ""
	a, b := in.SSHKeyIDs[0], uuid.NewString()
	in.SSHKeyIDs = []string{a, b}
	fake := withCatalog(&backend.Fake{}, in)
	svc := New(fake)

	_, err := svc.CreateVirtualMachine(ctx, in)
	require.NoError(t, err)
	first := fake.LastCreateVM.IdempotencyKey

	in.SSHKeyIDs = []string{b, a}
	_, err = svc.CreateVirtualMachine(ctx, in)
	require.NoError(t, err)
	require.Equal(t, first, fake.LastCreateVM.IdempotencyKey)
}

func TestCreateVirtualMachineUnlistedPlanRegionOrKey(t *testing.T) {
	ctx := testCtx()

	t.Run("region_not_offered_by_plan", func(t *testing.T) {
		in := validCreateVM(t)
		fake := withCatalog(&backend.Fake{}, in)
		fake.MarketplacePlans[0].Regions = []backend.PlanRegionSummary{{RegionID: uuid.NewString()}}
		te := requireToolErr(t, errOnly(New(fake).CreateVirtualMachine(ctx, in)), toolerr.CodeNotFound)
		require.Equal(t, 0, fake.CreateVirtualMachineCalls)
		require.NotContains(t, te.Message, "backend")
	})

	t.Run("unknown_plan", func(t *testing.T) {
		in := validCreateVM(t)
		fake := withCatalog(&backend.Fake{}, in)
		fake.MarketplacePlans = nil
		te := requireToolErr(t, errOnly(New(fake).CreateVirtualMachine(ctx, in)), toolerr.CodeNotFound)
		require.Contains(t, te.Hint, "list_marketplace_offerings")
		require.Equal(t, 0, fake.CreateVirtualMachineCalls)
	})

	t.Run("ssh_key_not_in_organization", func(t *testing.T) {
		in := validCreateVM(t)
		fake := withCatalog(&backend.Fake{}, in)
		fake.SSHKeys = []backend.SSHKeySummary{{ID: uuid.NewString(), Name: "someone-else"}}
		te := requireToolErr(t, errOnly(New(fake).CreateVirtualMachine(ctx, in)), toolerr.CodeNotFound)
		require.Contains(t, te.Hint, "list_ssh_keys")
		require.Equal(t, 0, fake.CreateVirtualMachineCalls)
	})
}

func TestCreateVirtualMachineInvalidDistroHintsAtCatalog(t *testing.T) {
	in := validCreateVM(t)
	in.Distro = "UBUNTU"
	te := requireToolErr(t, errOnly(New(&backend.Fake{}).CreateVirtualMachine(testCtx(), in)), toolerr.CodeInvalid)
	require.Contains(t, te.Hint, "list_distros")
}

func TestCreateVirtualMachineDeduplicatesSSHKeys(t *testing.T) {
	ctx := testCtx()
	in := validCreateVM(t)
	key := in.SSHKeyIDs[0]
	other := uuid.NewString()
	in.SSHKeyIDs = []string{key, " " + key + " ", other, key}
	fake := withCatalog(&backend.Fake{}, in)
	fake.SSHKeys = append(fake.SSHKeys, backend.SSHKeySummary{ID: other, Name: "second"})

	_, err := New(fake).CreateVirtualMachine(ctx, in)
	require.NoError(t, err)
	require.Equal(t, []string{key, other}, fake.LastCreateVM.SSHKeyIDs)
}

func TestCreateVirtualMachinePrecheckPermissionHint(t *testing.T) {
	ctx := testCtx()
	in := validCreateVM(t)
	fake := withCatalog(&backend.Fake{Err: status.Error(codes.PermissionDenied, "raw secret")}, in)

	te := requireToolErr(t, errOnly(New(fake).CreateVirtualMachine(ctx, in)), toolerr.CodeForbidden)
	require.Contains(t, te.Hint, "MarketplaceService.GetMarketplacePlan")
	require.NotContains(t, te.Message, "raw secret")
	require.Equal(t, 0, fake.CreateVirtualMachineCalls)

	te = requireToolErr(t, New(fake).requireSSHKeys(ctx, in.SSHKeyIDs), toolerr.CodeForbidden)
	require.Contains(t, te.Hint, "SSHKeyService.ListSSHKeys")
}

func TestCreateVirtualMachineValidation(t *testing.T) {
	ctx := testCtx()
	svc := New(&backend.Fake{Err: status.Error(codes.Internal, "backend must not run")})

	cases := []struct {
		name string
		mut  func(*backend.CreateVirtualMachineParams)
	}{
		{"empty_hostname", func(p *backend.CreateVirtualMachineParams) { p.Hostname = "  " }},
		{"bad_plan", func(p *backend.CreateVirtualMachineParams) { p.PlanID = "not-a-uuid" }},
		{"bad_region", func(p *backend.CreateVirtualMachineParams) { p.RegionID = "" }},
		{"unspecified_distro", func(p *backend.CreateVirtualMachineParams) { p.Distro = "DISTRO_UNSPECIFIED" }},
		{"unknown_distro", func(p *backend.CreateVirtualMachineParams) { p.Distro = "UBUNTU" }},
		{"no_ssh_keys", func(p *backend.CreateVirtualMachineParams) { p.SSHKeyIDs = nil }},
		{"bad_ssh_key", func(p *backend.CreateVirtualMachineParams) { p.SSHKeyIDs = []string{"not-a-uuid"} }},
		{"bad_idempotency", func(p *backend.CreateVirtualMachineParams) { p.IdempotencyKey = "abc" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validCreateVM(t)
			tc.mut(&in)
			te := requireToolErr(t, errOnly(svc.CreateVirtualMachine(ctx, in)), toolerr.CodeInvalid)
			require.NotContains(t, te.Message, "backend must not run")
			require.NotContains(t, te.Message, "password")
		})
	}
}

func TestUpdateVirtualMachinePower(t *testing.T) {
	ctx := testCtx()
	id := uuid.NewString()
	fake := &backend.Fake{VMs: []backend.VMSummary{{ID: id, Name: "web", Status: "STOPPED"}}}
	svc := New(fake)

	got, err := svc.UpdateVirtualMachinePower(ctx, id, "START")
	require.NoError(t, err)
	require.Equal(t, "start", got.Status)

	_ = requireToolErr(t, errOnly(svc.UpdateVirtualMachinePower(ctx, id, "restart")), toolerr.CodeInvalid)
	_ = requireToolErr(t, errOnly(svc.UpdateVirtualMachinePower(ctx, "not-a-uuid", "start")), toolerr.CodeInvalid)
	unknown := uuid.NewString()
	_ = requireToolErr(t, errOnly(svc.UpdateVirtualMachinePower(ctx, unknown, "start")), toolerr.CodeNotFound)
	require.Equal(t, 1, fake.UpdatePowerCalls)
}

func TestDeleteVirtualMachine(t *testing.T) {
	ctx := testCtx()
	id := uuid.NewString()
	fake := &backend.Fake{VMs: []backend.VMSummary{{ID: id, Name: "web", Status: "RUNNING"}}}
	svc := New(fake)

	got, err := svc.DeleteVirtualMachine(ctx, " "+id+" ")
	require.NoError(t, err)
	require.True(t, got.Success)
	require.Equal(t, id, fake.LastDeleteVMID)
	require.Empty(t, fake.VMs)

	// A repeat finds no VM, so the backend delete is not called again.
	_ = requireToolErr(t, errOnly(svc.DeleteVirtualMachine(ctx, id)), toolerr.CodeNotFound)
	require.Equal(t, 1, fake.DeleteVirtualMachineCalls)

	unknown := uuid.NewString()
	_ = requireToolErr(t, errOnly(svc.DeleteVirtualMachine(ctx, unknown)), toolerr.CodeNotFound)
	require.Equal(t, 1, fake.DeleteVirtualMachineCalls)

	blocked := &backend.Fake{Err: status.Error(codes.Internal, "backend must not run")}
	_ = requireToolErr(t, errOnly(New(blocked).DeleteVirtualMachine(ctx, "not-a-uuid")), toolerr.CodeInvalid)
	require.Zero(t, blocked.DeleteVirtualMachineCalls)

	_ = requireToolErr(t, errOnly(New(fake).DeleteVirtualMachine(context.Background(), id)), toolerr.CodeUnauthenticated)
}

func TestCreateDNSZone(t *testing.T) {
	ctx := testCtx()

	t.Run("normalizes_the_name_sent_to_the_backend", func(t *testing.T) {
		tests := []struct {
			in, want string
		}{
			{" Example.COM. ", "example.com"},
			{"sub.example.org", "sub.example.org"},
			{"bücher.example", "xn--bcher-kva.example"},
		}
		for _, tt := range tests {
			fake := &backend.Fake{}
			created, err := New(fake).CreateDNSZone(ctx, tt.in)
			require.NoError(t, err, tt.in)
			require.Equal(t, tt.want, created.Name, tt.in)
			require.Equal(t, tt.want, fake.LastCreateDNSZone, tt.in)
			require.NotEmpty(t, created.ID, tt.in)
			require.Equal(t, 1, fake.CreateDNSZoneCalls, tt.in)
		}
	})

	t.Run("rejects_invalid_names_without_calling_the_backend", func(t *testing.T) {
		for _, in := range []string{
			"", "   ", "@", "localhost", "1.2.3.4", "not a domain", "exa/mple.com",
			"-bad.example.com", "under_score.example.com", "*.example.com",
			strings.Repeat("a", 64) + ".com",
		} {
			fake := &backend.Fake{Err: status.Error(codes.Internal, "backend must not run")}
			_ = requireToolErr(t, errOnly(New(fake).CreateDNSZone(ctx, in)), toolerr.CodeInvalid)
			require.Zero(t, fake.CreateDNSZoneCalls, "%q", in)
		}
	})

	t.Run("already_hosted_maps_to_already_exists", func(t *testing.T) {
		fake := &backend.Fake{Zones: []backend.DNSZoneSummary{{ID: uuid.NewString(), Name: "example.com"}}}
		te := requireToolErr(t, errOnly(New(fake).CreateDNSZone(ctx, "Example.com")), toolerr.CodeAlreadyExists)
		require.Equal(t, "Domain already hosted.", te.Message)
		require.Len(t, fake.Zones, 1)
	})

	t.Run("backend_reason_is_kept_for_invalid_argument", func(t *testing.T) {
		reserved := "this domain is reserved and cannot be hosted"
		fake := &backend.Fake{Err: status.Error(codes.InvalidArgument, reserved)}
		te := requireToolErr(t, errOnly(New(fake).CreateDNSZone(ctx, "example.com")), toolerr.CodeInvalid)
		require.Equal(t, reserved, te.Message)
	})

	t.Run("quota_exhausted_maps_to_failed_precondition", func(t *testing.T) {
		msg := "Quota check failed for 'DNS zones': limit reached."
		fake := &backend.Fake{Err: status.Error(codes.ResourceExhausted, msg)}
		te := requireToolErr(t, errOnly(New(fake).CreateDNSZone(ctx, "example.com")), toolerr.CodeFailedPrecondition)
		require.Equal(t, msg, te.Message)
	})

	t.Run("permission_denied_does_not_leak_backend_text", func(t *testing.T) {
		fake := &backend.Fake{Err: status.Error(codes.PermissionDenied, "raw secret")}
		te := requireToolErr(t, errOnly(New(fake).CreateDNSZone(ctx, "example.com")), toolerr.CodeForbidden)
		require.NotContains(t, te.Message, "raw secret")
	})
}

func TestCreateSnapshotAndTicketAndDNS(t *testing.T) {
	ctx := testCtx()
	fake := &backend.Fake{Err: status.Error(codes.Internal, "backend must not run")}
	blocked := New(fake)

	_ = requireToolErr(t, errOnly(blocked.CreateSnapshot(ctx, "bad", "desc")), toolerr.CodeInvalid)
	_ = requireToolErr(t, errOnly(blocked.CreateTicket(ctx, "short", strings.Repeat("x", 20))), toolerr.CodeInvalid)
	_ = requireToolErr(t, errOnly(blocked.CreateTicket(ctx, strings.Repeat("t", 20), "short")), toolerr.CodeInvalid)
	_ = requireToolErr(t, errOnly(blocked.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID: "bad", Name: "www", Type: "A", Content: "1.2.3.4",
	})), toolerr.CodeInvalid)

	vmID := uuid.NewString()
	zone := uuid.NewString()
	fake.Err = nil
	fake.VMs = []backend.VMSummary{{ID: vmID, Name: "web", Capabilities: []string{backend.CapabilitySnapshots}}}
	fake.Zones = []backend.DNSZoneSummary{{ID: zone, Name: "example.com"}}
	svc := New(fake)
	snap, err := svc.CreateSnapshot(ctx, vmID, " nightly ")
	require.NoError(t, err)
	require.True(t, snap.Success)

	unlisted := uuid.NewString()
	_ = requireToolErr(t, errOnly(svc.CreateSnapshot(ctx, unlisted, "x")), toolerr.CodeNotFound)
	require.Equal(t, 1, fake.CreateSnapshotCalls)

	rec, err := svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID:  zone,
		Name:    "www",
		Type:    "aaaa",
		Content: "2001:db8::1",
		TTL:     300,
	})
	require.NoError(t, err)
	require.Equal(t, "AAAA", rec.Type)
	require.Equal(t, "www", rec.Name)

	_ = requireToolErr(t, errOnly(svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID: uuid.NewString(), Name: "www", Type: "FOO", Content: "1.2.3.4",
	})), toolerr.CodeInvalid)
	_ = requireToolErr(t, errOnly(svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID: uuid.NewString(), Name: "www", Type: "A", Content: "",
	})), toolerr.CodeInvalid)
	_ = requireToolErr(t, errOnly(svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID: uuid.NewString(), Name: "www", Type: "A", Content: "1.2.3.4", TTL: -1,
	})), toolerr.CodeInvalid)
	_ = requireToolErr(t, errOnly(svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID: uuid.NewString(), Name: "www", Type: "A", Content: "not-an-ip",
	})), toolerr.CodeInvalid)
	_ = requireToolErr(t, errOnly(svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID: uuid.NewString(), Name: "www", Type: "NS", Content: "ns1.example.com",
	})), toolerr.CodeInvalid)

	_ = requireToolErr(t, errOnly(svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID: unlisted, Name: "www", Type: "A", Content: "1.2.3.4", TTL: 300,
	})), toolerr.CodeNotFound)
	require.Equal(t, 1, fake.CreateDNSRecordCalls)

	first, err := svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID: zone, Name: "www", Type: "A", Content: "1.2.3.4", TTL: 300,
	})
	require.NoError(t, err)
	require.Equal(t, "1.2.3.4", first.Content)
	_ = requireToolErr(t, errOnly(svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID: zone, Name: "www", Type: "A", Content: "9.9.9.9",
	})), toolerr.CodeInvalid)
	over, err := svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
		ZoneID: zone, Name: "www", Type: "A", Content: "9.9.9.9", AllowOverwrite: true,
	})
	require.NoError(t, err)
	require.Equal(t, "9.9.9.9", over.Content)

	ticket, err := svc.CreateTicket(ctx, "Need help with VM", "The instance will not boot after snapshot restore.")
	require.NoError(t, err)
	require.Equal(t, "ticket-1", ticket.ID)
	require.Equal(t, "Need help with VM", ticket.Subject)
}

func TestWriteBackendErrorMapping(t *testing.T) {
	ctx := testCtx()
	in := validCreateVM(t)
	svc := New(withCatalog(&backend.Fake{Err: status.Error(codes.PermissionDenied, "raw secret")}, in))
	te := requireToolErr(t, errOnly(svc.CreateVirtualMachine(ctx, in)), toolerr.CodeForbidden)
	require.NotContains(t, te.Message, "raw secret")
}

func TestCreateSnapshotRequiresCapability(t *testing.T) {
	ctx := testCtx()
	vmID := uuid.NewString()
	fake := &backend.Fake{VMs: []backend.VMSummary{{ID: vmID, Name: "web", Capabilities: []string{backend.CapabilityGuestFirewall}}}}
	svc := New(fake)

	te := requireToolErr(t, errOnly(svc.CreateSnapshot(ctx, vmID, "x")), toolerr.CodeFailedPrecondition)
	require.Equal(t, "Snapshots are not supported for this virtual machine", te.Message)
	require.Contains(t, te.Hint, "capabilities")
	require.Zero(t, fake.CreateSnapshotCalls, "backend must not be called")
}
