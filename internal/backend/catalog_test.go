package backend

import (
	"context"
	"testing"
	"time"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"github.com/stretchr/testify/require"
)

func TestGRPCListDistrosMapsEnumNames(t *testing.T) {
	c := &grpcClient{
		timeout: time.Second,
		metadata: stubMetadata{distros: []*protov1.DistroCatalogEntry{
			{Distro: protov1.Distro_DISTRO_UBUNTU_24_04, Family: "ubuntu", Name: "Ubuntu", Version: "24.04 LTS", Label: "Ubuntu 24.04 LTS", IsDefault: true},
			{Distro: protov1.Distro_DISTRO_UNSPECIFIED, Label: "skipped"},
			{Distro: protov1.Distro_DISTRO_DEBIAN_12, Family: "debian", Name: "Debian", Version: "12", Label: "Debian 12"},
		}},
	}
	got, err := c.ListDistros(context.Background())
	require.NoError(t, err)
	require.Equal(t, []DistroSummary{
		{Distro: "DISTRO_UBUNTU_24_04", Family: "ubuntu", Name: "Ubuntu", Version: "24.04 LTS", Label: "Ubuntu 24.04 LTS", IsDefault: true},
		{Distro: "DISTRO_DEBIAN_12", Family: "debian", Name: "Debian", Version: "12", Label: "Debian 12"},
	}, got)

	// Every catalog name must be accepted by the create-VM distro validation.
	for _, d := range got {
		_, ok := CanonicalDistro(d.Distro)
		require.True(t, ok, d.Distro)
	}
}

func TestMapSSHKeysOmitsPublicKey(t *testing.T) {
	got := mapSSHKeys([]*protov1.SSHKey{{
		Id:          "11111111-1111-1111-1111-111111111111",
		Name:        "laptop",
		KeyType:     "ed25519",
		Fingerprint: "SHA256:abc",
		PublicKey:   "ssh-ed25519 AAAA-secret-material",
	}})
	require.Equal(t, []SSHKeySummary{{
		ID: "11111111-1111-1111-1111-111111111111", Name: "laptop", KeyType: "ed25519", Fingerprint: "SHA256:abc",
	}}, got)
}

func TestMapMarketplaceResultCarriesPlanAndRegionIDs(t *testing.T) {
	got := mapMarketplaceResult(&protov1.MarketplaceSearchResult{
		PlanId:           "plan-1",
		PlanCode:         "SC-GC-2C-4G-40",
		OrganizationName: "Acme Cloud",
		RegionId:         "region-1",
		RegionCity:       "Frankfurt",
		RegionCountry:    "Germany",
		Vcpus:            2,
		RamGb:            4,
		DiskGb:           40,
	})
	require.Equal(t, MarketplaceOfferingSummary{
		ID: "plan-1", Name: "SC-GC-2C-4G-40", Provider: "Acme Cloud",
		RegionID: "region-1", Region: "Frankfurt, Germany", VCPUs: 2, RAMGB: 4, DiskGB: 40,
	}, got)
}

func TestMapMarketplacePlanListsRegions(t *testing.T) {
	got := mapMarketplacePlan(&protov1.GetMarketplacePlanResponse{
		PlanId:           "plan-1",
		PlanCode:         "SC-GC-2C-4G-40",
		OrganizationName: "Acme Cloud",
		PlanRegions: []*protov1.PlanRegion{
			{RegionId: "region-1", City: "Frankfurt", Country: "Germany"},
		},
	})
	require.Equal(t, "plan-1", got.ID)
	require.Equal(t, []PlanRegionSummary{{RegionID: "region-1", City: "Frankfurt", Country: "Germany"}}, got.Regions)

	empty := mapMarketplacePlan(&protov1.GetMarketplacePlanResponse{PlanId: "plan-2"})
	require.NotNil(t, empty.Regions, "regions must serialize as [] not null")
}
