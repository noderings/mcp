package backend

import (
	"strings"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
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
