package service

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

// PortalURL is the public NodeRings console. Payment (card checkout with
// 3-D Secure), unlocking a transfer and auth codes happen there, never
// through MCP.
const PortalURL = "https://noderings.com"

const (
	maxSearchKeywords = 5
	maxSearchTLDs     = 20
	maxCheckNames     = 25
	maxOrderNames     = 10
	maxDomainYears    = 10
	minNameservers    = 2
	maxNameservers    = 13
	maxDNSSECKeys     = 8
	maxKeywordLen     = 253
)

// DomainOrderResult is an order with its live quote. Nothing has been
// charged: the user pays at CheckoutURL in the portal.
type DomainOrderResult struct {
	Order       *backend.DomainOrder `json:"order"`
	Quote       *backend.DomainQuote `json:"quote,omitempty"`
	CheckoutURL string               `json:"checkout_url"`
	Charged     bool                 `json:"charged"`
	Next        string               `json:"next"`
}

// DomainOrderStatus is an order plus where to pay for it while it is unpaid.
type DomainOrderStatus struct {
	Order       *backend.DomainOrder `json:"order"`
	CheckoutURL string               `json:"checkout_url,omitempty"`
}

// CreateDomainOrderInput is the create_domain_order tool input.
type CreateDomainOrderInput struct {
	Names        []string
	Years        int32
	AutoRenew    *bool
	WhoisPrivacy *bool
	ContactID    string
	Nameservers  []string
}

// SetDomainDNSSECInput is the set_domain_dnssec tool input.
type SetDomainDNSSECInput struct {
	Name      string
	Mode      string
	DNSKEYs   []backend.DomainDNSKEY
	DSRecords []backend.DomainDS
}

func checkoutURL(orderID string) string {
	return PortalURL + "/domains/checkout/" + orderID
}

func domainPortalURL(name string) string {
	return PortalURL + "/organization/domains/" + name
}

// registrarErr maps a backend registrar error. Messages are product copy
// ("What failed. Next step."), so InvalidArgument text is kept. Reasons that
// need a person in the portal get the portal link as the hint.
func registrarErr(err error, domain string) error {
	if err == nil {
		return nil
	}
	reason, meta := backend.ErrorReason(err)
	te := toolerr.MapKeepingInvalidMessage(err)
	link := PortalURL
	if domain != "" {
		link = domainPortalURL(domain)
	}
	switch reason {
	case "REAUTH_REQUIRED":
		return toolerr.New(toolerr.CodeFailedPrecondition,
			"this change needs the user to re-authenticate in the NodeRings portal",
			"ask the user to make it at "+link)
	case "REQUIRES_PORTAL_VERIFICATION":
		if u := strings.TrimSpace(meta["portal_url"]); strings.HasPrefix(u, PortalURL+"/") {
			link = u
		}
		te.Hint = "the card needs 3-D Secure; the user must finish at " + link
	case "DOMAIN_ON_HOLD", "NO_PAYMENT_METHOD", "PRIVACY_PURCHASE_REQUIRED":
		te.Hint = "the user can resolve this at " + link
	case "OPERATION_PENDING":
		te.Hint = "wait a minute and call get_domain again before retrying"
	}
	return te
}

func canonicalDomain(field, raw string) (string, error) {
	name, ok := backend.CanonicalDNSZoneName(raw)
	if !ok {
		return "", toolerr.New(toolerr.CodeInvalid, field+" is invalid", "use a full domain name such as example.com")
	}
	return name, nil
}

func canonicalTLDs(in []string) ([]string, error) {
	if len(in) > maxSearchTLDs {
		return nil, toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("tlds allows at most %d entries", maxSearchTLDs), "")
	}
	out := make([]string, 0, len(in))
	seen := map[string]struct{}{}
	for _, t := range in {
		t = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(t), "."))
		if t == "" {
			continue
		}
		if _, ok := backend.CanonicalDNSZoneName("x." + t); !ok || len(t) < 2 || len(t) > 63 {
			return nil, toolerr.New(toolerr.CodeInvalid, "tlds contains an invalid extension", "use extensions without the dot, such as com or io")
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out, nil
}

