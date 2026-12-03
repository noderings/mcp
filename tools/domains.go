package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"
	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type searchDomainsArgs struct {
	Keywords           []string `json:"keywords" jsonschema:"required,description=1-5 entries. Each is a full domain (evergreencoffee.com)\\, a label (evergreencoffee)\\, or two or three short keywords you extracted from the user's sentence (evergreen coffee). Do not pass the whole sentence"`
	TLDs               []string `json:"tlds,omitempty" jsonschema:"description=Only these extensions without the dot\\, e.g. [\"com\"\\,\"io\"]; empty = NodeRings' featured extensions"`
	IncludeSuggestions bool     `json:"include_suggestions,omitempty" jsonschema:"description=Also return similar available names suggested by the registry"`
}

type checkDomainsArgs struct {
	Names []string `json:"names" jsonschema:"required,description=1-25 full domain names to check live\\, e.g. [\"example.com\"]"`
}

type listTLDPricesArgs struct {
	FeaturedOnly bool     `json:"featured_only,omitempty" jsonschema:"description=Only NodeRings' featured extensions"`
	TLDs         []string `json:"tlds,omitempty" jsonschema:"description=Only these extensions without the dot\\, e.g. [\"com\"\\,\"dev\"]"`
}

type listDomainsArgs struct {
	Search         string `json:"search,omitempty" jsonschema:"description=Substring of the domain name"`
	ExpiringSoon   bool   `json:"expiring_soon,omitempty" jsonschema:"description=Only domains that must be renewed within 30 days"`
	NeedsAttention bool   `json:"needs_attention,omitempty" jsonschema:"description=Only domains with a hold\\, pending verification\\, failed renewal or pending transfer out"`
}

type domainNameArgs struct {
	Name string `json:"name" jsonschema:"required,description=Registered domain name\\, e.g. example.com"`
}

type listDomainContactsArgs struct {
	Search string `json:"search,omitempty" jsonschema:"description=Match on name\\, organization or label"`
}

func RegisterDomains(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("search_domains", "Search domain names to register on NodeRings. When the user describes what they want in a sentence (\"a domain for my evergreen coffee shop\"), extract the key words yourself and pass them as keywords. Returns one row per name with availability (available, taken, premium, unsupported, reserved, invalid, blocked, unknown), first_year_price and renewal_price (tax exclusive) and notes such as price_gap_warning or eligibility. Always tell the user the renewal price as well as the first-year price.",
		func(ctx context.Context, args searchDomainsArgs) ([]backend.DomainSearchResult, error) {
			return svc.SearchDomains(ctx, args.Keywords, args.TLDs, args.IncludeSuggestions)
		},
		readOnlyOpts("search_domains")).Register(s)

	noderingsmcp.MustTool("check_domains", "Check live availability and prices of exact domain names (uncached). Use before create_domain_order when the search result may be stale.",
		func(ctx context.Context, args checkDomainsArgs) ([]backend.DomainSearchResult, error) {
			return svc.CheckDomains(ctx, args.Names)
		},
		readOnlyOpts("check_domains")).Register(s)

	noderingsmcp.MustTool("list_tld_prices", "List the public domain price list per extension: register, renew, transfer, restore and privacy prices (tax exclusive), allowed years and eligibility rules.",
		func(ctx context.Context, args listTLDPricesArgs) ([]backend.TLDPrice, error) {
			return svc.ListTLDPrices(ctx, args.FeaturedOnly, args.TLDs)
		},
		readOnlyOpts("list_tld_prices")).Register(s)

	noderingsmcp.MustTool("list_domains", "List domains registered through NodeRings by this organization, with state, holds, expiry, auto-renew, transfer lock, nameservers and DNSSEC.",
		func(ctx context.Context, args listDomainsArgs) ([]backend.RegisteredDomain, error) {
			return svc.ListDomains(ctx, backend.ListRegisteredDomainsParams{
				Search: args.Search, ExpiringSoon: args.ExpiringSoon, NeedsAttention: args.NeedsAttention,
			})
		},
		readOnlyOpts("list_domains")).Register(s)

	noderingsmcp.MustTool("get_domain", "Get a registered domain by name: state, holds, expiry and renew-by dates, renewal price, auto-renew, transfer lock, nameservers, DNS zone id and DNSSEC status. Contact details and transfer auth codes are not returned; auth codes are only shown in the NodeRings portal.",
		func(ctx context.Context, args domainNameArgs) (*backend.RegisteredDomain, error) {
			return svc.GetDomain(ctx, args.Name)
		},
		readOnlyOpts("get_domain")).Register(s)

	noderingsmcp.MustTool("list_domain_events", "List the activity log of a registered domain (newest first): registrations, renewals, nameserver, lock and DNSSEC changes, with who made them.",
		func(ctx context.Context, args domainNameArgs) ([]backend.DomainEvent, error) {
			return svc.ListDomainEvents(ctx, args.Name)
		},
		readOnlyOpts("list_domain_events")).Register(s)

	noderingsmcp.MustTool("list_domain_contacts", "List the organization's registrant contacts (id, label, name, organization, country, default flag). Use an id as create_domain_order.contact_id; contacts are created in the NodeRings portal.",
		func(ctx context.Context, args listDomainContactsArgs) ([]backend.DomainContact, error) {
			return svc.ListDomainContacts(ctx, args.Search)
		},
		readOnlyOpts("list_domain_contacts")).Register(s)

	noderingsmcp.MustTool("get_domain_order", "Get a domain order by UUID: state (draft, quoted, awaiting_payment, authorized, in_review, processing, completed, partially_completed, failed, canceled, expired), totals and per-domain progress. checkout_url is set while the order still needs payment.",
		func(ctx context.Context, args idArgs) (*service.DomainOrderStatus, error) {
			return svc.GetDomainOrder(ctx, args.ID)
		},
		readOnlyOpts("get_domain_order")).Register(s)
}

