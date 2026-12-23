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
	"google.golang.org/protobuf/types/known/timestamppb"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

// stubDNSPools embeds the generated client and records what each call sent.
type stubDNSPools struct {
	protov1.DnsPoolServiceClient
	gotList   *protov1.ListDnsPoolsRequest
	gotCreate *protov1.CreateDnsPoolRequest
	gotUpdate *protov1.UpdateDnsPoolRequest
	gotDelete *protov1.DeleteDnsPoolRequest
	list      *protov1.ListDnsPoolsResponse
	detail    *protov1.DnsPoolDetail
	err       error
}

func (s *stubDNSPools) ListDnsPools(_ context.Context, in *protov1.ListDnsPoolsRequest, _ ...grpc.CallOption) (*protov1.ListDnsPoolsResponse, error) { //nolint:revive // var-naming: the name comes from the generated gRPC client interface
	s.gotList = in
	return s.list, s.err
}

func (s *stubDNSPools) GetDnsPool(_ context.Context, _ *protov1.GetDnsPoolRequest, _ ...grpc.CallOption) (*protov1.DnsPoolDetail, error) { //nolint:revive // var-naming: the name comes from the generated gRPC client interface
	return s.detail, s.err
}

func (s *stubDNSPools) CreateDnsPool(_ context.Context, in *protov1.CreateDnsPoolRequest, _ ...grpc.CallOption) (*protov1.DnsPoolDetail, error) { //nolint:revive // var-naming: the name comes from the generated gRPC client interface
	s.gotCreate = in
	return s.detail, s.err
}

func (s *stubDNSPools) UpdateDnsPool(_ context.Context, in *protov1.UpdateDnsPoolRequest, _ ...grpc.CallOption) (*protov1.DnsPoolDetail, error) { //nolint:revive // var-naming: the name comes from the generated gRPC client interface
	s.gotUpdate = in
	return s.detail, s.err
}

func (s *stubDNSPools) DeleteDnsPool(_ context.Context, in *protov1.DeleteDnsPoolRequest, _ ...grpc.CallOption) (*protov1.SuccessResponse, error) { //nolint:revive // var-naming: the name comes from the generated gRPC client interface
	s.gotDelete = in
	if s.err != nil {
		return nil, s.err
	}
	return &protov1.SuccessResponse{Success: true}, nil
}

func protoPoolDetail() *protov1.DnsPoolDetail {
	at := timestamppb.New(time.Date(2026, 12, 23, 1, 2, 3, 0, time.UTC))
	return &protov1.DnsPoolDetail{
		Pool: &protov1.DnsPool{
			Id: "pool-1", ZoneId: "zone-1", ZoneName: "example.com", Name: "app", Fqdn: "app.example.com", Type: "A",
			Ttl: 60, HoldSeconds: 300, Enabled: true, Mode: "failover", AllDown: "keep", Status: "failover",
			Published: []string{"203.0.113.11"}, PublishedAt: at, CreateTime: at,
			Endpoints: []*protov1.DnsPoolEndpoint{
				{Id: "ep-1", Address: "203.0.113.10", Label: "primary", Priority: 1, Weight: 1, MonitorId: "mon-1", MonitorName: "web", MonitorState: "down", MonitorKind: "http"},
				{Id: "ep-2", Address: "203.0.113.11", Priority: 2, Weight: 1, Healthy: true, HealthySince: at, Serving: true},
			},
		},
		Events: []*protov1.DnsPoolEvent{{Id: "ev-1", Kind: "failover", FromAnswers: []string{"203.0.113.10"}, ToAnswers: []string{"203.0.113.11"}, CreateTime: at}},
		Plan:   &protov1.DnsPoolPlan{Tier: "customer", MaxPools: 10, MaxEndpoints: 5, MinTtl: 30, MaxTtl: 300},
	}
}