func canonicalNameservers(in []string) ([]string, error) {
	if len(in) < minNameservers || len(in) > maxNameservers {
		return nil, toolerr.New(toolerr.CodeInvalid,
			fmt.Sprintf("nameservers needs %d to %d host names", minNameservers, maxNameservers), "")
	}
	out := make([]string, 0, len(in))
	seen := map[string]struct{}{}
	for _, ns := range in {
		host, ok := backend.CanonicalDNSZoneName(ns)
		if !ok {
			return nil, toolerr.New(toolerr.CodeInvalid, "nameservers contains an invalid host name", "use host names such as ns1.example.net")
		}
		if _, dup := seen[host]; dup {
			continue
		}
		seen[host] = struct{}{}
		out = append(out, host)
	}
	if len(out) < minNameservers {
		return nil, toolerr.New(toolerr.CodeInvalid, "nameservers needs at least two different host names", "")
	}
	return out, nil
}

// SearchDomains looks up availability and prices for each keyword. A keyword
// is a full name (evergreencoffee.com), a label, or short words the client's
// model took from the user's sentence. Results are merged in order, one row
// per name.
func (s *Service) SearchDomains(ctx context.Context, keywords, tlds []string, suggestions bool) ([]backend.DomainSearchResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	queries := make([]string, 0, len(keywords))
	for _, k := range keywords {
		k = strings.Join(strings.Fields(k), " ")
		if k == "" {
			continue
		}
		if len(k) > maxKeywordLen {
			return nil, toolerr.New(toolerr.CodeInvalid, "keywords entries must be at most 253 characters", "")
		}
		queries = append(queries, k)
	}
	if len(queries) == 0 {
		return nil, toolerr.New(toolerr.CodeInvalid, "keywords is required", "pass one to five names or short keywords, such as evergreen coffee")
	}
	if len(queries) > maxSearchKeywords {
		return nil, toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("keywords allows at most %d entries", maxSearchKeywords), "")
	}
	exts, err := canonicalTLDs(tlds)
	if err != nil {
		return nil, err
	}
	out := []backend.DomainSearchResult{}
	seen := map[string]struct{}{}
	for _, q := range queries {
		rows, err := s.client.SearchDomains(s.withTimeout(ctx), q, exts, suggestions)
		if err != nil {
			return nil, registrarErr(err, "")
		}
		for _, r := range rows {
			key := strings.ToLower(r.Name)
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, r)
		}
	}
	return out, nil
}

// CheckDomains returns live (uncached) availability and prices for full names.
func (s *Service) CheckDomains(ctx context.Context, names []string) ([]backend.DomainSearchResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if len(names) == 0 || len(names) > maxCheckNames {
		return nil, toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("names needs 1 to %d domain names", maxCheckNames), "")
	}
	clean, err := uniqueDomains("names", names)
	if err != nil {
		return nil, err
	}
	out, err := s.client.CheckDomains(s.withTimeout(ctx), clean)
	return out, registrarErr(err, "")
}

