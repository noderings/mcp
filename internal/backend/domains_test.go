package backend

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestHTTPDomainRoutes(t *testing.T) {
	type call struct{ method, path, query, body string }
	var calls []call
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, call{r.Method, r.URL.Path, r.URL.RawQuery, string(b)})
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/registrar/search":
			_, _ = io.WriteString(w, `{"results":[{"name":"evergreencoffee.com","tld":"com","availability":"DOMAIN_AVAILABILITY_AVAILABLE","currency":"USD","firstYearPrice":"10.46","renewalPrice":"12.00","priceGapWarning":true}]}`)
		case "/v1/registrar/orders":
			_, _ = io.WriteString(w, `{"id":"o-1","state":"DOMAIN_ORDER_STATE_DRAFT","items":[{"id":"i-1","kind":"DOMAIN_ORDER_ITEM_KIND_REGISTER","domainName":"evergreencoffee.com","years":1}]}`)
		case "/v1/registrar/orders/o-1/price":
			_, _ = io.WriteString(w, `{"orderId":"o-1","currency":"USD","total":"10.46","termsVersion":"2026-12","mitConsentRequired":true,"lines":[{"domainName":"evergreencoffee.com","kind":"DOMAIN_ORDER_ITEM_KIND_REGISTER","years":1,"available":true}]}`)
		case "/v1/registrar/domains/example.com/nameservers":
			_, _ = io.WriteString(w, `{"name":"example.com","state":"REGISTERED_DOMAIN_STATE_ACTIVE","nsMode":"DOMAIN_NS_MODE_CUSTOM","nameservers":["ns1.example.net","ns2.example.net"],"expiresAt":"2027-12-03T00:00:00Z","holds":["DOMAIN_HOLD_VERIFICATION"]}`)
		case "/v1/registrar/domains/example.com/lock":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"code":9,"message":"Sign in again to continue.","details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"REAUTH_REQUIRED","domain":"registrar.noderings.com","metadata":{"k":"v"}}]}`)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	t.Cleanup(ts.Close)

	c, err := Dial(context.Background(), DialOptions{HTTPURL: ts.URL, TokenSource: staticToken("sa"), Timeout: time.Second})
	require.NoError(t, err)
	ctx := context.Background()

	rows, err := c.SearchDomains(ctx, "evergreen coffee", []string{"com"}, true)
	require.NoError(t, err)
	require.Equal(t, "available", rows[0].Availability)
	require.Equal(t, "12.00", rows[0].RenewalPrice)
	require.True(t, rows[0].PriceGapWarning)
	require.Equal(t, http.MethodPost, calls[0].method)
	var search map[string]any
	require.NoError(t, json.Unmarshal([]byte(calls[0].body), &search))
	require.Equal(t, "evergreen coffee", search["query"])
	require.Equal(t, true, search["includeSuggestions"])

	auto := true
	order, err := c.CreateDomainOrder(ctx, CreateDomainOrderParams{Names: []string{"evergreencoffee.com"}, Years: 1, AutoRenew: &auto, IdempotencyKey: "key-12345"})
	require.NoError(t, err)
	require.Equal(t, "draft", order.State)
	require.Equal(t, "register", order.Items[0].Kind)
	var create map[string]any
	require.NoError(t, json.Unmarshal([]byte(calls[1].body), &create))
	require.Equal(t, "key-12345", create["idempotencyKey"])
	require.Equal(t, "DOMAIN_NS_MODE_NODERINGS", create["nsMode"])
	require.NotContains(t, calls[1].body, "paymentMethod")

	quote, err := c.PriceDomainOrder(ctx, "o-1")
	require.NoError(t, err)
	require.Equal(t, "10.46", quote.Total)
	require.True(t, quote.MITConsentRequired)
	require.Equal(t, http.MethodPost, calls[2].method)

	d, err := c.SetDomainNameservers(ctx, "example.com", "custom", []string{"ns1.example.net", "ns2.example.net"})
	require.NoError(t, err)
	require.Equal(t, http.MethodPut, calls[3].method)
	require.Equal(t, "custom", d.NameserverMode)
	require.Equal(t, "active", d.State)
	require.Equal(t, []string{"verification"}, d.Holds)
	require.Equal(t, "2027-12-03T00:00:00Z", d.ExpiresAt)

	_, err = c.SetDomainTransferLock(ctx, "example.com", true)
	require.Error(t, err)
	st, _ := status.FromError(err)
	require.Equal(t, codes.FailedPrecondition, st.Code())
	reason, meta := ErrorReason(err)
	require.Equal(t, "REAUTH_REQUIRED", reason)
	require.Equal(t, "v", meta["k"])
}

func TestErrorReasonWithoutDetails(t *testing.T) {
	reason, meta := ErrorReason(status.Error(codes.FailedPrecondition, "x"))
	require.Empty(t, reason)
	require.Nil(t, meta)
	reason, _ = ErrorReason(io.EOF)
	require.Empty(t, reason)
}