func TestGRPCDNSPools(t *testing.T) {
	ctx := context.Background()

	t.Run("list_maps_availability_plan_and_pools", func(t *testing.T) {
		stub := &stubDNSPools{list: &protov1.ListDnsPoolsResponse{Available: true, Plan: protoPoolDetail().GetPlan(), Pools: []*protov1.DnsPool{protoPoolDetail().GetPool()}}}
		c := &grpcClient{timeout: time.Second, dnsPools: stub}
		got, err := c.ListDNSPools(ctx, "zone-1")
		require.NoError(t, err)
		require.Equal(t, "zone-1", stub.gotList.GetZoneId())
		require.True(t, got.Available)
		require.Equal(t, &DNSPoolPlan{Tier: "customer", MaxPools: 10, MaxEndpoints: 5, MinTTL: 30, MaxTTL: 300}, got.Plan)
		require.Len(t, got.Pools, 1)
		require.Equal(t, "app.example.com", got.Pools[0].FQDN)
	})

	t.Run("closed_organization_lists_nothing", func(t *testing.T) {
		c := &grpcClient{timeout: time.Second, dnsPools: &stubDNSPools{list: &protov1.ListDnsPoolsResponse{}}}
		got, err := c.ListDNSPools(ctx, "")
		require.NoError(t, err)
		require.False(t, got.Available)
		require.Nil(t, got.Plan)
		require.Empty(t, got.Pools)
	})

	t.Run("get_maps_pool_endpoints_and_events", func(t *testing.T) {
		c := &grpcClient{timeout: time.Second, dnsPools: &stubDNSPools{detail: protoPoolDetail()}}
		got, err := c.GetDNSPool(ctx, "pool-1")
		require.NoError(t, err)
		require.Equal(t, "failover", got.Pool.Status)
		require.Equal(t, []string{"203.0.113.11"}, got.Pool.Published)
		require.Equal(t, "2026-12-23T01:02:03Z", got.Pool.PublishedAt)
		require.Equal(t, DNSPoolEndpoint{
			ID: "ep-1", Address: "203.0.113.10", Label: "primary", Priority: 1, Weight: 1,
			MonitorID: "mon-1", MonitorName: "web", MonitorState: "down", MonitorKind: "http",
		}, got.Pool.Endpoints[0])
		require.True(t, got.Pool.Endpoints[1].Serving)
		require.Equal(t, "2026-12-23T01:02:03Z", got.Pool.Endpoints[1].HealthySince)
		require.Equal(t, []DNSPoolEvent{{ID: "ev-1", Kind: "failover", FromAnswers: []string{"203.0.113.10"}, ToAnswers: []string{"203.0.113.11"}, CreatedAt: "2026-12-23T01:02:03Z"}}, got.Events)
	})

	t.Run("missing_pool_in_response_is_not_found", func(t *testing.T) {
		c := &grpcClient{timeout: time.Second, dnsPools: &stubDNSPools{detail: &protov1.DnsPoolDetail{}}}
		_, err := c.GetDNSPool(ctx, "pool-1")
		require.Equal(t, toolerr.CodeNotFound, toolerr.Map(err).Code)
	})

	t.Run("create_and_update_send_every_setting", func(t *testing.T) {
		stub := &stubDNSPools{detail: protoPoolDetail()}
		c := &grpcClient{timeout: time.Second, dnsPools: stub}
		set := DNSPoolSettings{
			TTL: 120, HoldSeconds: 60, Mode: "geo", AllDown: "fallback", Fallback: "203.0.113.99", ChannelIDs: []string{"ch-1"},
			Endpoints: []DNSPoolEndpointInput{{ID: "ep-1", Address: "203.0.113.10", Label: "primary", Priority: 2, MonitorID: "mon-1", Drained: true, Weight: 10, Region: "EU"}},
		}

		_, err := c.CreateDNSPool(ctx, CreateDNSPoolParams{ZoneID: "zone-1", Name: "app", Type: "A", DNSPoolSettings: set})
		require.NoError(t, err)
		require.Equal(t, "zone-1", stub.gotCreate.GetZoneId())
		require.Equal(t, uint32(120), stub.gotCreate.GetTtl())
		require.Equal(t, "geo", stub.gotCreate.GetMode())

		_, err = c.UpdateDNSPool(ctx, UpdateDNSPoolParams{ID: "pool-1", Enabled: true, Locked: true, ForcedEndpointID: "ep-1", DNSPoolSettings: set})
		require.NoError(t, err)
		u := stub.gotUpdate
		require.Equal(t, "pool-1", u.GetId())
		require.True(t, u.GetEnabled())
		require.True(t, u.GetLocked())
		require.Equal(t, "ep-1", u.GetForcedEndpointId())
		require.Equal(t, int32(60), u.GetHoldSeconds())
		require.Equal(t, "fallback", u.GetAllDown())
		require.Equal(t, "203.0.113.99", u.GetFallback())
		require.Equal(t, []string{"ch-1"}, u.GetChannelIds())
		e := u.GetEndpoints()[0]
		require.Equal(t, "ep-1", e.GetId())
		require.Equal(t, int32(2), e.GetPriority())
		require.Equal(t, int32(10), e.GetWeight())
		require.Equal(t, "EU", e.GetRegion())
		require.Equal(t, "mon-1", e.GetMonitorId())
		require.True(t, e.GetDrained())
	})

	t.Run("delete_passes_delete_record", func(t *testing.T) {
		stub := &stubDNSPools{}
		c := &grpcClient{timeout: time.Second, dnsPools: stub}
		got, err := c.DeleteDNSPool(ctx, "pool-1", true)
		require.NoError(t, err)
		require.True(t, got.Success)
		require.True(t, stub.gotDelete.GetDeleteRecord())
	})

	t.Run("backend_error_is_returned_unchanged", func(t *testing.T) {
		want := status.Error(codes.PermissionDenied, "DNS Failover is not available for this organization yet.")
		c := &grpcClient{timeout: time.Second, dnsPools: &stubDNSPools{err: want}}
		_, err := c.CreateDNSPool(ctx, CreateDNSPoolParams{})
		require.Equal(t, want, err)
	})
}

