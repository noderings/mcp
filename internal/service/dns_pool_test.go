package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

const (
	poolZoneID    = "55555555-5555-5555-5555-555555555555"
	poolMonitorID = "66666666-6666-6666-6666-666666666666"
)

func poolFake() *backend.Fake {
	return &backend.Fake{Zones: []backend.DNSZoneSummary{{ID: poolZoneID, Name: "example.com"}}}
}

func validPool() backend.CreateDNSPoolParams {
	return backend.CreateDNSPoolParams{
		ZoneID: poolZoneID, Name: "app", Type: "a",
		DNSPoolSettings: backend.DNSPoolSettings{Endpoints: []backend.DNSPoolEndpointInput{
			{Address: " 203.0.113.10 ", Label: " primary ", MonitorID: poolMonitorID},
			{Address: "203.0.113.20", Priority: 2},
		}},
	}
}

// newPool creates the valid pool and returns its ID and endpoint IDs by address.
func newPool(t *testing.T, svc *Service) (string, map[string]string) {
	t.Helper()
	out, err := svc.CreateDNSPool(testCtx(), validPool())
	require.NoError(t, err)
	ids := map[string]string{}
	for _, e := range out.Pool.Endpoints {
		ids[e.Address] = e.ID
	}
	return out.Pool.ID, ids
}

func TestCreateDNSPoolNormalizes(t *testing.T) {
	fake := poolFake()
	svc := New(fake)
	out, err := svc.CreateDNSPool(testCtx(), validPool())
	require.NoError(t, err)
	require.Equal(t, []string{"203.0.113.10"}, out.Pool.Published)
	got := fake.LastCreateDNSPool
	require.Equal(t, "A", got.Type)
	require.Equal(t, "failover", got.Mode)
	require.Equal(t, "keep", got.AllDown)
	require.Equal(t, []string{}, got.ChannelIDs)
	require.Equal(t, backend.DNSPoolEndpointInput{Address: "203.0.113.10", Label: "primary", Priority: 1, Weight: 1, MonitorID: poolMonitorID}, got.Endpoints[0])
	require.Equal(t, 2, got.Endpoints[1].Priority)
}

func TestCreateDNSPoolValidation(t *testing.T) {
	cases := map[string]func(*backend.CreateDNSPoolParams){
		"bad zone":         func(p *backend.CreateDNSPoolParams) { p.ZoneID = "nope" },
		"unknown zone":     func(p *backend.CreateDNSPoolParams) { p.ZoneID = "77777777-7777-7777-7777-777777777777" },
		"no name":          func(p *backend.CreateDNSPoolParams) { p.Name = " " },
		"txt type":         func(p *backend.CreateDNSPoolParams) { p.Type = "TXT" },
		"ttl too low":      func(p *backend.CreateDNSPoolParams) { p.TTL = 10 },
		"ttl too high":     func(p *backend.CreateDNSPoolParams) { p.TTL = 3600 },
		"hold too long":    func(p *backend.CreateDNSPoolParams) { p.HoldSeconds = 90000 },
		"bad mode":         func(p *backend.CreateDNSPoolParams) { p.Mode = "round-robin" },
		"bad all_down":     func(p *backend.CreateDNSPoolParams) { p.AllDown = "nothing" },
		"fallback missing": func(p *backend.CreateDNSPoolParams) { p.AllDown = "fallback" },
		"fallback unused":  func(p *backend.CreateDNSPoolParams) { p.Fallback = "203.0.113.99" },
		"fallback family":  func(p *backend.CreateDNSPoolParams) { p.AllDown, p.Fallback = "fallback", "2001:db8::1" },
		"no endpoints":     func(p *backend.CreateDNSPoolParams) { p.Endpoints = nil },
		"v6 in a pool":     func(p *backend.CreateDNSPoolParams) { p.Endpoints[0].Address = "2001:db8::1" },
		"private address":  func(p *backend.CreateDNSPoolParams) { p.Endpoints[0].Address = "10.0.0.1" },
		"loopback":         func(p *backend.CreateDNSPoolParams) { p.Endpoints[0].Address = "127.0.0.1" },
		"duplicate":        func(p *backend.CreateDNSPoolParams) { p.Endpoints[1].Address = "203.0.113.10" },
		"priority":         func(p *backend.CreateDNSPoolParams) { p.Endpoints[0].Priority = 101 },
		"weight":           func(p *backend.CreateDNSPoolParams) { p.Endpoints[0].Weight = 1001 },
		"long label":       func(p *backend.CreateDNSPoolParams) { p.Endpoints[0].Label = string(make([]byte, 65)) },
		"region no geo":    func(p *backend.CreateDNSPoolParams) { p.Endpoints[0].Region = "EU" },
		"bad region":       func(p *backend.CreateDNSPoolParams) { p.Mode, p.Endpoints[0].Region = "geo", "DE" },
		"bad monitor":      func(p *backend.CreateDNSPoolParams) { p.Endpoints[0].MonitorID = "web" },
		"endpoint id":      func(p *backend.CreateDNSPoolParams) { p.Endpoints[0].ID = poolMonitorID },
		"bad channel":      func(p *backend.CreateDNSPoolParams) { p.ChannelIDs = []string{"email"} },
		"cname weighted": func(p *backend.CreateDNSPoolParams) {
			p.Type, p.Mode = "CNAME", "weighted"
			p.Endpoints = []backend.DNSPoolEndpointInput{{Address: "a.example.net"}}
		},
		"cname to an ip": func(p *backend.CreateDNSPoolParams) { p.Type = "CNAME" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			fake := poolFake()
			in := validPool()
			mutate(&in)
			_, err := New(fake).CreateDNSPool(testCtx(), in)
			require.Error(t, err)
			require.Equal(t, 0, fake.CreateDNSPoolCalls, "an invalid pool must not reach the API")
		})
	}
}

