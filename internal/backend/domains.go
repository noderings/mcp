package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	pathRegistrarSearch     = "/v1/registrar/search"
	pathRegistrarCheck      = "/v1/registrar/check"
	pathRegistrarTLDs       = "/v1/registrar/tlds"
	pathRegistrarOrders     = "/v1/registrar/orders"
	pathRegistrarOrder      = "/v1/registrar/orders/%s"
	pathRegistrarOrderPrice = "/v1/registrar/orders/%s/price"
	pathRegistrarDomains    = "/v1/registrar/domains"
	pathRegistrarDomain     = "/v1/registrar/domains/%s"
	pathRegistrarDomainPart = "/v1/registrar/domains/%s/%s"
	pathRegistrarContacts   = "/v1/registrar/contacts"
	domainEventsPageSize    = int32(100)
	tldPricesPageSize       = int32(1000)
	domainOrderKindRegister = protov1.DomainOrderItemKind_DOMAIN_ORDER_ITEM_KIND_REGISTER
)

// DomainSearchResult is one row of a domain search or availability check.
// Prices are decimal strings in currency, tax exclusive.
type DomainSearchResult struct {
	Name                  string `json:"name"`
	TLD                   string `json:"tld"`
	Availability          string `json:"availability"`
	Reason                string `json:"reason,omitempty"`
	ExactMatch            bool   `json:"exact_match,omitempty"`
	Suggestion            bool   `json:"suggestion,omitempty"`
	Currency              string `json:"currency,omitempty"`
	FirstYearPrice        string `json:"first_year_price,omitempty"`
	RenewalPrice          string `json:"renewal_price,omitempty"`
	TransferPrice         string `json:"transfer_price,omitempty"`
	PrivacyPrice          string `json:"privacy_price,omitempty"`
	PrivacyAllowed        bool   `json:"privacy_allowed,omitempty"`
	IsPromotion           bool   `json:"is_promotion,omitempty"`
	PriceGapWarning       bool   `json:"price_gap_warning,omitempty"`
	Eligibility           string `json:"eligibility,omitempty"`
	EligibilityNote       string `json:"eligibility_note,omitempty"`
	MinYears              int32  `json:"min_years,omitempty"`
	MaxYears              int32  `json:"max_years,omitempty"`
	RequiresExtensionData bool   `json:"requires_extension_data,omitempty"`
	OwnedByCaller         bool   `json:"owned_by_caller,omitempty"`
}

// TLDPrice is one row of the public TLD price list.
type TLDPrice struct {
	TLD               string `json:"tld"`
	Currency          string `json:"currency"`
	RegisterPrice     string `json:"register_price"`
	RenewPrice        string `json:"renew_price"`
	TransferPrice     string `json:"transfer_price,omitempty"`
	RestorePrice      string `json:"restore_price,omitempty"`
	PrivacyPrice      string `json:"privacy_price,omitempty"`
	IsPromotion       bool   `json:"is_promotion,omitempty"`
	Featured          bool   `json:"featured,omitempty"`
	MinYears          int32  `json:"min_years,omitempty"`
	MaxYears          int32  `json:"max_years,omitempty"`
	PrivacyAllowed    bool   `json:"privacy_allowed,omitempty"`
	DNSSECAllowed     bool   `json:"dnssec_allowed,omitempty"`
	TransferSupported bool   `json:"transfer_supported,omitempty"`
	Eligibility       string `json:"eligibility,omitempty"`
	EligibilityNote   string `json:"eligibility_note,omitempty"`
}

// DomainDNSSEC is the DNSSEC state of a registered domain.
type DomainDNSSEC struct {
	Mode       string `json:"mode"`
	Status     string `json:"status,omitempty"`
	DSAtParent bool   `json:"ds_at_parent,omitempty"`
	Allowed    bool   `json:"allowed,omitempty"`
}

// DomainRenewal is the renewal price and next automatic attempt.
type DomainRenewal struct {
	Currency       string `json:"currency,omitempty"`
	RenewalPrice   string `json:"renewal_price,omitempty"`
	PrivacyPrice   string `json:"privacy_price,omitempty"`
	RestorePrice   string `json:"restore_price,omitempty"`
	NextAttemptAt  string `json:"next_attempt_at,omitempty"`
	MaxExtendYears int32  `json:"max_extend_years,omitempty"`
}

// RegisteredDomain is a domain the organization holds. Contact details and
// transfer auth codes are never included.
type RegisteredDomain struct {
	ID                    string         `json:"id"`
	Name                  string         `json:"name"`
	TLD                   string         `json:"tld,omitempty"`
	State                 string         `json:"state"`
	Holds                 []string       `json:"holds,omitempty"`
	RegisteredAt          string         `json:"registered_at,omitempty"`
	ExpiresAt             string         `json:"expires_at,omitempty"`
	RenewBy               string         `json:"renew_by,omitempty"`
	AutoRenew             bool           `json:"auto_renew"`
	TransferLock          bool           `json:"transfer_lock"`
	TransferLockUntil     string         `json:"transfer_lock_until,omitempty"`
	WhoisPrivacy          bool           `json:"whois_privacy"`
	NameserverMode        string         `json:"nameserver_mode,omitempty"`
	Nameservers           []string       `json:"nameservers,omitempty"`
	DNSZoneID             string         `json:"dns_zone_id,omitempty"`
	DNSSEC                *DomainDNSSEC  `json:"dnssec,omitempty"`
	Renewal               *DomainRenewal `json:"renewal,omitempty"`
	VerificationStatus    string         `json:"verification_status,omitempty"`
	RegistrantContactID   string         `json:"registrant_contact_id,omitempty"`
	RegistrantDisplayName string         `json:"registrant_display_name,omitempty"`
	OperationPending      bool           `json:"operation_pending,omitempty"`
}

