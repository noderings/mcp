package service

import (
	"testing"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
	"github.com/stretchr/testify/require"
)

func TestListPrefixesEmptyNetworkIDTellsCallerToListNetworks(t *testing.T) {
	svc := New(&backend.Fake{})
	_, err := svc.ListPrefixes(testCtx(), "")
	require.Error(t, err)
	got := toolerr.Map(err)
	require.Equal(t, toolerr.CodeInvalid, got.Code)
	require.Contains(t, got.Hint, "list_networks")
	require.Contains(t, got.Hint, "list_prefixes")
}

func TestCreatePrefixRejectsGatewayOutsideCIDR(t *testing.T) {
	svc := New(&backend.Fake{
		Networks: []backend.NetworkSummary{{ID: "11111111-1111-1111-1111-111111111111", Name: "net"}},
	})
	_, err := svc.CreatePrefix(testCtx(), backend.CreatePrefixParams{
		NetworkID: "11111111-1111-1111-1111-111111111111",
		CIDR:      "10.0.0.0/24",
		Gateway:   "192.168.1.1",
	})
	require.Error(t, err)
	require.Equal(t, toolerr.CodeInvalid, toolerr.Map(err).Code)
}

func TestCreatePrefixRequiresNetworkID(t *testing.T) {
	svc := New(&backend.Fake{})
	_, err := svc.CreatePrefix(testCtx(), backend.CreatePrefixParams{CIDR: "10.0.0.0/24"})
	require.Error(t, err)
	got := toolerr.Map(err)
	require.Equal(t, toolerr.CodeInvalid, got.Code)
	require.Contains(t, got.Message, "network_id")
}

func TestCreatePrefixRequiresIPv6AssignmentLength(t *testing.T) {
	networkID := "11111111-1111-1111-1111-111111111111"
	svc := New(&backend.Fake{
		Networks: []backend.NetworkSummary{{ID: networkID, Name: "net"}},
	})
	_, err := svc.CreatePrefix(testCtx(), backend.CreatePrefixParams{NetworkID: networkID, CIDR: "2001:db8::/48"})
	require.Error(t, err)
	require.Equal(t, toolerr.CodeInvalid, toolerr.Map(err).Code)
	_, err = svc.CreatePrefix(testCtx(), backend.CreatePrefixParams{
		NetworkID: networkID, CIDR: "2001:db8::/48", VMAssignmentPrefixLength: 64,
	})
	require.NoError(t, err)
}

func TestCreateVMTemplateRejectsBadUUID(t *testing.T) {
	svc := New(&backend.Fake{})
	_, err := svc.CreateVMTemplate(testCtx(), backend.CreateVMTemplateParams{
		Name: "ubuntu", Distro: "DISTRO_UBUNTU_24_04", TemplateID: 100, NodeID: "not-a-uuid",
	})
	require.Error(t, err)
	require.Equal(t, toolerr.CodeInvalid, toolerr.Map(err).Code)
}

func TestAddReservedIPInsidePrefix(t *testing.T) {
	prefixID := "33333333-3333-3333-3333-333333333333"
	fake := &backend.Fake{Prefixes: []backend.PrefixSummary{{ID: prefixID, CIDR: "10.1.0.0/24"}}}
	svc := New(fake)
	out, err := svc.AddReservedIP(testCtx(), prefixID, "10.1.0.10")
	require.NoError(t, err)
	require.True(t, out.Success)
	_, err = svc.AddReservedIP(testCtx(), prefixID, "10.2.0.10")
	require.Equal(t, toolerr.CodeInvalid, toolerr.Map(err).Code)
}
