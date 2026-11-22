package backend

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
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

func newCatalogHTTPClient(t *testing.T, handler http.HandlerFunc) Client {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	c, err := Dial(context.Background(), DialOptions{
		HTTPURL:     ts.URL,
		TokenSource: staticToken("sa-jwt"),
		Timeout:     time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestHTTPListDistros(t *testing.T) {
	c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/v1/distros", r.URL.Path)
		require.Equal(t, "Bearer sa-jwt", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"distros":[
			{"distro":"DISTRO_UBUNTU_24_04","family":"ubuntu","name":"Ubuntu","version":"24.04 LTS","label":"Ubuntu 24.04 LTS","isDefault":true},
			{"distro":"DISTRO_UNSPECIFIED","label":"skipped"}]}`)
	})

	got, err := c.ListDistros(context.Background())
	require.NoError(t, err)
	require.Equal(t, []DistroSummary{
		{Distro: "DISTRO_UBUNTU_24_04", Family: "ubuntu", Name: "Ubuntu", Version: "24.04 LTS", Label: "Ubuntu 24.04 LTS", IsDefault: true},
	}, got)
}

func TestHTTPListSSHKeysPaginatesAndOmitsPublicKey(t *testing.T) {
	c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/v1/ssh-keys", r.URL.Path)
		require.Equal(t, "100", r.URL.Query().Get("pageSize"))
		require.Equal(t, "0", r.URL.Query().Get("page"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"sshKeys":[{"id":"k1","name":"laptop","keyType":"ed25519","fingerprint":"SHA256:abc","publicKey":"ssh-ed25519 AAAA-secret"}],"totalCount":1}`)
	})

	got, err := c.ListSSHKeys(context.Background())
	require.NoError(t, err)
	require.Equal(t, []SSHKeySummary{{ID: "k1", Name: "laptop", KeyType: "ed25519", Fingerprint: "SHA256:abc"}}, got)
}

func TestHTTPGetMarketplacePlan(t *testing.T) {
	const planID = "11111111-1111-1111-1111-111111111111"
	c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/v1/marketplace/plans/"+planID, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"planId":"`+planID+`","planCode":"SC-GC-2C-4G-40","organizationName":"Acme Cloud","vcpus":2,"ramGb":4,"diskGb":40,
			"planRegions":[{"regionId":"region-1","city":"Frankfurt","country":"Germany"}]}`)
	})

	got, err := c.GetMarketplacePlan(context.Background(), planID)
	require.NoError(t, err)
	require.Equal(t, &MarketplacePlanSummary{
		ID: planID, Code: "SC-GC-2C-4G-40", Provider: "Acme Cloud", VCPUs: 2, RAMGB: 4, DiskGB: 40,
		Regions: []PlanRegionSummary{{RegionID: "region-1", City: "Frankfurt", Country: "Germany"}},
	}, got)
}

func TestHTTPListMarketplaceOfferingsCarriesRegionID(t *testing.T) {
	var filters []string
	c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v1/marketplace/search", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var req protov1.SearchMarketplaceRequest
		require.NoError(t, protojson.Unmarshal(body, &req))
		filters = append(filters, req.GetFilterBillingType().String())
		w.Header().Set("Content-Type", "application/json")
		switch req.GetFilterBillingType() {
		case protov1.BillingType_BILLING_TYPE_USAGE:
			_, _ = io.WriteString(w, `{"results":[{"planId":"plan-usage","planCode":"usage-2c","organizationName":"Acme Cloud","regionId":"region-1","regionCity":"Frankfurt","regionCountry":"Germany","vcpus":2,"ramGb":4,"diskGb":40,"billingType":"BILLING_TYPE_USAGE","planPrice":{"currency":"USD","unitAmount":"0.02","billingPeriod":"BILLING_PERIOD_HOUR"}}],"totalCount":1}`)
		case protov1.BillingType_BILLING_TYPE_SUBSCRIPTION:
			_, _ = io.WriteString(w, `{"results":[{"planId":"plan-fixed","planCode":"fixed-2c","organizationName":"Acme Cloud","regionId":"region-1","regionCity":"Frankfurt","regionCountry":"Germany","vcpus":2,"ramGb":4,"diskGb":40,"billingType":"BILLING_TYPE_SUBSCRIPTION","planPrice":{"currency":"EUR","unitAmount":"12.00","billingPeriod":"BILLING_PERIOD_MONTH"}}],"totalCount":1}`)
		default:
			t.Fatalf("missing billing filter: %s", req.GetFilterBillingType())
		}
	})

	got, err := c.ListMarketplaceOfferings(context.Background(), "vps")
	require.NoError(t, err)
	require.Equal(t, []string{"BILLING_TYPE_USAGE", "BILLING_TYPE_SUBSCRIPTION"}, filters)
	require.Equal(t, []MarketplaceOfferingSummary{{
		ID: "plan-usage", Name: "usage-2c", Provider: "Acme Cloud",
		RegionID: "region-1", Region: "Frankfurt, Germany", VCPUs: 2, RAMGB: 4, DiskGB: 40,
		BillingType: "usage", Price: "0.02", Currency: "USD", BillingPeriod: "hour",
	}, {
		ID: "plan-fixed", Name: "fixed-2c", Provider: "Acme Cloud",
		RegionID: "region-1", Region: "Frankfurt, Germany", VCPUs: 2, RAMGB: 4, DiskGB: 40,
		BillingType: "subscription", Price: "12.00", Currency: "EUR", BillingPeriod: "month",
	}}, got)
}