// ListRegisteredDomainsParams filters ListRegisteredDomains.
type ListRegisteredDomainsParams struct {
	Search         string
	ExpiringSoon   bool
	NeedsAttention bool
}

// DomainEvent is one entry of a domain's activity log. IP addresses and
// structured details are left out.
type DomainEvent struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	ActorType string `json:"actor_type,omitempty"`
	ActorName string `json:"actor_name,omitempty"`
	Summary   string `json:"summary,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// DomainContact is a registrant contact from the address book. Only what a
// model needs to pick one: no phone, street, or extension data.
type DomainContact struct {
	ID            string `json:"id"`
	Label         string `json:"label,omitempty"`
	Kind          string `json:"kind,omitempty"`
	Name          string `json:"name"`
	Organization  string `json:"organization,omitempty"`
	Country       string `json:"country,omitempty"`
	IsDefault     bool   `json:"is_default,omitempty"`
	EmailVerified bool   `json:"email_verified,omitempty"`
	DomainCount   int32  `json:"domain_count,omitempty"`
}

// DomainOrderItem is one line of a domain order.
type DomainOrderItem struct {
	ID                string `json:"id"`
	Kind              string `json:"kind"`
	DomainName        string `json:"domain_name"`
	Years             int32  `json:"years"`
	SellPrice         string `json:"sell_price,omitempty"`
	PrivacyPrice      string `json:"privacy_price,omitempty"`
	RenewalPrice      string `json:"renewal_price,omitempty"`
	TaxAmount         string `json:"tax_amount,omitempty"`
	LineTotal         string `json:"line_total,omitempty"`
	Availability      string `json:"availability,omitempty"`
	UnavailableReason string `json:"unavailable_reason,omitempty"`
	AutoRenew         bool   `json:"auto_renew"`
	WhoisPrivacy      bool   `json:"whois_privacy"`
	State             string `json:"state,omitempty"`
	Stage             string `json:"stage,omitempty"`
	FailureMessage    string `json:"failure_message,omitempty"`
}

// DomainOrder is a domain cart: register or renew items, priced, paid in the portal.
type DomainOrder struct {
	ID             string            `json:"id"`
	State          string            `json:"state"`
	Currency       string            `json:"currency,omitempty"`
	Subtotal       string            `json:"subtotal,omitempty"`
	TaxAmount      string            `json:"tax_amount,omitempty"`
	Total          string            `json:"total,omitempty"`
	QuoteExpiresAt string            `json:"quote_expires_at,omitempty"`
	TermsVersion   string            `json:"terms_version,omitempty"`
	Items          []DomainOrderItem `json:"items"`
	FailureMessage string            `json:"failure_message,omitempty"`
	CompletedAt    string            `json:"completed_at,omitempty"`
}

// DomainQuoteLine is one priced line of a quote.
type DomainQuoteLine struct {
	DomainName        string `json:"domain_name"`
	Kind              string `json:"kind"`
	Years             int32  `json:"years"`
	Description       string `json:"description,omitempty"`
	Subtotal          string `json:"subtotal,omitempty"`
	TaxAmount         string `json:"tax_amount,omitempty"`
	Total             string `json:"total,omitempty"`
	RenewalPrice      string `json:"renewal_price,omitempty"`
	Available         bool   `json:"available"`
	UnavailableReason string `json:"unavailable_reason,omitempty"`
	PriceChanged      bool   `json:"price_changed,omitempty"`
}

// DomainQuote is a live price for an order, with tax when it can be computed.
type DomainQuote struct {
	OrderID                            string            `json:"order_id"`
	Currency                           string            `json:"currency"`
	Lines                              []DomainQuoteLine `json:"lines"`
	Subtotal                           string            `json:"subtotal"`
	TaxAmount                          string            `json:"tax_amount"`
	Total                              string            `json:"total"`
	QuoteExpiresAt                     string            `json:"quote_expires_at,omitempty"`
	TaxRequiresAddress                 bool              `json:"tax_requires_address,omitempty"`
	BillingCountryConfirmationRequired bool              `json:"billing_country_confirmation_required,omitempty"`
	MITConsentRequired                 bool              `json:"mit_consent_required,omitempty"`
	MITConsentText                     string            `json:"mit_consent_text,omitempty"`
	TermsVersion                       string            `json:"terms_version,omitempty"`
	TermsURL                           string            `json:"terms_url,omitempty"`
	State                              string            `json:"state,omitempty"`
}

// CreateDomainOrderParams registers new names (one item per name).
type CreateDomainOrderParams struct {
	Names          []string
	Years          int32
	AutoRenew      *bool
	WhoisPrivacy   *bool
	ContactID      string
	Nameservers    []string // empty = NodeRings DNS
	IdempotencyKey string
}

// RenewDomainParams adds years to a registered domain (creates a renew order).
type RenewDomainParams struct {
	Name           string
	Years          int32
	IdempotencyKey string
}

// SetDomainAutoRenewParams turns automatic renewal on or off.
type SetDomainAutoRenewParams struct {
	Name       string
	AutoRenew  bool
	MITConsent bool
}

// DomainDNSKEY is a DNSKEY record for custom DNSSEC.
type DomainDNSKEY struct {
	Flags     uint32 `json:"flags"`
	Protocol  uint32 `json:"protocol"`
	Algorithm uint32 `json:"algorithm"`
	PublicKey string `json:"public_key"`
}

// DomainDS is a DS record for custom DNSSEC.
type DomainDS struct {
	KeyTag     uint32 `json:"key_tag"`
	Algorithm  uint32 `json:"algorithm"`
	DigestType uint32 `json:"digest_type"`
	Digest     string `json:"digest"`
}

// SetDomainDNSSECParams sets the DNSSEC mode (off, managed, custom).
type SetDomainDNSSECParams struct {
	Name      string
	Mode      string
	DNSKEYs   []DomainDNSKEY
	DSRecords []DomainDS
}

// ErrorReason returns the google.rpc.ErrorInfo reason and metadata carried by
// a backend error, if any. Registrar errors use stable reasons such as
// REAUTH_REQUIRED or DOMAIN_ON_HOLD.
func ErrorReason(err error) (string, map[string]string) {
	st, ok := status.FromError(err)
	if !ok {
		return "", nil
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetReason() != "" {
			return info.GetReason(), info.GetMetadata()
		}
	}
	return "", nil
}

// CanonicalNameserverMode returns the proto enum for "noderings" or "custom".
func CanonicalNameserverMode(mode string) (protov1.DomainNsMode, bool) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "noderings":
		return protov1.DomainNsMode_DOMAIN_NS_MODE_NODERINGS, true
	case "custom":
		return protov1.DomainNsMode_DOMAIN_NS_MODE_CUSTOM, true
	default:
		return protov1.DomainNsMode_DOMAIN_NS_MODE_UNSPECIFIED, false
	}
}

// CanonicalDNSSECMode returns the proto enum for off, managed, or custom.
func CanonicalDNSSECMode(mode string) (protov1.DomainDnssecMode, bool) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "off":
		return protov1.DomainDnssecMode_DOMAIN_DNSSEC_MODE_OFF, true
	case "managed":
		return protov1.DomainDnssecMode_DOMAIN_DNSSEC_MODE_MANAGED, true
	case "custom":
		return protov1.DomainDnssecMode_DOMAIN_DNSSEC_MODE_CUSTOM, true
	default:
		return protov1.DomainDnssecMode_DOMAIN_DNSSEC_MODE_UNSPECIFIED, false
	}
}

// enumWord turns DOMAIN_AVAILABILITY_AVAILABLE into "available". Unspecified
// values become "".
func enumWord(name, prefix string) string {
	w := strings.ToLower(strings.TrimPrefix(name, prefix))
	if w == "unspecified" {
		return ""
	}
	return w
}

func tsString(ts *timestamppb.Timestamp) string {
	if ts == nil || (ts.GetSeconds() == 0 && ts.GetNanos() == 0) {
		return ""
	}
	return ts.AsTime().UTC().Format(time.RFC3339)
}

func mapDomainSearchResults(in []*protov1.DomainSearchResult) []DomainSearchResult {
	out := make([]DomainSearchResult, 0, len(in))
	for _, r := range in {
		if r == nil {
			continue
		}
		out = append(out, DomainSearchResult{
			Name:                  r.GetName(),
			TLD:                   r.GetTld(),
			Availability:          enumWord(r.GetAvailability().String(), "DOMAIN_AVAILABILITY_"),
			Reason:                r.GetReason(),
			ExactMatch:            r.GetExactMatch(),
			Suggestion:            r.GetSuggestion(),
			Currency:              r.GetCurrency(),
			FirstYearPrice:        r.GetFirstYearPrice(),
			RenewalPrice:          r.GetRenewalPrice(),
			TransferPrice:         r.GetTransferPrice(),
			PrivacyPrice:          r.GetPrivacyPrice(),
			PrivacyAllowed:        r.GetPrivacyAllowed(),
			IsPromotion:           r.GetIsPromotion(),
			PriceGapWarning:       r.GetPriceGapWarning(),
			Eligibility:           enumWord(r.GetEligibility().String(), "TLD_ELIGIBILITY_"),
			EligibilityNote:       r.GetEligibilityNote(),
			MinYears:              r.GetMinYears(),
			MaxYears:              r.GetMaxYears(),
			RequiresExtensionData: r.GetRequiresExtensionData(),
			OwnedByCaller:         r.GetOwnedByCaller(),
		})
	}
	return out
}

func mapTLDPrices(in []*protov1.TldPrice) []TLDPrice {
	out := make([]TLDPrice, 0, len(in))
	for _, p := range in {
		if p == nil {
			continue
		}
		out = append(out, TLDPrice{
			TLD:               p.GetTld(),
			Currency:          p.GetCurrency(),
			RegisterPrice:     p.GetRegisterPrice(),
			RenewPrice:        p.GetRenewPrice(),
			TransferPrice:     p.GetTransferPrice(),
			RestorePrice:      p.GetRestorePrice(),
			PrivacyPrice:      p.GetPrivacyPrice(),
			IsPromotion:       p.GetIsPromotion(),
			Featured:          p.GetFeatured(),
			MinYears:          p.GetMinYears(),
			MaxYears:          p.GetMaxYears(),
			PrivacyAllowed:    p.GetPrivacyAllowed(),
			DNSSECAllowed:     p.GetDnssecAllowed(),
			TransferSupported: p.GetTransferSupported(),
			Eligibility:       enumWord(p.GetEligibility().String(), "TLD_ELIGIBILITY_"),
			EligibilityNote:   p.GetEligibilityNote(),
		})
	}
	return out
}

func mapRegisteredDomain(d *protov1.RegisteredDomain) RegisteredDomain {
	if d == nil {
		return RegisteredDomain{}
	}
	out := RegisteredDomain{
		ID:                    d.GetId(),
		Name:                  d.GetName(),
		TLD:                   d.GetTld(),
		State:                 enumWord(d.GetState().String(), "REGISTERED_DOMAIN_STATE_"),
		RegisteredAt:          tsString(d.GetRegisteredAt()),
		ExpiresAt:             tsString(d.GetExpiresAt()),
		RenewBy:               tsString(d.GetRenewBy()),
		AutoRenew:             d.GetAutoRenew(),
		TransferLock:          d.GetTransferLock(),
		TransferLockUntil:     tsString(d.GetTransferLockUntil()),
		WhoisPrivacy:          d.GetWhoisPrivacy(),
		NameserverMode:        enumWord(d.GetNsMode().String(), "DOMAIN_NS_MODE_"),
		Nameservers:           d.GetNameservers(),
		DNSZoneID:             d.GetDnsZoneId(),
		VerificationStatus:    enumWord(d.GetVerification().GetStatus().String(), "DOMAIN_VERIFICATION_STATUS_"),
		RegistrantContactID:   d.GetRegistrantContactId(),
		RegistrantDisplayName: d.GetRegistrantDisplayName(),
		OperationPending:      d.GetOperationPending(),
	}
	for _, h := range d.GetHolds() {
		if w := enumWord(h.String(), "DOMAIN_HOLD_"); w != "" {
			out.Holds = append(out.Holds, w)
		}
	}
	if s := d.GetDnssec(); s != nil {
		out.DNSSEC = &DomainDNSSEC{
			Mode:       enumWord(s.GetMode().String(), "DOMAIN_DNSSEC_MODE_"),
			Status:     enumWord(s.GetStatus().String(), "DOMAIN_DNSSEC_STATUS_"),
			DSAtParent: s.GetDsAtParent(),
			Allowed:    s.GetAllowed(),
		}
	}
	if r := d.GetRenewal(); r != nil {
		out.Renewal = &DomainRenewal{
			Currency:       r.GetCurrency(),
			RenewalPrice:   r.GetRenewalPrice(),
			PrivacyPrice:   r.GetPrivacyPrice(),
			RestorePrice:   r.GetRestorePrice(),
			NextAttemptAt:  tsString(r.GetNextAttemptAt()),
			MaxExtendYears: r.GetMaxExtendYears(),
		}
	}
	return out
}

func mapDomainEvents(in []*protov1.DomainEvent) []DomainEvent {
	out := make([]DomainEvent, 0, len(in))
	for _, e := range in {
		if e == nil {
			continue
		}
		out = append(out, DomainEvent{
			ID:        e.GetId(),
			Kind:      enumWord(e.GetKind().String(), "DOMAIN_EVENT_KIND_"),
			ActorType: enumWord(e.GetActorType().String(), "DOMAIN_EVENT_ACTOR_TYPE_"),
			ActorName: e.GetActorName(),
			Summary:   e.GetSummary(),
			CreatedAt: tsString(e.GetCreateTime()),
		})
	}
	return out
}

func mapDomainContacts(in []*protov1.DomainContact) []DomainContact {
	out := make([]DomainContact, 0, len(in))
	for _, c := range in {
		if c == nil {
			continue
		}
		out = append(out, DomainContact{
			ID:            c.GetId(),
			Label:         c.GetLabel(),
			Kind:          enumWord(c.GetKind().String(), "DOMAIN_CONTACT_KIND_"),
			Name:          strings.TrimSpace(c.GetFirstName() + " " + c.GetLastName()),
			Organization:  c.GetOrganization(),
			Country:       c.GetCountry(),
			IsDefault:     c.GetIsDefault(),
			EmailVerified: c.GetEmailVerified(),
			DomainCount:   c.GetDomainCount(),
		})
	}
	return out
}

func mapDomainOrder(o *protov1.DomainOrder) *DomainOrder {
	if o == nil {
		return nil
	}
	out := &DomainOrder{
		ID:             o.GetId(),
		State:          enumWord(o.GetState().String(), "DOMAIN_ORDER_STATE_"),
		Currency:       o.GetCurrency(),
		Subtotal:       o.GetSubtotal(),
		TaxAmount:      o.GetTaxAmount(),
		Total:          o.GetTotal(),
		QuoteExpiresAt: tsString(o.GetQuoteExpiresAt()),
		TermsVersion:   o.GetTermsVersion(),
		FailureMessage: o.GetFailureMessage(),
		CompletedAt:    tsString(o.GetCompletedAt()),
		Items:          make([]DomainOrderItem, 0, len(o.GetItems())),
	}
	for _, it := range o.GetItems() {
		if it == nil {
			continue
		}
		out.Items = append(out.Items, DomainOrderItem{
			ID:                it.GetId(),
			Kind:              enumWord(it.GetKind().String(), "DOMAIN_ORDER_ITEM_KIND_"),
			DomainName:        it.GetDomainName(),
			Years:             it.GetYears(),
			SellPrice:         it.GetSellPrice(),
			PrivacyPrice:      it.GetPrivacyPrice(),
			RenewalPrice:      it.GetRenewalPrice(),
			TaxAmount:         it.GetTaxAmount(),
			LineTotal:         it.GetLineTotal(),
			Availability:      enumWord(it.GetAvailability().String(), "DOMAIN_AVAILABILITY_"),
			UnavailableReason: it.GetUnavailableReason(),
			AutoRenew:         it.GetAutoRenew(),
			WhoisPrivacy:      it.GetWhoisPrivacy(),
			State:             enumWord(it.GetState().String(), "DOMAIN_ORDER_ITEM_STATE_"),
			Stage:             enumWord(it.GetStage().String(), "DOMAIN_ORDER_ITEM_STAGE_"),
			FailureMessage:    it.GetFailureMessage(),
		})
	}
	return out
}

func mapDomainQuote(q *protov1.DomainOrderQuote) *DomainQuote {
	if q == nil {
		return nil
	}
	out := &DomainQuote{
		OrderID:                            q.GetOrderId(),
		Currency:                           q.GetCurrency(),
		Subtotal:                           q.GetSubtotal(),
		TaxAmount:                          q.GetTaxAmount(),
		Total:                              q.GetTotal(),
		QuoteExpiresAt:                     tsString(q.GetQuoteExpiresAt()),
		TaxRequiresAddress:                 q.GetTaxRequiresAddress(),
		BillingCountryConfirmationRequired: q.GetBillingCountryConfirmationRequired(),
		MITConsentRequired:                 q.GetMitConsentRequired(),
		MITConsentText:                     q.GetMitConsentText(),
		TermsVersion:                       q.GetTermsVersion(),
		TermsURL:                           q.GetTermsUrl(),
		State:                              enumWord(q.GetState().String(), "DOMAIN_ORDER_STATE_"),
		Lines:                              make([]DomainQuoteLine, 0, len(q.GetLines())),
	}
	for _, l := range q.GetLines() {
		if l == nil {
			continue
		}
		out.Lines = append(out.Lines, DomainQuoteLine{
			DomainName:        l.GetDomainName(),
			Kind:              enumWord(l.GetKind().String(), "DOMAIN_ORDER_ITEM_KIND_"),
			Years:             l.GetYears(),
			Description:       l.GetDescription(),
			Subtotal:          l.GetSubtotal(),
			TaxAmount:         l.GetTaxAmount(),
			Total:             l.GetTotal(),
			RenewalPrice:      l.GetRenewalPrice(),
			Available:         l.GetAvailable(),
			UnavailableReason: l.GetUnavailableReason(),
			PriceChanged:      l.GetPriceChanged(),
		})
	}
	return out
}

func createDomainOrderProto(in CreateDomainOrderParams) *protov1.CreateDomainOrderRequest {
	req := &protov1.CreateDomainOrderRequest{
		IdempotencyKey: in.IdempotencyKey,
		ContactId:      in.ContactID,
		NsMode:         protov1.DomainNsMode_DOMAIN_NS_MODE_NODERINGS,
	}
	if len(in.Nameservers) > 0 {
		req.NsMode = protov1.DomainNsMode_DOMAIN_NS_MODE_CUSTOM
		req.Nameservers = in.Nameservers
	}
	for _, name := range in.Names {
		req.Items = append(req.Items, &protov1.DomainOrderItemInput{
			Kind:         domainOrderKindRegister,
			DomainName:   name,
			Years:        in.Years,
			AutoRenew:    in.AutoRenew,
			WhoisPrivacy: in.WhoisPrivacy,
		})
	}
	return req
}

func setDomainDNSSECProto(in SetDomainDNSSECParams) *protov1.SetDomainDnssecRequest {
	mode, _ := CanonicalDNSSECMode(in.Mode)
	req := &protov1.SetDomainDnssecRequest{Name: in.Name, Mode: mode}
	for _, k := range in.DNSKEYs {
		req.Dnskeys = append(req.Dnskeys, &protov1.DomainDnskeyRecord{
			Flags: k.Flags, Protocol: k.Protocol, Algorithm: k.Algorithm, PublicKey: k.PublicKey,
		})
	}
	for _, d := range in.DSRecords {
		req.DsRecords = append(req.DsRecords, &protov1.DomainDsRecord{
			KeyTag: d.KeyTag, Algorithm: d.Algorithm, DigestType: d.DigestType, Digest: d.Digest,
		})
	}
	return req
}

// gRPC

func (c *grpcClient) SearchDomains(ctx context.Context, query string, tlds []string, suggestions bool) ([]DomainSearchResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.domainSearch.SearchDomains(ctx, &protov1.SearchDomainsRequest{Query: query, Tlds: tlds, IncludeSuggestions: suggestions})
	if err != nil {
		return nil, err
	}
	return mapDomainSearchResults(resp.GetResults()), nil
}

func (c *grpcClient) CheckDomains(ctx context.Context, names []string) ([]DomainSearchResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.domainSearch.CheckDomains(ctx, &protov1.CheckDomainsRequest{Names: names})
	if err != nil {
		return nil, err
	}
	return mapDomainSearchResults(resp.GetResults()), nil
}

func (c *grpcClient) ListTLDPrices(ctx context.Context, featuredOnly bool) ([]TLDPrice, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(tldPricesPageSize, func(page int32) ([]TLDPrice, int32, error) {
		resp, err := c.domainSearch.ListTldPrices(ctx, &protov1.ListTldPricesRequest{FeaturedOnly: featuredOnly, Page: page, PageSize: tldPricesPageSize})
		if err != nil {
			return nil, 0, err
		}
		return mapTLDPrices(resp.GetTlds()), resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) ListRegisteredDomains(ctx context.Context, in ListRegisteredDomainsParams) ([]RegisteredDomain, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]RegisteredDomain, int32, error) {
		resp, err := c.domains.ListRegisteredDomains(ctx, &protov1.ListRegisteredDomainsRequest{
			Page: page, PageSize: defaultListPageSize,
			Search: in.Search, ExpiringSoon: in.ExpiringSoon, NeedsAttention: in.NeedsAttention,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]RegisteredDomain, 0, len(resp.GetDomains()))
		for _, d := range resp.GetDomains() {
			out = append(out, mapRegisteredDomain(d))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) GetRegisteredDomain(ctx context.Context, name string) (*RegisteredDomain, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	d, err := c.domains.GetRegisteredDomain(ctx, &protov1.GetRegisteredDomainRequest{Name: name})
	if err != nil {
		return nil, err
	}
	out := mapRegisteredDomain(d)
	return &out, nil
}

func (c *grpcClient) ListDomainEvents(ctx context.Context, name string) ([]DomainEvent, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.domains.ListDomainEvents(ctx, &protov1.ListDomainEventsRequest{Name: name, PageSize: domainEventsPageSize})
	if err != nil {
		return nil, err
	}
	return mapDomainEvents(resp.GetEvents()), nil
}

func (c *grpcClient) ListDomainContacts(ctx context.Context, search string) ([]DomainContact, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]DomainContact, int32, error) {
		resp, err := c.domainContacts.ListDomainContacts(ctx, &protov1.ListDomainContactsRequest{Page: page, PageSize: defaultListPageSize, Search: search})
		if err != nil {
			return nil, 0, err
		}
		return mapDomainContacts(resp.GetContacts()), resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) CreateDomainOrder(ctx context.Context, in CreateDomainOrderParams) (*DomainOrder, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	o, err := c.domainOrders.CreateDomainOrder(ctx, createDomainOrderProto(in))
	if err != nil {
		return nil, err
	}
	return mapDomainOrder(o), nil
}

func (c *grpcClient) GetDomainOrder(ctx context.Context, id string) (*DomainOrder, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	o, err := c.domainOrders.GetDomainOrder(ctx, &protov1.GetDomainOrderRequest{Id: id})
	if err != nil {
		return nil, err
	}
	return mapDomainOrder(o), nil
}

func (c *grpcClient) PriceDomainOrder(ctx context.Context, id string) (*DomainQuote, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	q, err := c.domainOrders.PriceDomainOrder(ctx, &protov1.PriceDomainOrderRequest{Id: id})
	if err != nil {
		return nil, err
	}
	return mapDomainQuote(q), nil
}

func (c *grpcClient) RenewDomain(ctx context.Context, in RenewDomainParams) (*DomainOrder, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	o, err := c.domains.RenewDomain(ctx, &protov1.RenewDomainRequest{Name: in.Name, Years: in.Years, IdempotencyKey: in.IdempotencyKey})
	if err != nil {
		return nil, err
	}
	return mapDomainOrder(o), nil
}

func (c *grpcClient) SetDomainNameservers(ctx context.Context, name, mode string, nameservers []string) (*RegisteredDomain, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	m, _ := CanonicalNameserverMode(mode)
	d, err := c.domains.SetDomainNameservers(ctx, &protov1.SetDomainNameserversRequest{Name: name, NsMode: m, Nameservers: nameservers})
	if err != nil {
		return nil, err
	}
	out := mapRegisteredDomain(d)
	return &out, nil
}

func (c *grpcClient) SetDomainAutoRenew(ctx context.Context, in SetDomainAutoRenewParams) (*RegisteredDomain, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	d, err := c.domains.SetDomainAutoRenew(ctx, &protov1.SetDomainAutoRenewRequest{Name: in.Name, AutoRenew: in.AutoRenew, MitConsent: in.MITConsent})
	if err != nil {
		return nil, err
	}
	out := mapRegisteredDomain(d)
	return &out, nil
}

func (c *grpcClient) SetDomainTransferLock(ctx context.Context, name string, locked bool) (*RegisteredDomain, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	d, err := c.domains.SetDomainTransferLock(ctx, &protov1.SetDomainTransferLockRequest{Name: name, Locked: locked})
	if err != nil {
		return nil, err
	}
	out := mapRegisteredDomain(d)
	return &out, nil
}

func (c *grpcClient) SetDomainDNSSEC(ctx context.Context, in SetDomainDNSSECParams) (*RegisteredDomain, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	d, err := c.domains.SetDomainDnssec(ctx, setDomainDNSSECProto(in))
	if err != nil {
		return nil, err
	}
	out := mapRegisteredDomain(d)
	return &out, nil
}

// HTTP gateway

func domainPath(name, part string) string {
	if part == "" {
		return fmt.Sprintf(pathRegistrarDomain, url.PathEscape(name))
	}
	return fmt.Sprintf(pathRegistrarDomainPart, url.PathEscape(name), part)
}

func (c *httpClient) SearchDomains(ctx context.Context, query string, tlds []string, suggestions bool) ([]DomainSearchResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.SearchDomainsResponse
	if err := c.do(ctx, http.MethodPost, pathRegistrarSearch, &protov1.SearchDomainsRequest{Query: query, Tlds: tlds, IncludeSuggestions: suggestions}, &resp); err != nil {
		return nil, err
	}
	return mapDomainSearchResults(resp.GetResults()), nil
}

func (c *httpClient) CheckDomains(ctx context.Context, names []string) ([]DomainSearchResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.CheckDomainsResponse
	if err := c.do(ctx, http.MethodPost, pathRegistrarCheck, &protov1.CheckDomainsRequest{Names: names}, &resp); err != nil {
		return nil, err
	}
	return mapDomainSearchResults(resp.GetResults()), nil
}

func (c *httpClient) ListTLDPrices(ctx context.Context, featuredOnly bool) ([]TLDPrice, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(tldPricesPageSize, func(page int32) ([]TLDPrice, int32, error) {
		q := url.Values{"page": {strconv.Itoa(int(page))}, "pageSize": {strconv.Itoa(int(tldPricesPageSize))}}
		if featuredOnly {
			q.Set("featuredOnly", "true")
		}
		var resp protov1.ListTldPricesResponse
		if err := c.do(ctx, http.MethodGet, pathRegistrarTLDs+"?"+q.Encode(), nil, &resp); err != nil {
			return nil, 0, err
		}
		return mapTLDPrices(resp.GetTlds()), resp.GetTotalCount(), nil
	})
}

func (c *httpClient) ListRegisteredDomains(ctx context.Context, in ListRegisteredDomainsParams) ([]RegisteredDomain, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]RegisteredDomain, int32, error) {
		q := url.Values{"page": {strconv.Itoa(int(page))}, "pageSize": {strconv.Itoa(int(defaultListPageSize))}}
		if in.Search != "" {
			q.Set("search", in.Search)
		}
		if in.ExpiringSoon {
			q.Set("expiringSoon", "true")
		}
		if in.NeedsAttention {
			q.Set("needsAttention", "true")
		}
		var resp protov1.ListRegisteredDomainsResponse
		if err := c.do(ctx, http.MethodGet, pathRegistrarDomains+"?"+q.Encode(), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]RegisteredDomain, 0, len(resp.GetDomains()))
		for _, d := range resp.GetDomains() {
			out = append(out, mapRegisteredDomain(d))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) GetRegisteredDomain(ctx context.Context, name string) (*RegisteredDomain, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var d protov1.RegisteredDomain
	if err := c.do(ctx, http.MethodGet, domainPath(name, ""), nil, &d); err != nil {
		return nil, err
	}
	out := mapRegisteredDomain(&d)
	return &out, nil
}

func (c *httpClient) ListDomainEvents(ctx context.Context, name string) ([]DomainEvent, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.ListDomainEventsResponse
	path := domainPath(name, "events") + "?pageSize=" + strconv.Itoa(int(domainEventsPageSize))
	if err := c.do(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	return mapDomainEvents(resp.GetEvents()), nil
}

func (c *httpClient) ListDomainContacts(ctx context.Context, search string) ([]DomainContact, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]DomainContact, int32, error) {
		q := url.Values{"page": {strconv.Itoa(int(page))}, "pageSize": {strconv.Itoa(int(defaultListPageSize))}}
		if search != "" {
			q.Set("search", search)
		}
		var resp protov1.ListDomainContactsResponse
		if err := c.do(ctx, http.MethodGet, pathRegistrarContacts+"?"+q.Encode(), nil, &resp); err != nil {
			return nil, 0, err
		}
		return mapDomainContacts(resp.GetContacts()), resp.GetTotalCount(), nil
	})
}

func (c *httpClient) CreateDomainOrder(ctx context.Context, in CreateDomainOrderParams) (*DomainOrder, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var o protov1.DomainOrder
	if err := c.do(ctx, http.MethodPost, pathRegistrarOrders, createDomainOrderProto(in), &o); err != nil {
		return nil, err
	}
	return mapDomainOrder(&o), nil
}

func (c *httpClient) GetDomainOrder(ctx context.Context, id string) (*DomainOrder, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var o protov1.DomainOrder
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathRegistrarOrder, url.PathEscape(id)), nil, &o); err != nil {
		return nil, err
	}
	return mapDomainOrder(&o), nil
}

func (c *httpClient) PriceDomainOrder(ctx context.Context, id string) (*DomainQuote, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var q protov1.DomainOrderQuote
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf(pathRegistrarOrderPrice, url.PathEscape(id)), &protov1.PriceDomainOrderRequest{Id: id}, &q); err != nil {
		return nil, err
	}
	return mapDomainQuote(&q), nil
}

func (c *httpClient) RenewDomain(ctx context.Context, in RenewDomainParams) (*DomainOrder, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var o protov1.DomainOrder
	err := c.do(ctx, http.MethodPost, domainPath(in.Name, "renew"),
		&protov1.RenewDomainRequest{Name: in.Name, Years: in.Years, IdempotencyKey: in.IdempotencyKey}, &o)
	if err != nil {
		return nil, err
	}
	return mapDomainOrder(&o), nil
}

func (c *httpClient) putDomain(ctx context.Context, name, part string, in proto.Message) (*RegisteredDomain, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var d protov1.RegisteredDomain
	if err := c.do(ctx, http.MethodPut, domainPath(name, part), in, &d); err != nil {
		return nil, err
	}
	out := mapRegisteredDomain(&d)
	return &out, nil
}

func (c *httpClient) SetDomainNameservers(ctx context.Context, name, mode string, nameservers []string) (*RegisteredDomain, error) {
	m, _ := CanonicalNameserverMode(mode)
	return c.putDomain(ctx, name, "nameservers", &protov1.SetDomainNameserversRequest{Name: name, NsMode: m, Nameservers: nameservers})
}

func (c *httpClient) SetDomainAutoRenew(ctx context.Context, in SetDomainAutoRenewParams) (*RegisteredDomain, error) {
	return c.putDomain(ctx, in.Name, "auto-renew", &protov1.SetDomainAutoRenewRequest{Name: in.Name, AutoRenew: in.AutoRenew, MitConsent: in.MITConsent})
}

func (c *httpClient) SetDomainTransferLock(ctx context.Context, name string, locked bool) (*RegisteredDomain, error) {
	return c.putDomain(ctx, name, "lock", &protov1.SetDomainTransferLockRequest{Name: name, Locked: locked})
}

func (c *httpClient) SetDomainDNSSEC(ctx context.Context, in SetDomainDNSSECParams) (*RegisteredDomain, error) {
	return c.putDomain(ctx, in.Name, "dnssec", setDomainDNSSECProto(in))
}

// Fake

func (f *Fake) SearchDomains(ctx context.Context, query string, tlds []string, suggestions bool) ([]DomainSearchResult, error) {
	f.mu.Lock()
	f.SearchDomainsQueries = append(f.SearchDomainsQueries, query)
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	label := strings.ToLower(strings.Join(strings.Fields(query), ""))
	if i := strings.IndexByte(label, '.'); i > 0 {
		label = label[:i]
	}
	var out []DomainSearchResult
	for _, r := range f.DomainResults {
		if !strings.HasPrefix(r.Name, label+".") {
			continue
		}
		if len(tlds) > 0 && !containsFold(tlds, r.TLD) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func (f *Fake) CheckDomains(ctx context.Context, names []string) ([]DomainSearchResult, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]DomainSearchResult, 0, len(names))
	for _, n := range names {
		found := false
		for _, r := range f.DomainResults {
			if strings.EqualFold(r.Name, n) {
				out = append(out, r)
				found = true
				break
			}
		}
		if !found {
			out = append(out, DomainSearchResult{Name: n, Availability: "taken"})
		}
	}
	return out, nil
}

func (f *Fake) ListTLDPrices(ctx context.Context, featuredOnly bool) ([]TLDPrice, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]TLDPrice, 0, len(f.TLDPrices))
	for _, p := range f.TLDPrices {
		if featuredOnly && !p.Featured {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func (f *Fake) ListRegisteredDomains(ctx context.Context, in ListRegisteredDomainsParams) ([]RegisteredDomain, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]RegisteredDomain, 0, len(f.Domains))
	for _, d := range f.Domains {
		if in.Search != "" && !strings.Contains(d.Name, strings.ToLower(in.Search)) {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

func (f *Fake) domainIndex(name string) int {
	for i, d := range f.Domains {
		if strings.EqualFold(d.Name, name) {
			return i
		}
	}
	return -1
}

func (f *Fake) GetRegisteredDomain(ctx context.Context, name string) (*RegisteredDomain, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.domainIndex(name)
	if i < 0 {
		return nil, status.Error(codes.NotFound, "Domain not found.")
	}
	d := f.Domains[i]
	return &d, nil
}

func (f *Fake) ListDomainEvents(ctx context.Context, name string) ([]DomainEvent, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]DomainEvent, len(f.DomainEvents))
	copy(out, f.DomainEvents)
	return out, nil
}

func (f *Fake) ListDomainContacts(ctx context.Context, search string) ([]DomainContact, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]DomainContact, len(f.DomainContacts))
	copy(out, f.DomainContacts)
	return out, nil
}

func (f *Fake) CreateDomainOrder(ctx context.Context, in CreateDomainOrderParams) (*DomainOrder, error) {
	f.mu.Lock()
	f.CreateDomainOrderCalls++
	f.LastCreateDomainOrder = &in
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.DomainOrders == nil {
		f.DomainOrders = map[string]*DomainOrder{}
	}
	if f.domainOrderKeys == nil {
		f.domainOrderKeys = map[string]string{}
	}
	if id, ok := f.domainOrderKeys[in.IdempotencyKey]; ok {
		o := *f.DomainOrders[id]
		return &o, nil
	}
	o := &DomainOrder{ID: uuid.NewString(), State: "draft", Currency: "USD"}
	for _, n := range in.Names {
		autoRenew := in.AutoRenew == nil || *in.AutoRenew
		o.Items = append(o.Items, DomainOrderItem{ID: uuid.NewString(), Kind: "register", DomainName: n, Years: in.Years, SellPrice: "10.00", AutoRenew: autoRenew})
	}
	f.DomainOrders[o.ID] = o
	f.domainOrderKeys[in.IdempotencyKey] = o.ID
	out := *o
	return &out, nil
}

func (f *Fake) GetDomainOrder(ctx context.Context, id string) (*DomainOrder, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.DomainOrders[id]
	if !ok {
		return nil, status.Error(codes.NotFound, "Order not found.")
	}
	out := *o
	return &out, nil
}

func (f *Fake) PriceDomainOrder(ctx context.Context, id string) (*DomainQuote, error) {
	f.mu.Lock()
	f.PriceDomainOrderCalls++
	priceErr := f.PriceErr
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	if priceErr != nil {
		return nil, priceErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.DomainOrders[id]
	if !ok {
		return nil, status.Error(codes.NotFound, "Order not found.")
	}
	o.State = "quoted"
	q := &DomainQuote{OrderID: id, Currency: "USD", TermsVersion: "2026-12", TermsURL: "/legal/domain-terms", State: "quoted"}
	cents := 0
	for _, it := range o.Items {
		years := int(it.Years)
		if years < 1 {
			years = 1
		}
		cents += 1000 * years
		q.Lines = append(q.Lines, DomainQuoteLine{DomainName: it.DomainName, Kind: it.Kind, Years: it.Years, Total: fmt.Sprintf("%d.00", 10*years), Available: true})
		if it.AutoRenew {
			q.MITConsentRequired = true
		}
	}
	q.Subtotal = fmt.Sprintf("%d.%02d", cents/100, cents%100)
	q.TaxAmount = "0.00"
	q.Total = q.Subtotal
	o.Total = q.Total
	return q, nil
}

func (f *Fake) RenewDomain(ctx context.Context, in RenewDomainParams) (*DomainOrder, error) {
	f.mu.Lock()
	f.RenewDomainCalls++
	f.LastRenewDomain = &in
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.DomainOrders == nil {
		f.DomainOrders = map[string]*DomainOrder{}
	}
	o := &DomainOrder{ID: uuid.NewString(), State: "draft", Currency: "USD",
		Items: []DomainOrderItem{{ID: uuid.NewString(), Kind: "renew", DomainName: in.Name, Years: in.Years}}}
	f.DomainOrders[o.ID] = o
	out := *o
	return &out, nil
}

func (f *Fake) updateDomain(name string, apply func(*RegisteredDomain)) (*RegisteredDomain, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.domainIndex(name)
	if i < 0 {
		return nil, status.Error(codes.NotFound, "Domain not found.")
	}
	apply(&f.Domains[i])
	d := f.Domains[i]
	return &d, nil
}

func (f *Fake) SetDomainNameservers(ctx context.Context, name, mode string, nameservers []string) (*RegisteredDomain, error) {
	f.mu.Lock()
	f.DomainWriteCalls++
	f.mu.Unlock()
	return f.updateDomain(name, func(d *RegisteredDomain) {
		d.NameserverMode = mode
		d.Nameservers = nameservers
	})
}

func (f *Fake) SetDomainAutoRenew(ctx context.Context, in SetDomainAutoRenewParams) (*RegisteredDomain, error) {
	f.mu.Lock()
	f.DomainWriteCalls++
	f.mu.Unlock()
	return f.updateDomain(in.Name, func(d *RegisteredDomain) { d.AutoRenew = in.AutoRenew })
}

func (f *Fake) SetDomainTransferLock(ctx context.Context, name string, locked bool) (*RegisteredDomain, error) {
	f.mu.Lock()
	f.DomainWriteCalls++
	f.mu.Unlock()
	return f.updateDomain(name, func(d *RegisteredDomain) { d.TransferLock = locked })
}

func (f *Fake) SetDomainDNSSEC(ctx context.Context, in SetDomainDNSSECParams) (*RegisteredDomain, error) {
	f.mu.Lock()
	f.DomainWriteCalls++
	f.LastSetDomainDNSSEC = &in
	f.mu.Unlock()
	return f.updateDomain(in.Name, func(d *RegisteredDomain) {
		d.DNSSEC = &DomainDNSSEC{Mode: strings.ToLower(in.Mode)}
	})
}

func containsFold(list []string, v string) bool {
	for _, s := range list {
		if strings.EqualFold(strings.TrimPrefix(s, "."), v) {
			return true
		}
	}
	return false
}
