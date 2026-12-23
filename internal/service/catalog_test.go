package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func TestListDistrosAndSSHKeys(t *testing.T) {
	ctx := testCtx()
	fake := &backend.Fake{
		Distros: []backend.DistroSummary{{Distro: "DISTRO_UBUNTU_24_04", Label: "Ubuntu 24.04 LTS", IsDefault: true}},
		SSHKeys: []backend.SSHKeySummary{{ID: uuid.NewString(), Name: "laptop", KeyType: "ed25519"}},
	}
	svc := New(fake)

	distros, err := svc.ListDistros(ctx)
	require.NoError(t, err)
	require.Equal(t, fake.Distros, distros)

	keys, err := svc.ListSSHKeys(ctx)
	require.NoError(t, err)
	require.Equal(t, fake.SSHKeys, keys)

	empty := New(&backend.Fake{})
	distros, err = empty.ListDistros(ctx)
	require.NoError(t, err)
	require.Empty(t, distros)
}

func TestCatalogReadsRequireAuthentication(t *testing.T) {
	svc := New(&backend.Fake{})
	anon := context.Background()

	_ = requireToolErr(t, errOnly(svc.ListDistros(anon)), toolerr.CodeUnauthenticated)
	_ = requireToolErr(t, errOnly(svc.ListSSHKeys(anon)), toolerr.CodeUnauthenticated)
	_ = requireToolErr(t, errOnly(svc.GetMarketplacePlan(anon, uuid.NewString())), toolerr.CodeUnauthenticated)
}

func TestGetMarketplacePlan(t *testing.T) {
	ctx := testCtx()
	planID := uuid.NewString()
	regionID := uuid.NewString()
	fake := &backend.Fake{MarketplacePlans: []backend.MarketplacePlanSummary{{
		ID:      planID,
		Code:    "SC-GC-2C-4G-40",
		Regions: []backend.PlanRegionSummary{{RegionID: regionID, City: "Frankfurt", Country: "Germany"}},
	}}}
	svc := New(fake)

	got, err := svc.GetMarketplacePlan(ctx, " "+planID+" ")
	require.NoError(t, err)
	require.Equal(t, planID, got.ID)
	require.Equal(t, regionID, got.Regions[0].RegionID)

	_ = requireToolErr(t, errOnly(svc.GetMarketplacePlan(ctx, "not-a-uuid")), toolerr.CodeInvalid)
	_ = requireToolErr(t, errOnly(svc.GetMarketplacePlan(ctx, uuid.NewString())), toolerr.CodeNotFound)

	// Validation runs before the backend is contacted.
	blocked := New(&backend.Fake{Err: status.Error(codes.Internal, "backend must not run")})
	te := requireToolErr(t, errOnly(blocked.GetMarketplacePlan(ctx, "")), toolerr.CodeInvalid)
	require.NotContains(t, te.Message, "backend must not run")
}