func TestHTTPDNSPools(t *testing.T) {
	ctx := context.Background()
	const detail = `{"pool":{"id":"pool-1","zoneId":"zone-1","zoneName":"example.com","name":"app","fqdn":"app.example.com","type":"A","ttl":60,
		"holdSeconds":300,"enabled":true,"mode":"failover","allDown":"keep","status":"healthy","published":["203.0.113.10"],
		"endpoints":[{"id":"ep-1","address":"203.0.113.10","priority":1,"weight":1,"healthy":true,"serving":true}]},
		"events":[{"id":"ev-1","kind":"created","toAnswers":["203.0.113.10"],"createTime":"2026-12-23T01:02:03Z"}],
		"plan":{"tier":"free","maxPools":1,"maxEndpoints":2,"minTtl":300,"maxTtl":300}}`

	t.Run("list_filters_by_zone", func(t *testing.T) {
		c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodGet, r.Method)
			require.Equal(t, "/v1/dns/pools", r.URL.Path)
			require.Equal(t, "zone-1", r.URL.Query().Get("zoneId"))
			require.Equal(t, "Bearer sa-jwt", r.Header.Get("Authorization"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"available":false}`)
		})
		got, err := c.ListDNSPools(ctx, "zone-1")
		require.NoError(t, err)
		require.False(t, got.Available)
		require.Empty(t, got.Pools)
	})

	t.Run("get_maps_detail", func(t *testing.T) {
		c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodGet, r.Method)
			require.Equal(t, "/v1/dns/pools/pool-1", r.URL.Path)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, detail)
		})
		got, err := c.GetDNSPool(ctx, "pool-1")
		require.NoError(t, err)
		require.Equal(t, "app.example.com", got.Pool.FQDN)
		require.True(t, got.Pool.Endpoints[0].Serving)
		require.Equal(t, "created", got.Events[0].Kind)
		require.Equal(t, "2026-12-23T01:02:03Z", got.Events[0].CreatedAt)
		require.Equal(t, int64(300), got.Plan.MinTTL)
	})

	t.Run("create_posts_the_pool", func(t *testing.T) {
		c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodPost, r.Method)
			require.Equal(t, "/v1/dns/pools", r.URL.Path)
			var sent map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
			require.Equal(t, "zone-1", sent["zoneId"])
			require.Equal(t, "A", sent["type"])
			eps := sent["endpoints"].([]any)
			require.Len(t, eps, 1)
			require.Equal(t, "203.0.113.10", eps[0].(map[string]any)["address"])
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, detail)
		})
		got, err := c.CreateDNSPool(ctx, CreateDNSPoolParams{
			ZoneID: "zone-1", Name: "app", Type: "A",
			DNSPoolSettings: DNSPoolSettings{Endpoints: []DNSPoolEndpointInput{{Address: "203.0.113.10", Priority: 1, Weight: 1}}},
		})
		require.NoError(t, err)
		require.Equal(t, "pool-1", got.Pool.ID)
	})

	t.Run("update_puts_to_the_pool", func(t *testing.T) {
		c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodPut, r.Method)
			require.Equal(t, "/v1/dns/pools/pool-1", r.URL.Path)
			var sent map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
			require.Equal(t, true, sent["enabled"])
			require.Equal(t, "ep-1", sent["forcedEndpointId"])
			require.Equal(t, true, sent["endpoints"].([]any)[0].(map[string]any)["drained"])
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, detail)
		})
		_, err := c.UpdateDNSPool(ctx, UpdateDNSPoolParams{
			ID: "pool-1", Enabled: true, ForcedEndpointID: "ep-1",
			DNSPoolSettings: DNSPoolSettings{TTL: 60, Endpoints: []DNSPoolEndpointInput{{ID: "ep-1", Address: "203.0.113.10", Drained: true}}},
		})
		require.NoError(t, err)
	})

	t.Run("delete_keeps_the_record_unless_asked", func(t *testing.T) {
		var queries []string
		c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodDelete, r.Method)
			require.Equal(t, "/v1/dns/pools/pool-1", r.URL.Path)
			queries = append(queries, r.URL.RawQuery)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"success":true}`)
		})
		got, err := c.DeleteDNSPool(ctx, "pool-1", false)
		require.NoError(t, err)
		require.True(t, got.Success)
		_, err = c.DeleteDNSPool(ctx, "pool-1", true)
		require.NoError(t, err)
		require.Equal(t, []string{"", "deleteRecord=true"}, queries)
	})

	t.Run("early_access_refusal_is_permission_denied", func(t *testing.T) {
		c := newCatalogHTTPClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"code":7,"message":"DNS Failover is not available for this organization yet."}`)
		})
		_, err := c.GetDNSPool(ctx, "pool-1")
		require.Equal(t, toolerr.CodeForbidden, toolerr.Map(err).Code)
	})
}
