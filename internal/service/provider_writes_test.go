package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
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

func TestCreatePlanClonesTemplate(t *testing.T) {
	planID := "11111111-1111-1111-1111-111111111111"
	regionID := "22222222-2222-2222-2222-222222222222"
	nodeID := "33333333-3333-3333-3333-333333333333"
	fake := &backend.Fake{
		TemplatePlans: []backend.TemplatePlanSummary{{ID: planID, Name: "Shared", Code: "SC-GC", Currency: "EUR"}},
		Regions:       []backend.RegionSummary{{ID: regionID, Name: "Frankfurt"}},
		Nodes:         []backend.NodeSummary{{ID: nodeID, Name: "pve"}},
	}
	svc := New(fake)
	out, err := svc.CreatePlan(testCtx(), backend.CreatePlanParams{
		TemplatePlanID: planID,
		RegionID:       regionID,
		NodeIDs:        []string{nodeID, " " + nodeID, ""},
		Currency:       "eur",
	})
	require.NoError(t, err)
	require.True(t, out.Success)
	require.Equal(t, "EUR", fake.LastCreatePlan.Currency)
	require.Equal(t, []string{nodeID}, fake.LastCreatePlan.NodeIDs)
	require.Equal(t, planID, fake.LastCreatePlan.TemplatePlanID)
}

func TestCreatePlanRejectsUnknownTemplateAndBadCurrency(t *testing.T) {
	regionID := "22222222-2222-2222-2222-222222222222"
	nodeID := "33333333-3333-3333-3333-333333333333"
	svc := New(&backend.Fake{
		Regions: []backend.RegionSummary{{ID: regionID, Name: "Frankfurt"}},
		Nodes:   []backend.NodeSummary{{ID: nodeID, Name: "pve"}},
	})
	_, err := svc.CreatePlan(testCtx(), backend.CreatePlanParams{
		TemplatePlanID: "11111111-1111-1111-1111-111111111111",
		RegionID:       regionID,
		NodeIDs:        []string{nodeID},
		Currency:       "EUR",
	})
	require.Equal(t, toolerr.CodeNotFound, toolerr.Map(err).Code)

	svc = New(&backend.Fake{
		TemplatePlans: []backend.TemplatePlanSummary{{ID: "11111111-1111-1111-1111-111111111111"}},
		Regions:       []backend.RegionSummary{{ID: regionID}},
		Nodes:         []backend.NodeSummary{{ID: nodeID}},
	})
	_, err = svc.CreatePlan(testCtx(), backend.CreatePlanParams{
		TemplatePlanID: "11111111-1111-1111-1111-111111111111",
		RegionID:       regionID,
		NodeIDs:        []string{nodeID},
		Currency:       "EURO",
	})
	require.Equal(t, toolerr.CodeInvalid, toolerr.Map(err).Code)
}

func TestCreatePlanRejectsMismatchedCurrency(t *testing.T) {
	planID := "11111111-1111-1111-1111-111111111111"
	regionID := "22222222-2222-2222-2222-222222222222"
	nodeID := "33333333-3333-3333-3333-333333333333"
	fake := &backend.Fake{
		TemplatePlans: []backend.TemplatePlanSummary{{ID: planID, Currency: "USD"}},
		Regions:       []backend.RegionSummary{{ID: regionID}},
		Nodes:         []backend.NodeSummary{{ID: nodeID}},
	}
	svc := New(fake)
	_, err := svc.CreatePlan(testCtx(), backend.CreatePlanParams{
		TemplatePlanID: planID,
		RegionID:       regionID,
		NodeIDs:        []string{nodeID},
		Currency:       "EUR",
	})
	require.Equal(t, toolerr.CodeInvalid, toolerr.Map(err).Code)
	require.Nil(t, fake.LastCreatePlan)
}

func TestListTemplatePlansFiltersByCode(t *testing.T) {
	svc := New(&backend.Fake{TemplatePlans: []backend.TemplatePlanSummary{
		{ID: "11111111-1111-1111-1111-111111111111", Code: "SC-GC-1C-1G-20"},
		{ID: "22222222-2222-2222-2222-222222222222", Code: "SC-GC-1C-2G-40"},
	}})
	all, err := svc.ListTemplatePlans(testCtx(), "")
	require.NoError(t, err)
	require.Len(t, all, 2)
	filtered, err := svc.ListTemplatePlans(testCtx(), " sc-gc-1c-1g-20 ")
	require.NoError(t, err)
	require.Len(t, filtered, 1)
	require.Equal(t, "SC-GC-1C-1G-20", filtered[0].Code)
}