func uniqueDomains(field string, names []string) ([]string, error) {
	out := make([]string, 0, len(names))
	seen := map[string]struct{}{}
	for _, n := range names {
		name, err := canonicalDomain(field, n)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out, nil
}

// ListTLDPrices returns the public price list, optionally only featured TLDs
// or only the given extensions.
func (s *Service) ListTLDPrices(ctx context.Context, featuredOnly bool, tlds []string) ([]backend.TLDPrice, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	exts, err := canonicalTLDs(tlds)
	if err != nil {
		return nil, err
	}
	rows, err := s.client.ListTLDPrices(s.withTimeout(ctx), featuredOnly)
	if err != nil {
		return nil, registrarErr(err, "")
	}
	if len(exts) == 0 {
		return rows, nil
	}
	want := make(map[string]struct{}, len(exts))
	for _, t := range exts {
		want[t] = struct{}{}
	}
	out := make([]backend.TLDPrice, 0, len(exts))
	for _, r := range rows {
		if _, ok := want[strings.ToLower(r.TLD)]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Service) ListDomains(ctx context.Context, in backend.ListRegisteredDomainsParams) ([]backend.RegisteredDomain, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	in.Search = strings.ToLower(strings.TrimSpace(in.Search))
	if len(in.Search) > maxKeywordLen {
		return nil, toolerr.New(toolerr.CodeInvalid, "search must be at most 253 characters", "")
	}
	out, err := s.client.ListRegisteredDomains(s.withTimeout(ctx), in)
	return out, registrarErr(err, "")
}

func (s *Service) GetDomain(ctx context.Context, name string) (*backend.RegisteredDomain, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	apex, err := canonicalDomain("name", name)
	if err != nil {
		return nil, err
	}
	out, err := s.client.GetRegisteredDomain(s.withTimeout(ctx), apex)
	return out, registrarErr(err, apex)
}

func (s *Service) ListDomainEvents(ctx context.Context, name string) ([]backend.DomainEvent, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	apex, err := canonicalDomain("name", name)
	if err != nil {
		return nil, err
	}
	out, err := s.client.ListDomainEvents(s.withTimeout(ctx), apex)
	return out, registrarErr(err, apex)
}

func (s *Service) ListDomainContacts(ctx context.Context, search string) ([]backend.DomainContact, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	search = strings.TrimSpace(search)
	if len(search) > 255 {
		return nil, toolerr.New(toolerr.CodeInvalid, "search must be at most 255 characters", "")
	}
	out, err := s.client.ListDomainContacts(s.withTimeout(ctx), search)
	return out, registrarErr(err, "")
}

// unpaidOrderStates are the order states that still need the user to pay.
var unpaidOrderStates = map[string]struct{}{"draft": {}, "quoted": {}, "awaiting_payment": {}}

func (s *Service) GetDomainOrder(ctx context.Context, id string) (*DomainOrderStatus, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	o, err := s.client.GetDomainOrder(s.withTimeout(ctx), strings.TrimSpace(id))
	if err != nil {
		return nil, registrarErr(err, "")
	}
	out := &DomainOrderStatus{Order: o}
	if _, unpaid := unpaidOrderStates[o.State]; unpaid {
		out.CheckoutURL = checkoutURL(o.ID)
	}
	return out, nil
}

// CreateDomainOrder creates a registration order and prices it. It never
// charges: the user reviews the total and terms and pays in the portal.
// Repeating the same request returns the same order (service-side
// idempotency key, like create_virtual_machine).
func (s *Service) CreateDomainOrder(ctx context.Context, in CreateDomainOrderInput) (*DomainOrderResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if len(in.Names) == 0 || len(in.Names) > maxOrderNames {
		return nil, toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("names needs 1 to %d domain names", maxOrderNames), "")
	}
	names, err := uniqueDomains("names", in.Names)
	if err != nil {
		return nil, err
	}
	years := in.Years
	if years == 0 {
		years = 1
	}
	if years < 1 || years > maxDomainYears {
		return nil, toolerr.New(toolerr.CodeInvalid, "years must be between 1 and 10", "")
	}
	contactID := strings.TrimSpace(in.ContactID)
	if contactID != "" {
		if err := validateUUID("contact_id", contactID); err != nil {
			return nil, err
		}
	}
	var nameservers []string
	if len(in.Nameservers) > 0 {
		if nameservers, err = canonicalNameservers(in.Nameservers); err != nil {
			return nil, err
		}
	}
	subject, org := s.createVMScope(ctx)
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	key := s.domainOrders.resolve(strings.Join([]string{
		subject, org, strings.Join(sorted, ","), strconv.Itoa(int(years)),
		optBool(in.AutoRenew), optBool(in.WhoisPrivacy), contactID, strings.Join(nameservers, ","),
	}, "\x1f"), "")
	order, err := s.client.CreateDomainOrder(s.withTimeout(ctx), backend.CreateDomainOrderParams{
		Names:          names,
		Years:          years,
		AutoRenew:      in.AutoRenew,
		WhoisPrivacy:   in.WhoisPrivacy,
		ContactID:      contactID,
		Nameservers:    nameservers,
		IdempotencyKey: key,
	})
	if err != nil {
		return nil, registrarErr(err, "")
	}
	return s.quoteOrder(ctx, order, "")
}

// RenewDomain creates a renew order for a registered domain and prices it.
// Nothing is charged until the user pays in the portal.
func (s *Service) RenewDomain(ctx context.Context, name string, years int32) (*DomainOrderResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	apex, err := canonicalDomain("name", name)
	if err != nil {
		return nil, err
	}
	if years < 1 || years > maxDomainYears {
		return nil, toolerr.New(toolerr.CodeInvalid, "years must be between 1 and 10", "")
	}
	subject, org := s.createVMScope(ctx)
	key := s.domainRenewals.resolve(strings.Join([]string{subject, org, apex, strconv.Itoa(int(years))}, "\x1f"), "")
	order, err := s.client.RenewDomain(s.withTimeout(ctx), backend.RenewDomainParams{Name: apex, Years: years, IdempotencyKey: key})
	if err != nil {
		return nil, registrarErr(err, apex)
	}
	return s.quoteOrder(ctx, order, apex)
}

func (s *Service) quoteOrder(ctx context.Context, order *backend.DomainOrder, domain string) (*DomainOrderResult, error) {
	if order == nil || order.ID == "" {
		return nil, toolerr.New(toolerr.CodeBackend, "order was not created", "")
	}
	out := &DomainOrderResult{Order: order, CheckoutURL: checkoutURL(order.ID)}
	quote, err := s.client.PriceDomainOrder(s.withTimeout(ctx), order.ID)
	if err != nil {
		mapped := toolerr.Map(registrarErr(err, domain))
		out.Next = "The order was created but could not be priced (" + mapped.Message + "). Nothing was charged. " +
			"Call get_domain_order later, or ask the user to open checkout_url."
		return out, nil
	}
	out.Quote = quote
	if quote.TermsURL != "" && strings.HasPrefix(quote.TermsURL, "/") {
		quote.TermsURL = PortalURL + quote.TermsURL
	}
	out.Next = "Nothing was charged. Show the user each line, the total (" + quote.Total + " " + quote.Currency +
		", tax included when known) and the terms. To buy, the user opens checkout_url, accepts the terms" +
		" and pays with a saved card (3-D Secure may be asked). Then call get_domain_order to follow progress."
	for _, l := range quote.Lines {
		if !l.Available {
			out.Next += " Warning: " + l.DomainName + " is not available (" + l.UnavailableReason + ")."
		}
	}
	return out, nil
}

func optBool(b *bool) string {
	if b == nil {
		return ""
	}
	return strconv.FormatBool(*b)
}

// SetDomainNameservers points the domain at NodeRings DNS or at custom nameservers.
func (s *Service) SetDomainNameservers(ctx context.Context, name string, useNodeRings bool, nameservers []string) (*backend.RegisteredDomain, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	apex, err := canonicalDomain("name", name)
	if err != nil {
		return nil, err
	}
	if useNodeRings == (len(nameservers) > 0) {
		return nil, toolerr.New(toolerr.CodeInvalid, "set exactly one of use_noderings_dns or nameservers", "")
	}
	mode := "noderings"
	var hosts []string
	if !useNodeRings {
		mode = "custom"
		if hosts, err = canonicalNameservers(nameservers); err != nil {
			return nil, err
		}
	}
	out, err := s.client.SetDomainNameservers(s.withTimeout(ctx), apex, mode, hosts)
	return out, registrarErr(err, apex)
}

// SetDomainAutoRenew turns automatic renewal on (needs the user's consent to
// renewal charges on the saved card) or off.
func (s *Service) SetDomainAutoRenew(ctx context.Context, name string, autoRenew, mitConsent bool) (*backend.RegisteredDomain, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	apex, err := canonicalDomain("name", name)
	if err != nil {
		return nil, err
	}
	if autoRenew && !mitConsent {
		return nil, toolerr.New(toolerr.CodeInvalid, "turning auto-renew on needs mit_consent=true",
			"tell the user the saved card will be charged the renewal price before each expiry and set mit_consent only after they agree")
	}
	out, err := s.client.SetDomainAutoRenew(s.withTimeout(ctx), backend.SetDomainAutoRenewParams{Name: apex, AutoRenew: autoRenew, MITConsent: autoRenew && mitConsent})
	return out, registrarErr(err, apex)
}

// SetDomainTransferLock locks a domain. Unlocking prepares a transfer away
// and needs a fresh login, so it is only possible in the portal.
func (s *Service) SetDomainTransferLock(ctx context.Context, name string, locked bool) (*backend.RegisteredDomain, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	apex, err := canonicalDomain("name", name)
	if err != nil {
		return nil, err
	}
	if !locked {
		return nil, toolerr.New(toolerr.CodeFailedPrecondition,
			"unlocking a domain is only possible in the NodeRings portal",
			"ask the user to unlock it at "+domainPortalURL(apex))
	}
	out, err := s.client.SetDomainTransferLock(s.withTimeout(ctx), apex, true)
	return out, registrarErr(err, apex)
}

// SetDomainDNSSEC sets the DNSSEC mode: off, managed (NodeRings DNS signs and
// publishes keys) or custom (the user's DNSKEY or DS records).
func (s *Service) SetDomainDNSSEC(ctx context.Context, in SetDomainDNSSECInput) (*backend.RegisteredDomain, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	apex, err := canonicalDomain("name", in.Name)
	if err != nil {
		return nil, err
	}
	if _, ok := backend.CanonicalDNSSECMode(in.Mode); !ok {
		return nil, toolerr.New(toolerr.CodeInvalid, "mode is invalid", "use off, managed, or custom")
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	keys := len(in.DNSKEYs) + len(in.DSRecords)
	switch {
	case mode == "custom" && keys == 0:
		return nil, toolerr.New(toolerr.CodeInvalid, "custom mode needs dnskeys or ds_records", "")
	case mode != "custom" && keys > 0:
		return nil, toolerr.New(toolerr.CodeInvalid, "dnskeys and ds_records are only used with mode custom", "")
	case len(in.DNSKEYs) > maxDNSSECKeys || len(in.DSRecords) > maxDNSSECKeys:
		return nil, toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("at most %d dnskeys and %d ds_records", maxDNSSECKeys, maxDNSSECKeys), "")
	}
	for _, k := range in.DNSKEYs {
		if strings.TrimSpace(k.PublicKey) == "" || k.Algorithm == 0 {
			return nil, toolerr.New(toolerr.CodeInvalid, "each dnskey needs algorithm and public_key", "")
		}
	}
	for _, d := range in.DSRecords {
		if strings.TrimSpace(d.Digest) == "" || d.Algorithm == 0 || d.DigestType == 0 {
			return nil, toolerr.New(toolerr.CodeInvalid, "each ds_record needs key_tag, algorithm, digest_type and digest", "")
		}
	}
	dnskeys := make([]backend.DomainDNSKEY, 0, len(in.DNSKEYs))
	for _, k := range in.DNSKEYs {
		if k.Protocol == 0 {
			k.Protocol = 3
		}
		k.PublicKey = strings.Join(strings.Fields(k.PublicKey), "")
		dnskeys = append(dnskeys, k)
	}
	ds := make([]backend.DomainDS, 0, len(in.DSRecords))
	for _, d := range in.DSRecords {
		d.Digest = strings.ToUpper(strings.Join(strings.Fields(d.Digest), ""))
		ds = append(ds, d)
	}
	out, err := s.client.SetDomainDNSSEC(s.withTimeout(ctx), backend.SetDomainDNSSECParams{Name: apex, Mode: mode, DNSKEYs: dnskeys, DSRecords: ds})
	return out, registrarErr(err, apex)
}
