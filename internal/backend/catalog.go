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
	price := r.GetPlanPrice()
	return MarketplaceOfferingSummary{
		ID:            r.GetPlanId(),
		Name:          name,
		Provider:      r.GetOrganizationName(),
		RegionID:      r.GetRegionId(),
		Region:        formatLocation(r.GetRegionCity(), r.GetRegionCountry()),
		VCPUs:         r.GetVcpus(),
		RAMGB:         r.GetRamGb(),
		DiskGB:        r.GetDiskGb(),
		BillingType:   billingTypeLabel(r.GetBillingType()),
		Price:         price.GetUnitAmount(),
		Currency:      price.GetCurrency(),
		BillingPeriod: billingPeriodLabel(price.GetBillingPeriod()),
	}
}

func mapCreateVirtualMachine(resp *protov1.CreateVirtualMachineResponse) *CreateVirtualMachineResult {
	if resp == nil {
		return &CreateVirtualMachineResult{}
	}
	out := &CreateVirtualMachineResult{Success: resp.GetSuccess()}
	pay := resp.GetPayment()
	if pay.GetStatus() != protov1.VirtualMachinePurchasePaymentStatus_VIRTUAL_MACHINE_PURCHASE_PAYMENT_STATUS_REQUIRES_ACTION {
		return out
	}
	out.Status = "requires_action"
	out.Amount = pay.GetAmount()
	out.Currency = pay.GetCurrency()
	out.ConfirmationURL = pay.GetConfirmationUrl()
	return out
}

func billingTypeLabel(bt protov1.BillingType) string {
	switch bt {
	case protov1.BillingType_BILLING_TYPE_USAGE:
		return "usage"
	case protov1.BillingType_BILLING_TYPE_SUBSCRIPTION:
		return "subscription"
	case protov1.BillingType_BILLING_TYPE_FREE:
		return "free"
	default:
		return ""
	}
}

func billingPeriodLabel(period protov1.BillingPeriod) string {
	switch period {
	case protov1.BillingPeriod_BILLING_PERIOD_HOUR:
		return "hour"
	case protov1.BillingPeriod_BILLING_PERIOD_DAY:
		return "day"
	case protov1.BillingPeriod_BILLING_PERIOD_WEEK:
		return "week"
	case protov1.BillingPeriod_BILLING_PERIOD_MONTH:
		return "month"
	case protov1.BillingPeriod_BILLING_PERIOD_QUARTER:
		return "quarter"
	case protov1.BillingPeriod_BILLING_PERIOD_YEAR:
		return "year"
	default:
		return ""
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
