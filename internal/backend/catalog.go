package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Gateway paths for the catalog reads (match backend google.api.http annotations).
const (
	pathDistros         = "/v1/distros"
	pathSSHKeys         = "/v1/ssh-keys"
	pathMarketplacePlan = "/v1/marketplace/plans/%s"
)

func mapMarketplaceResult(r *protov1.MarketplaceSearchResult) MarketplaceOfferingSummary {
	name := r.GetPlanCode()
	if name == "" {
		name = r.GetOrganizationName()
	}
	return MarketplaceOfferingSummary{
		ID:       r.GetPlanId(),
		Name:     name,
		Provider: r.GetOrganizationName(),
		RegionID: r.GetRegionId(),
		Region:   formatLocation(r.GetRegionCity(), r.GetRegionCountry()),
		VCPUs:    r.GetVcpus(),
		RAMGB:    r.GetRamGb(),
		DiskGB:   r.GetDiskGb(),
	}
}

func mapMarketplacePlan(p *protov1.GetMarketplacePlanResponse) MarketplacePlanSummary {
	regions := make([]PlanRegionSummary, 0, len(p.GetPlanRegions()))
	for _, r := range p.GetPlanRegions() {
		regions = append(regions, PlanRegionSummary{
			RegionID: r.GetRegionId(),
			City:     r.GetCity(),
			Country:  r.GetCountry(),
		})
	}
	return MarketplacePlanSummary{
		ID:       p.GetPlanId(),
		Code:     p.GetPlanCode(),
		Provider: p.GetOrganizationName(),
		VCPUs:    p.GetVcpus(),
		RAMGB:    p.GetRamGb(),
		DiskGB:   p.GetDiskGb(),
		Regions:  regions,
	}
}

func mapDistros(entries []*protov1.DistroCatalogEntry) []DistroSummary {
	out := make([]DistroSummary, 0, len(entries))
	for _, e := range entries {
		if e.GetDistro() == protov1.Distro_DISTRO_UNSPECIFIED {
			continue
		}
		out = append(out, DistroSummary{
			Distro:    e.GetDistro().String(),
			Family:    e.GetFamily(),
			Name:      e.GetName(),
			Version:   e.GetVersion(),
			Label:     e.GetLabel(),
			IsDefault: e.GetIsDefault(),
		})
	}
	return out
}

// mapSSHKeys drops the public key: the model only needs the UUID to attach a key.
func mapSSHKeys(keys []*protov1.SSHKey) []SSHKeySummary {
	out := make([]SSHKeySummary, 0, len(keys))
	for _, k := range keys {
		out = append(out, SSHKeySummary{
			ID:          k.GetId(),
			Name:        k.GetName(),
			KeyType:     k.GetKeyType(),
			Fingerprint: k.GetFingerprint(),
		})
	}
	return out
}

func formatLocation(city, country string) string {
	city, country = strings.TrimSpace(city), strings.TrimSpace(country)
	switch {
	case city != "" && country != "":
		return city + ", " + country
	case city != "":
		return city
	default:
		return country
	}
}

// --- gRPC ---

func (c *grpcClient) GetMarketplacePlan(ctx context.Context, planID string) (*MarketplacePlanSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.marketplace.GetMarketplacePlan(ctx, &protov1.GetMarketplacePlanRequest{PlanId: planID})
	if err != nil {
		return nil, err
	}
	out := mapMarketplacePlan(resp)
	return &out, nil
}

func (c *grpcClient) ListDistros(ctx context.Context) ([]DistroSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.metadata.ListDistros(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	return mapDistros(resp.GetDistros()), nil
}

func (c *grpcClient) ListSSHKeys(ctx context.Context) ([]SSHKeySummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]SSHKeySummary, int32, error) {
		resp, err := c.sshKeys.ListSSHKeys(ctx, &protov1.ListSSHKeysRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		return mapSSHKeys(resp.GetSshKeys()), resp.GetTotalCount(), nil
	})
}

// --- HTTP gateway ---

func (c *httpClient) GetMarketplacePlan(ctx context.Context, planID string) (*MarketplacePlanSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	var resp protov1.GetMarketplacePlanResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathMarketplacePlan, url.PathEscape(planID)), nil, &resp); err != nil {
		return nil, err
	}
	out := mapMarketplacePlan(&resp)
	return &out, nil
}

func (c *httpClient) ListDistros(ctx context.Context) ([]DistroSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	var resp protov1.ListDistrosResponse
	if err := c.do(ctx, http.MethodGet, pathDistros, nil, &resp); err != nil {
		return nil, err
	}
	return mapDistros(resp.GetDistros()), nil
}

func (c *httpClient) ListSSHKeys(ctx context.Context) ([]SSHKeySummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]SSHKeySummary, int32, error) {
		var resp protov1.ListSSHKeysResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathSSHKeys, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		return mapSSHKeys(resp.GetSshKeys()), resp.GetTotalCount(), nil
	})
}
