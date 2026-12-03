package service

import (
	"testing"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func domainFake() *backend.Fake {
	return &backend.Fake{
		DomainResults: []backend.DomainSearchResult{
			{Name: "evergreencoffee.com", TLD: "com", Availability: "available", Currency: "USD", FirstYearPrice: "10.46", RenewalPrice: "10.46", ExactMatch: true},
			{Name: "evergreencoffee.io", TLD: "io", Availability: "taken"},
			{Name: "evergreen.com", TLD: "com", Availability: "taken"},
		},
		TLDPrices: []backend.TLDPrice{
			{TLD: "com", Currency: "USD", RegisterPrice: "10.46", RenewPrice: "10.46", Featured: true},
			{TLD: "dev", Currency: "USD", RegisterPrice: "14.00", RenewPrice: "14.00"},
		},
		Domains: []backend.RegisteredDomain{
			{ID: "11111111-1111-1111-1111-111111111111", Name: "example.com", State: "active", TransferLock: true, AutoRenew: true},
		},
	}
}

func requireCode(t *testing.T, err error, code toolerr.Code) {
	t.Helper()
	_ = mappedCode(t, err, code)
}

// mappedCode asserts the tool error code and returns the mapped error.
func mappedCode(t *testing.T, err error, code toolerr.Code) toolerr.Error {
	t.Helper()
	require.Error(t, err)
	te := toolerr.Map(err)
	require.Equal(t, code, te.Code, te.Message)
	return te
}

func TestSearchDomainsMergesKeywords(t *testing.T) {
	fake := domainFake()
	svc := New(fake)
	out, err := svc.SearchDomains(testCtx(), []string{" evergreen   coffee ", "evergreencoffee.com", "evergreen"}, nil, false)
	require.NoError(t, err)
	require.Equal(t, []string{"evergreen coffee", "evergreencoffee.com", "evergreen"}, fake.SearchDomainsQueries)
	names := make([]string, 0, len(out))
	for _, r := range out {
		names = append(names, r.Name)
	}
	// evergreencoffee.* came back twice; each name is listed once.
	require.Equal(t, []string{"evergreencoffee.com", "evergreencoffee.io", "evergreen.com"}, names)
	require.Equal(t, "10.46", out[0].RenewalPrice)
}

func TestSearchDomainsValidates(t *testing.T) {
	fake := domainFake()
	svc := New(fake)
	_, err := svc.SearchDomains(testCtx(), []string{" "}, nil, false)
	requireCode(t, err, toolerr.CodeInvalid)
	_, err = svc.SearchDomains(testCtx(), []string{"a", "b", "c", "d", "e", "f"}, nil, false)
	requireCode(t, err, toolerr.CodeInvalid)
	_, err = svc.SearchDomains(testCtx(), []string{"coffee"}, []string{"c om"}, false)
	requireCode(t, err, toolerr.CodeInvalid)
	require.Empty(t, fake.SearchDomainsQueries)

	out, err := svc.SearchDomains(testCtx(), []string{"evergreencoffee"}, []string{".IO"}, false)
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Equal(t, "evergreencoffee.io", out[0].Name)
}

func TestCheckDomainsCanonicalizes(t *testing.T) {
	svc := New(domainFake())
	out, err := svc.CheckDomains(testCtx(), []string{"EverGreenCoffee.com.", "evergreencoffee.com"})
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Equal(t, "available", out[0].Availability)

	_, err = svc.CheckDomains(testCtx(), []string{"not a domain"})
	requireCode(t, err, toolerr.CodeInvalid)
	_, err = svc.CheckDomains(testCtx(), nil)
	requireCode(t, err, toolerr.CodeInvalid)
}

func TestListTLDPricesFilters(t *testing.T) {
	svc := New(domainFake())
	out, err := svc.ListTLDPrices(testCtx(), false, []string{"dev"})
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Equal(t, "dev", out[0].TLD)

	out, err = svc.ListTLDPrices(testCtx(), true, nil)
	require.NoError(t, err)
	require.Len(t, out, 1)
	require.Equal(t, "com", out[0].TLD)
}

func TestCreateDomainOrderQuotesAndNeverCharges(t *testing.T) {
	fake := domainFake()
	svc := New(fake)
	in := CreateDomainOrderInput{Names: []string{"EvergreenCoffee.com"}, Years: 2}
	out, err := svc.CreateDomainOrder(testCtx(), in)
	require.NoError(t, err)
	require.False(t, out.Charged)
	require.Equal(t, "https://noderings.com/domains/checkout/"+out.Order.ID, out.CheckoutURL)
	require.NotNil(t, out.Quote)
	require.Equal(t, "20.00", out.Quote.Total)
	require.True(t, out.Quote.MITConsentRequired)
	require.Equal(t, "https://noderings.com/legal/domain-terms", out.Quote.TermsURL)
	require.Contains(t, out.Next, "Nothing was charged")

	got := fake.LastCreateDomainOrder
	require.Equal(t, []string{"evergreencoffee.com"}, got.Names)
	require.Equal(t, int32(2), got.Years)
	require.Empty(t, got.Nameservers)
	require.NotEmpty(t, got.IdempotencyKey)

	// Same intent, same key, same order.
	again, err := svc.CreateDomainOrder(testCtx(), in)
	require.NoError(t, err)
	require.Equal(t, out.Order.ID, again.Order.ID)
	require.Equal(t, got.IdempotencyKey, fake.LastCreateDomainOrder.IdempotencyKey)

	// A different intent gets a new key.
	in.Years = 3
	other, err := svc.CreateDomainOrder(testCtx(), in)
	require.NoError(t, err)
	require.NotEqual(t, out.Order.ID, other.Order.ID)
}

func TestCreateDomainOrderValidates(t *testing.T) {
	fake := domainFake()
	svc := New(fake)
	cases := []CreateDomainOrderInput{
		{},
		{Names: []string{"bad name"}},
		{Names: []string{"example.com"}, Years: 11},
		{Names: []string{"example.com"}, ContactID: "nope"},
		{Names: []string{"example.com"}, Nameservers: []string{"ns1.example.net"}},
		{Names: []string{"example.com"}, Nameservers: []string{"ns1.example.net", "ns1.example.net"}},
	}
	for _, in := range cases {
		_, err := svc.CreateDomainOrder(testCtx(), in)
		requireCode(t, err, toolerr.CodeInvalid)
	}
	require.Zero(t, fake.CreateDomainOrderCalls)

	_, err := svc.CreateDomainOrder(testCtx(), CreateDomainOrderInput{
		Names: []string{"example.org"}, Nameservers: []string{"NS1.example.net.", "ns2.example.net"},
	})
	require.NoError(t, err)
	require.Equal(t, []string{"ns1.example.net", "ns2.example.net"}, fake.LastCreateDomainOrder.Nameservers)
}

func TestRenewDomainCreatesOrder(t *testing.T) {
	fake := domainFake()
	svc := New(fake)
	out, err := svc.RenewDomain(testCtx(), "Example.com", 1)
	require.NoError(t, err)
	require.Equal(t, "example.com", fake.LastRenewDomain.Name)
	require.Equal(t, 1, fake.PriceDomainOrderCalls)
	require.Contains(t, out.CheckoutURL, out.Order.ID)
	require.False(t, out.Charged)

	_, err = svc.RenewDomain(testCtx(), "example.com", 0)
	requireCode(t, err, toolerr.CodeInvalid)
	require.Equal(t, 1, fake.RenewDomainCalls)
}

func TestGetDomainOrderCheckoutURLOnlyWhileUnpaid(t *testing.T) {
	fake := domainFake()
	svc := New(fake)
	created, err := svc.CreateDomainOrder(testCtx(), CreateDomainOrderInput{Names: []string{"evergreencoffee.com"}})
	require.NoError(t, err)

	st, err := svc.GetDomainOrder(testCtx(), created.Order.ID)
	require.NoError(t, err)
	require.Equal(t, "quoted", st.Order.State)
	require.NotEmpty(t, st.CheckoutURL)

	fake.DomainOrders[created.Order.ID].State = "completed"
	st, err = svc.GetDomainOrder(testCtx(), created.Order.ID)
	require.NoError(t, err)
	require.Empty(t, st.CheckoutURL)
}

func TestSetDomainNameservers(t *testing.T) {
	fake := domainFake()
	svc := New(fake)
	_, err := svc.SetDomainNameservers(testCtx(), "example.com", true, []string{"ns1.example.net", "ns2.example.net"})
	requireCode(t, err, toolerr.CodeInvalid)
	_, err = svc.SetDomainNameservers(testCtx(), "example.com", false, nil)
	requireCode(t, err, toolerr.CodeInvalid)
	require.Zero(t, fake.DomainWriteCalls)

	d, err := svc.SetDomainNameservers(testCtx(), "example.com", false, []string{"ns1.example.net", "ns2.example.net"})
	require.NoError(t, err)
	require.Equal(t, "custom", d.NameserverMode)
	d, err = svc.SetDomainNameservers(testCtx(), "example.com", true, nil)
	require.NoError(t, err)
	require.Equal(t, "noderings", d.NameserverMode)
	require.Empty(t, d.Nameservers)
}

func TestSetDomainAutoRenewNeedsConsent(t *testing.T) {
	fake := domainFake()
	svc := New(fake)
	_, err := svc.SetDomainAutoRenew(testCtx(), "example.com", true, false)
	te := mappedCode(t, err, toolerr.CodeInvalid)
	require.Contains(t, te.Message, "mit_consent")
	require.Zero(t, fake.DomainWriteCalls)

	d, err := svc.SetDomainAutoRenew(testCtx(), "example.com", false, false)
	require.NoError(t, err)
	require.False(t, d.AutoRenew)
	d, err = svc.SetDomainAutoRenew(testCtx(), "example.com", true, true)
	require.NoError(t, err)
	require.True(t, d.AutoRenew)
}

func TestSetDomainTransferLockUnlockIsPortalOnly(t *testing.T) {
	fake := domainFake()
	svc := New(fake)
	_, err := svc.SetDomainTransferLock(testCtx(), "example.com", false)
	te := mappedCode(t, err, toolerr.CodeFailedPrecondition)
	require.Contains(t, te.Hint, "https://noderings.com/organization/domains/example.com")
	require.Zero(t, fake.DomainWriteCalls)

	d, err := svc.SetDomainTransferLock(testCtx(), "example.com", true)
	require.NoError(t, err)
	require.True(t, d.TransferLock)
}

func TestSetDomainDNSSECValidates(t *testing.T) {
	fake := domainFake()
	svc := New(fake)
	key := backend.DomainDNSKEY{Flags: 257, Algorithm: 13, PublicKey: "abc def"}
	bad := []SetDomainDNSSECInput{
		{Name: "example.com", Mode: "sometimes"},
		{Name: "example.com", Mode: "custom"},
		{Name: "example.com", Mode: "managed", DNSKEYs: []backend.DomainDNSKEY{key}},
		{Name: "example.com", Mode: "custom", DNSKEYs: []backend.DomainDNSKEY{{Flags: 257}}},
		{Name: "example.com", Mode: "custom", DSRecords: []backend.DomainDS{{KeyTag: 1, Algorithm: 13}}},
	}
	for _, in := range bad {
		_, err := svc.SetDomainDNSSEC(testCtx(), in)
		requireCode(t, err, toolerr.CodeInvalid)
	}
	require.Zero(t, fake.DomainWriteCalls)

	_, err := svc.SetDomainDNSSEC(testCtx(), SetDomainDNSSECInput{Name: "example.com", Mode: "Custom", DNSKEYs: []backend.DomainDNSKEY{key}})
	require.NoError(t, err)
	got := fake.LastSetDomainDNSSEC
	require.Equal(t, "custom", got.Mode)
	require.Equal(t, uint32(3), got.DNSKEYs[0].Protocol)
	require.Equal(t, "abcdef", got.DNSKEYs[0].PublicKey)

	d, err := svc.SetDomainDNSSEC(testCtx(), SetDomainDNSSECInput{Name: "example.com", Mode: "managed"})
	require.NoError(t, err)
	require.Equal(t, "managed", d.DNSSEC.Mode)
}

func withReason(code codes.Code, msg, reason string, meta map[string]string) error {
	st, err := status.New(code, msg).WithDetails(&errdetails.ErrorInfo{Reason: reason, Metadata: meta})
	if err != nil {
		panic(err)
	}
	return st.Err()
}

func TestRegistrarErrorReasons(t *testing.T) {
	fake := domainFake()
	svc := New(fake)

	fake.Err = withReason(codes.FailedPrecondition, "Sign in again to continue.", "REAUTH_REQUIRED", nil)
	_, err := svc.SetDomainTransferLock(testCtx(), "example.com", true)
	te := mappedCode(t, err, toolerr.CodeFailedPrecondition)
	require.Contains(t, te.Hint, "https://noderings.com/organization/domains/example.com")

	fake.Err = withReason(codes.FailedPrecondition, "This domain is on hold. Contact support.", "DOMAIN_ON_HOLD", map[string]string{"hold": "abuse"})
	_, err = svc.SetDomainAutoRenew(testCtx(), "example.com", false, false)
	te = mappedCode(t, err, toolerr.CodeFailedPrecondition)
	require.Equal(t, "This domain is on hold. Contact support.", te.Message)
	require.Contains(t, te.Hint, "noderings.com")

	// Product-copy InvalidArgument messages are kept.
	fake.Err = status.Error(codes.InvalidArgument, "Use 2 to 13 nameservers.")
	_, err = svc.SetDomainNameservers(testCtx(), "example.com", false, []string{"ns1.example.net", "ns2.example.net"})
	te = mappedCode(t, err, toolerr.CodeInvalid)
	require.Equal(t, "Use 2 to 13 nameservers.", te.Message)
}

func TestCreateDomainOrderPriceFailureStillReturnsOrder(t *testing.T) {
	fake := domainFake()
	fake.PriceErr = status.Error(codes.Unavailable, "registrar down")
	svc := New(fake)
	out, err := svc.CreateDomainOrder(testCtx(), CreateDomainOrderInput{Names: []string{"evergreencoffee.com"}})
	require.NoError(t, err)
	require.Nil(t, out.Quote)
	require.False(t, out.Charged)
	require.NotEmpty(t, out.Order.ID)
	require.Contains(t, out.Next, "could not be priced")
	require.NotContains(t, out.Next, "registrar down")
}

func TestDomainToolsRequireAuth(t *testing.T) {
	svc := New(domainFake())
	_, err := svc.SearchDomains(t.Context(), []string{"coffee"}, nil, false)
	requireCode(t, err, toolerr.CodeUnauthenticated)
	_, err = svc.CreateDomainOrder(t.Context(), CreateDomainOrderInput{Names: []string{"example.com"}})
	requireCode(t, err, toolerr.CodeUnauthenticated)
}