func TestCreateDNSPoolGeoAndCNAME(t *testing.T) {
	fake := poolFake()
	svc := New(fake)
	in := validPool()
	in.Type, in.Mode = "AAAA", "GEO"
	in.Endpoints = []backend.DNSPoolEndpointInput{{Address: "2001:DB8::10", Region: "eu"}, {Address: "2001:db8::20"}}
	_, err := svc.CreateDNSPool(testCtx(), in)
	require.NoError(t, err)
	require.Equal(t, "geo", fake.LastCreateDNSPool.Mode)
	require.Equal(t, "2001:db8::10", fake.LastCreateDNSPool.Endpoints[0].Address)
	require.Equal(t, "EU", fake.LastCreateDNSPool.Endpoints[0].Region)

	in = validPool()
	in.Name, in.Type, in.AllDown, in.Fallback = "www", "cname", "fallback", "Sorry.Example.NET."
	in.Endpoints = []backend.DNSPoolEndpointInput{{Address: "Origin.Example.NET."}}
	_, err = svc.CreateDNSPool(testCtx(), in)
	require.NoError(t, err)
	require.Equal(t, "origin.example.net", fake.LastCreateDNSPool.Endpoints[0].Address)
	require.Equal(t, "sorry.example.net", fake.LastCreateDNSPool.Fallback)
}

func TestDNSPoolsNotAvailable(t *testing.T) {
	fake := poolFake()
	fake.DNSPoolsClosed = true
	svc := New(fake)

	list, err := svc.ListDNSPools(testCtx(), "")
	require.NoError(t, err)
	require.False(t, list.Available)
	require.Equal(t, DNSPoolsUnavailableNote, list.Note)
	require.Empty(t, list.Pools)

	_, err = svc.GetDNSPool(testCtx(), poolMonitorID)
	te := requireToolErr(t, err, toolerr.CodeForbidden)
	require.Contains(t, te.Hint, "early access")

	_, err = svc.CreateDNSPool(testCtx(), validPool())
	te = requireToolErr(t, err, toolerr.CodeForbidden)
	require.Contains(t, te.Hint, "early access")

	_, err = svc.DeleteDNSPool(testCtx(), poolMonitorID, false)
	_ = requireToolErr(t, err, toolerr.CodeForbidden)
	require.Equal(t, 0, fake.DeleteDNSPoolCalls)
}