type createDomainOrderArgs struct {
	Names        []string `json:"names" jsonschema:"required,description=1-10 available domain names to register\\, from search_domains or check_domains"`
	Years        int32    `json:"years,omitempty" jsonschema:"description=Registration years for every name\\, 1-10 (default 1)"`
	AutoRenew    *bool    `json:"auto_renew,omitempty" jsonschema:"description=Renew automatically before expiry with the saved card (default true). The user consents to these charges at checkout"`
	WhoisPrivacy *bool    `json:"whois_privacy,omitempty" jsonschema:"description=Add WHOIS privacy where the extension allows it (may cost extra per year)"`
	ContactID    string   `json:"contact_id,omitempty" jsonschema:"description=Registrant contact UUID from list_domain_contacts; default is the organization's default contact"`
	Nameservers  []string `json:"nameservers,omitempty" jsonschema:"description=2-13 custom nameserver host names. Omit to use NodeRings DNS (a DNS zone is created automatically)"`
}

type renewDomainArgs struct {
	Name  string `json:"name" jsonschema:"required,description=Registered domain name\\, e.g. example.com"`
	Years int32  `json:"years" jsonschema:"required,description=Years to add\\, 1-10 (the total registration cannot exceed 10 years)"`
}

type setDomainNameserversArgs struct {
	Name            string   `json:"name" jsonschema:"required,description=Registered domain name"`
	UseNodeRingsDNS bool     `json:"use_noderings_dns,omitempty" jsonschema:"description=Point the domain at NodeRings DNS"`
	Nameservers     []string `json:"nameservers,omitempty" jsonschema:"description=2-13 custom nameserver host names (instead of use_noderings_dns)"`
}

type setDomainAutoRenewArgs struct {
	Name       string `json:"name" jsonschema:"required,description=Registered domain name"`
	AutoRenew  bool   `json:"auto_renew" jsonschema:"required,description=true to renew automatically\\, false to let the domain expire unless renewed by hand"`
	MITConsent bool   `json:"mit_consent,omitempty" jsonschema:"description=Required when auto_renew is true: the user agreed that NodeRings charges the saved card the renewal price before each expiry"`
}

type setDomainTransferLockArgs struct {
	Name   string `json:"name" jsonschema:"required,description=Registered domain name"`
	Locked bool   `json:"locked" jsonschema:"required,description=true to lock. Unlocking (false) is refused here: it is only possible in the NodeRings portal"`
}

