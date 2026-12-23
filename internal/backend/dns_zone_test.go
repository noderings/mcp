package backend

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

// stubDNSZones embeds the generated client so only CreateDnsZone needs a body.
type stubDNSZones struct {
	protov1.DnsZoneServiceClient
	gotName string
	resp    *protov1.CreateDnsZoneResponse
	err     error
}

func (s *stubDNSZones) CreateDnsZone(_ context.Context, in *protov1.CreateDnsZoneRequest, _ ...grpc.CallOption) (*protov1.CreateDnsZoneResponse, error) { //nolint:revive // var-naming: the name comes from the generated gRPC client interface
	s.gotName = in.GetName()
	if s.err != nil {
		return nil, s.err
	}
	return s.resp, nil
}

func TestGRPCCreateDNSZone(t *testing.T) {
	t.Run("maps_zone_and_sends_only_the_name", func(t *testing.T) {
		stub := &stubDNSZones{resp: &protov1.CreateDnsZoneResponse{Zone: &protov1.DnsZone{
			Id:                  "zone-1",
			Name:                "example.com",
			State:               protov1.DnsZoneState_DNS_ZONE_STATE_PENDING_NS,
			AssignedNameservers: []string{"ns1.example.net", "ns2.example.net"},
			UnicastNameservers:  []string{"unicast.example.net"},
		}}}
		c := &grpcClient{timeout: time.Second, dnsZones: stub}

		got, err := c.CreateDNSZone(context.Background(), "example.com")
		require.NoError(t, err)
		require.Equal(t, &DNSZoneSummary{
			ID: "zone-1", Name: "example.com", Status: "DNS_ZONE_STATE_PENDING_NS",
			Nameservers: []string{"ns1.example.net", "ns2.example.net"},
		}, got)
		require.Equal(t, "example.com", stub.gotName)
	})

	t.Run("missing_zone_in_response_is_not_found", func(t *testing.T) {
		c := &grpcClient{timeout: time.Second, dnsZones: &stubDNSZones{resp: &protov1.CreateDnsZoneResponse{}}}

		_, err := c.CreateDNSZone(context.Background(), "example.com")
		require.Error(t, err)
		require.Equal(t, toolerr.CodeNotFound, toolerr.Map(err).Code)
	})

	t.Run("backend_error_is_returned_unchanged", func(t *testing.T) {
		want := status.Error(codes.AlreadyExists, "Domain already hosted.")
		c := &grpcClient{timeout: time.Second, dnsZones: &stubDNSZones{err: want}}

		_, err := c.CreateDNSZone(context.Background(), "example.com")
		require.Equal(t, want, err)
	})
}

func TestHTTPCreateDNSZone(t *testing.T) {
	t.Run("posts_name_and_maps_zone", func(t *testing.T) {
		c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodPost, r.Method)
			require.Equal(t, "/v1/dns/zones", r.URL.Path)
			require.Equal(t, "Bearer sa-jwt", r.Header.Get("Authorization"))

			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			var sent map[string]any
			require.NoError(t, json.Unmarshal(body, &sent))
			require.Equal(t, "example.com", sent["name"])
			require.NotContains(t, sent, "records", "create_dns_zone must create a blank zone")

			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"zone":{"id":"zone-1","name":"example.com","state":"DNS_ZONE_STATE_PENDING_NS","assignedNameservers":["ns1.example.net","ns2.example.net"]}}`)
		})

		got, err := c.CreateDNSZone(context.Background(), "example.com")
		require.NoError(t, err)
		require.Equal(t, &DNSZoneSummary{
			ID: "zone-1", Name: "example.com", Status: "DNS_ZONE_STATE_PENDING_NS",
			Nameservers: []string{"ns1.example.net", "ns2.example.net"},
		}, got)
	})

	t.Run("missing_zone_in_response_is_not_found", func(t *testing.T) {
		c := newCatalogHTTPClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{}`)
		})

		_, err := c.CreateDNSZone(context.Background(), "example.com")
		require.Error(t, err)
		require.Equal(t, toolerr.CodeNotFound, toolerr.Map(err).Code)
	})

	t.Run("gateway_already_exists_maps_to_already_exists", func(t *testing.T) {
		c := newCatalogHTTPClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"code":6,"message":"Domain already hosted."}`)
		})

		_, err := c.CreateDNSZone(context.Background(), "example.com")
		require.Error(t, err)
		te := toolerr.Map(err)
		require.Equal(t, toolerr.CodeAlreadyExists, te.Code)
		require.Equal(t, "Domain already hosted.", te.Message)
	})
}