func TestListAndGetDNSPool(t *testing.T) {
	fake := poolFake()
	svc := New(fake)
	id, _ := newPool(t, svc)
	fake.DNSPoolEvents = map[string][]backend.DNSPoolEvent{id: {{ID: "ev-1", Kind: "created", ToAnswers: []string{"203.0.113.10"}}}}

	list, err := svc.ListDNSPools(testCtx(), poolZoneID)
	require.NoError(t, err)
	require.True(t, list.Available)
	require.Empty(t, list.Note)
	require.Len(t, list.Pools, 1)
	require.Equal(t, 5, list.Plan.MaxEndpoints)

	_, err = svc.ListDNSPools(testCtx(), "77777777-7777-7777-7777-777777777777")
	_ = requireToolErr(t, err, toolerr.CodeNotFound)

	got, err := svc.GetDNSPool(testCtx(), id)
	require.NoError(t, err)
	require.Equal(t, "healthy", got.Pool.Status)
	require.Equal(t, "created", got.Events[0].Kind)

	_, err = svc.GetDNSPool(testCtx(), "77777777-7777-7777-7777-777777777777")
	_ = requireToolErr(t, err, toolerr.CodeNotFound)
	_, err = svc.GetDNSPool(testCtx(), "nope")
	_ = requireToolErr(t, err, toolerr.CodeInvalid)
}

// The API replaces every setting on update, so a partial change must carry
// the rest of the pool with it.
func TestUpdateDNSPoolKeepsWhatIsNotSent(t *testing.T) {
	fake := poolFake()
	svc := New(fake)
	id, ids := newPool(t, svc)

	ttl := int64(120)
	out, err := svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: id, TTL: &ttl})
	require.NoError(t, err)
	up := fake.LastUpdateDNSPool
	require.Equal(t, int64(120), up.TTL)
	require.True(t, up.Enabled, "an update without enabled must not disable the pool")
	require.False(t, up.Locked)
	require.Equal(t, 300, up.HoldSeconds)
	require.Equal(t, "failover", up.Mode)
	require.Len(t, up.Endpoints, 2)
	require.Equal(t, ids["203.0.113.10"], up.Endpoints[0].ID)
	require.Equal(t, poolMonitorID, up.Endpoints[0].MonitorID)
	require.Equal(t, "primary", up.Endpoints[0].Label)
	require.Equal(t, int64(120), out.Pool.TTL)

	off, hold := false, 0
	_, err = svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: id, Enabled: &off, HoldSeconds: &hold})
	require.NoError(t, err)
	require.False(t, fake.LastUpdateDNSPool.Enabled)
	require.Equal(t, 0, fake.LastUpdateDNSPool.HoldSeconds)
	require.Equal(t, int64(120), fake.LastUpdateDNSPool.TTL)
}

func TestUpdateDNSPoolEndpointsAndModes(t *testing.T) {
	fake := poolFake()
	svc := New(fake)
	id, ids := newPool(t, svc)

	// A replacement list: the endpoint with a known address keeps its ID, the other is new.
	eps := []backend.DNSPoolEndpointInput{{Address: "203.0.113.10", Region: "eu"}, {Address: "203.0.113.30"}}
	mode := "Geo"
	_, err := svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: id, Mode: &mode, Endpoints: &eps})
	require.NoError(t, err)
	up := fake.LastUpdateDNSPool
	require.Equal(t, "geo", up.Mode)
	require.Equal(t, ids["203.0.113.10"], up.Endpoints[0].ID)
	require.Equal(t, "EU", up.Endpoints[0].Region)
	require.Empty(t, up.Endpoints[1].ID)

	// Leaving geo mode clears the regions the endpoints carried.
	mode = "weighted"
	_, err = svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: id, Mode: &mode})
	require.NoError(t, err)
	require.Empty(t, fake.LastUpdateDNSPool.Endpoints[0].Region)

	// Fallback mode needs an address; leaving it drops the address.
	allDown := "fallback"
	_, err = svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: id, AllDown: &allDown})
	_ = requireToolErr(t, err, toolerr.CodeInvalid)
	fb := "203.0.113.99"
	_, err = svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: id, AllDown: &allDown, Fallback: &fb})
	require.NoError(t, err)
	allDown = "keep"
	_, err = svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: id, AllDown: &allDown})
	require.NoError(t, err)
	require.Empty(t, fake.LastUpdateDNSPool.Fallback)

	calls := fake.UpdateDNSPoolCalls
	zero := int64(0)
	_, err = svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: id, TTL: &zero})
	_ = requireToolErr(t, err, toolerr.CodeInvalid)
	empty := []backend.DNSPoolEndpointInput{}
	_, err = svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: id, Endpoints: &empty})
	_ = requireToolErr(t, err, toolerr.CodeInvalid)
	_, err = svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: "77777777-7777-7777-7777-777777777777", TTL: &ttl120})
	_ = requireToolErr(t, err, toolerr.CodeNotFound)
	require.Equal(t, calls, fake.UpdateDNSPoolCalls)
}