type setDomainDNSSECArgs struct {
	Name      string                 `json:"name" jsonschema:"required,description=Registered domain name"`
	Mode      string                 `json:"mode" jsonschema:"required,description=off\\, managed (NodeRings DNS signs the zone and publishes the keys)\\, or custom (your own DNSKEY or DS records for custom nameservers)"`
	DNSKEYs   []backend.DomainDNSKEY `json:"dnskeys,omitempty" jsonschema:"description=custom mode: DNSKEY records (flags\\, protocol 3\\, algorithm\\, public_key)"`
	DSRecords []backend.DomainDS     `json:"ds_records,omitempty" jsonschema:"description=custom mode: DS records where the extension accepts them"`
}

func RegisterDomainWrites(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("create_domain_order", "Start registering domain names: creates an order and prices it with tax. NOTHING IS CHARGED by this tool. Payment is card only and happens in the NodeRings portal: show the user the lines, the total, the renewal prices and the terms, then give them checkout_url to review, accept the terms and pay. Calling again with the same arguments returns the same order.",
		func(ctx context.Context, args createDomainOrderArgs) (*service.DomainOrderResult, error) {
			return svc.CreateDomainOrder(ctx, service.CreateDomainOrderInput{
				Names:        args.Names,
				Years:        args.Years,
				AutoRenew:    args.AutoRenew,
				WhoisPrivacy: args.WhoisPrivacy,
				ContactID:    args.ContactID,
				Nameservers:  args.Nameservers,
			})
		},
		writeOpts("create_domain_order", false, true)).Register(s)

	noderingsmcp.MustTool("renew_domain", "Renew a registered domain for more years: creates a renew order and prices it. NOTHING IS CHARGED by this tool; the user pays at checkout_url in the NodeRings portal. Calling again with the same arguments returns the same order.",
		func(ctx context.Context, args renewDomainArgs) (*service.DomainOrderResult, error) {
			return svc.RenewDomain(ctx, args.Name, args.Years)
		},
		writeOpts("renew_domain", false, true)).Register(s)

	noderingsmcp.MustTool("set_domain_nameservers", "Change a domain's nameservers at the registry: NodeRings DNS (use_noderings_dns) or 2-13 custom host names. The domain stops resolving if the new nameservers do not serve its zone. Confirm with the user before calling.",
		func(ctx context.Context, args setDomainNameserversArgs) (*backend.RegisteredDomain, error) {
			return svc.SetDomainNameservers(ctx, args.Name, args.UseNodeRingsDNS, args.Nameservers)
		},
		writeOpts("set_domain_nameservers", true, true)).Register(s)

	noderingsmcp.MustTool("set_domain_auto_renew", "Turn automatic renewal on or off. Turning it on needs mit_consent=true: ask the user first, because the saved card is then charged the renewal price before each expiry. With it off, the domain expires unless renewed with renew_domain.",
		func(ctx context.Context, args setDomainAutoRenewArgs) (*backend.RegisteredDomain, error) {
			return svc.SetDomainAutoRenew(ctx, args.Name, args.AutoRenew, args.MITConsent)
		},
		writeOpts("set_domain_auto_renew", true, true)).Register(s)

	noderingsmcp.MustTool("set_domain_transfer_lock", "Turn the registrar transfer lock on, which blocks transfers to another registrar. Unlocking is refused here and returns the portal link: it prepares a transfer away and needs the user to sign in again.",
		func(ctx context.Context, args setDomainTransferLockArgs) (*backend.RegisteredDomain, error) {
			return svc.SetDomainTransferLock(ctx, args.Name, args.Locked)
		},
		writeOpts("set_domain_transfer_lock", false, true)).Register(s)

	noderingsmcp.MustTool("set_domain_dnssec", "Set DNSSEC for a registered domain: managed (NodeRings DNS signs the zone and publishes the keys at the registry), custom (the user's DNSKEY or DS records) or off. Turning it off or changing keys while the parent still has an old DS record breaks resolution for validating resolvers; confirm with the user before calling.",
		func(ctx context.Context, args setDomainDNSSECArgs) (*backend.RegisteredDomain, error) {
			return svc.SetDomainDNSSEC(ctx, service.SetDomainDNSSECInput{
				Name: args.Name, Mode: args.Mode, DNSKEYs: args.DNSKEYs, DSRecords: args.DSRecords,
			})
		},
		writeOpts("set_domain_dnssec", true, true)).Register(s)
}