var ttl120 = int64(120)

func TestSteerDNSPool(t *testing.T) {
	fake := poolFake()
	svc := New(fake)
	id, ids := newPool(t, svc)

	// Drain the primary by address: the backup answers, nothing else changes.
	out, err := svc.SteerDNSPool(testCtx(), id, "Drain", "203.0.113.10")
	require.NoError(t, err)
	require.Equal(t, []string{"203.0.113.20"}, out.Pool.Published)
	require.Equal(t, "failover", out.Pool.Status)
	up := fake.LastUpdateDNSPool
	require.True(t, up.Enabled)
	require.True(t, up.Endpoints[0].Drained)
	require.False(t, up.Endpoints[1].Drained)
	require.Equal(t, poolMonitorID, up.Endpoints[0].MonitorID)

	// Undrain by endpoint ID.
	out, err = svc.SteerDNSPool(testCtx(), id, "undrain", ids["203.0.113.10"])
	require.NoError(t, err)
	require.Equal(t, []string{"203.0.113.10"}, out.Pool.Published)

	out, err = svc.SteerDNSPool(testCtx(), id, "force", "203.0.113.20")
	require.NoError(t, err)
	require.Equal(t, ids["203.0.113.20"], fake.LastUpdateDNSPool.ForcedEndpointID)
	require.Equal(t, "forced", out.Pool.Status)
	require.Equal(t, []string{"203.0.113.20"}, out.Pool.Published)

	// A new endpoint list may not silently drop the forced endpoint.
	eps := []backend.DNSPoolEndpointInput{{Address: "203.0.113.10"}}
	_, err = svc.UpdateDNSPool(testCtx(), DNSPoolPatch{ID: id, Endpoints: &eps})
	_ = requireToolErr(t, err, toolerr.CodeInvalid)

	out, err = svc.SteerDNSPool(testCtx(), id, "unforce", "")
	require.NoError(t, err)
	require.Empty(t, fake.LastUpdateDNSPool.ForcedEndpointID)
	require.Equal(t, "healthy", out.Pool.Status)

	calls := fake.UpdateDNSPoolCalls
	_, err = svc.SteerDNSPool(testCtx(), id, "reboot", "203.0.113.10")
	_ = requireToolErr(t, err, toolerr.CodeInvalid)
	_, err = svc.SteerDNSPool(testCtx(), id, "drain", "")
	_ = requireToolErr(t, err, toolerr.CodeInvalid)
	_, err = svc.SteerDNSPool(testCtx(), id, "drain", "203.0.113.77")
	_ = requireToolErr(t, err, toolerr.CodeNotFound)
	require.Equal(t, calls, fake.UpdateDNSPoolCalls)
}

func TestDeleteDNSPool(t *testing.T) {
	fake := poolFake()
	svc := New(fake)
	id, _ := newPool(t, svc)

	_, err := svc.DeleteDNSPool(testCtx(), "77777777-7777-7777-7777-777777777777", true)
	_ = requireToolErr(t, err, toolerr.CodeNotFound)
	require.Equal(t, 0, fake.DeleteDNSPoolCalls)

	out, err := svc.DeleteDNSPool(testCtx(), id, true)
	require.NoError(t, err)
	require.True(t, out.Success)
	require.True(t, fake.LastDeleteDNSPoolRecord)
	require.Empty(t, fake.DNSPools)
}

func TestDNSPoolToolsRequireAuth(t *testing.T) {
	svc := New(poolFake())
	_, err := svc.ListDNSPools(t.Context(), "")
	_ = requireToolErr(t, err, toolerr.CodeUnauthenticated)
	_, err = svc.SteerDNSPool(t.Context(), poolMonitorID, "drain", "203.0.113.10")
	_ = requireToolErr(t, err, toolerr.CodeUnauthenticated)
}
