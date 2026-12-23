package backend

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const pathDNSPools = "/v1/dns/pools"

// DNSPoolEndpoint is one address a DNS Failover pool can answer with. The
// fields from Healthy on are read-only state.
type DNSPoolEndpoint struct {
	ID        string `json:"id"`
	Address   string `json:"address"`
	Label     string `json:"label,omitempty"`
	Priority  int    `json:"priority"`
	MonitorID string `json:"monitor_id,omitempty"`
	Drained   bool   `json:"drained"`
	Weight    int    `json:"weight"`
	Region    string `json:"region,omitempty"`

	Healthy       bool   `json:"healthy"`
	HealthySince  string `json:"healthy_since,omitempty"`
	Serving       bool   `json:"serving"`
	MonitorName   string `json:"monitor_name,omitempty"`
	MonitorState  string `json:"monitor_state,omitempty"`
	MonitorKind   string `json:"monitor_kind,omitempty"`
	MonitorTarget string `json:"monitor_target,omitempty"`
}

// DNSPoolRegion is what one continent gets from a geo pool right now.
type DNSPoolRegion struct {
	Region  string   `json:"region"`
	Answers []string `json:"answers"`
	Source  string   `json:"source"`
}

// DNSPoolEvent is one change of a pool's record.
type DNSPoolEvent struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	FromAnswers []string `json:"from_answers"`
	ToAnswers   []string `json:"to_answers"`
	Detail      string   `json:"detail,omitempty"`
	CreatedAt   string   `json:"created_at,omitempty"`
}

// DNSPoolPlan is what the organization may use.
type DNSPoolPlan struct {
	Tier         string `json:"tier"`
	MaxPools     int    `json:"max_pools"`
	MaxEndpoints int    `json:"max_endpoints"`
	MinTTL       int64  `json:"min_ttl"`
	MaxTTL       int64  `json:"max_ttl"`
}

// DNSPool is one health-checked A, AAAA or CNAME record.
type DNSPool struct {
	ID               string            `json:"id"`
	ZoneID           string            `json:"zone_id"`
	ZoneName         string            `json:"zone_name"`
	Name             string            `json:"name"`
	FQDN             string            `json:"fqdn"`
	Type             string            `json:"type"`
	TTL              int64             `json:"ttl"`
	HoldSeconds      int               `json:"hold_seconds"`
	Enabled          bool              `json:"enabled"`
	Locked           bool              `json:"locked"`
	ForcedEndpointID string            `json:"forced_endpoint_id,omitempty"`
	ChannelIDs       []string          `json:"channel_ids,omitempty"`
	Mode             string            `json:"mode"`
	AllDown          string            `json:"all_down"`
	Fallback         string            `json:"fallback,omitempty"`
	Status           string            `json:"status"`
	LastError        string            `json:"last_error,omitempty"`
	Published        []string          `json:"published"`
	PublishedAt      string            `json:"published_at,omitempty"`
	CreatedAt        string            `json:"created_at,omitempty"`
	Endpoints        []DNSPoolEndpoint `json:"endpoints"`
	Regions          []DNSPoolRegion   `json:"regions,omitempty"`
}

// DNSPoolList is the organization's pools. Available is false while DNS
// Failover (early access) is not open to the organization.
type DNSPoolList struct {
	Available bool         `json:"available"`
	Note      string       `json:"note,omitempty"`
	Plan      *DNSPoolPlan `json:"plan,omitempty"`
	Pools     []DNSPool    `json:"pools"`
}

// DNSPoolDetail is one pool with its latest events and the plan limits.
type DNSPoolDetail struct {
	Pool   DNSPool        `json:"pool"`
	Events []DNSPoolEvent `json:"events"`
	Plan   *DNSPoolPlan   `json:"plan,omitempty"`
}

// DNSPoolEndpointInput is an endpoint in a create or update. ID is empty for
// a new endpoint.
type DNSPoolEndpointInput struct {
	ID        string
	Address   string
	Label     string
	Priority  int
	MonitorID string
	Drained   bool
	Weight    int
	Region    string
}

// DNSPoolSettings are the settings a create and an update share.
type DNSPoolSettings struct {
	TTL         int64
	HoldSeconds int
	Endpoints   []DNSPoolEndpointInput
	ChannelIDs  []string
	Mode        string
	AllDown     string
	Fallback    string
}

// CreateDNSPoolParams is the create input.
type CreateDNSPoolParams struct {
	ZoneID string
	Name   string
	Type   string
	DNSPoolSettings
}

// UpdateDNSPoolParams replaces a pool's settings and its whole endpoint list.
type UpdateDNSPoolParams struct {
	ID               string
	Enabled          bool
	Locked           bool
	ForcedEndpointID string
	DNSPoolSettings
}

func poolTime(t *timestamppb.Timestamp) string {
	if t == nil || (t.GetSeconds() == 0 && t.GetNanos() == 0) {
		return ""
	}
	return t.AsTime().UTC().Format(time.RFC3339)
}

func mapDNSPoolPlan(p *protov1.DnsPoolPlan) *DNSPoolPlan {
	if p == nil {
		return nil
	}
	return &DNSPoolPlan{Tier: p.GetTier(), MaxPools: int(p.GetMaxPools()), MaxEndpoints: int(p.GetMaxEndpoints()),
		MinTTL: int64(p.GetMinTtl()), MaxTTL: int64(p.GetMaxTtl())}
}

func strs(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func mapDNSPool(p *protov1.DnsPool) DNSPool {
	out := DNSPool{
		ID: p.GetId(), ZoneID: p.GetZoneId(), ZoneName: p.GetZoneName(), Name: p.GetName(), FQDN: p.GetFqdn(), Type: p.GetType(),
		TTL: int64(p.GetTtl()), HoldSeconds: int(p.GetHoldSeconds()), Enabled: p.GetEnabled(), Locked: p.GetLocked(),
		ForcedEndpointID: p.GetForcedEndpointId(), ChannelIDs: p.GetChannelIds(), Mode: p.GetMode(), AllDown: p.GetAllDown(),
		Fallback: p.GetFallback(), Status: p.GetStatus(), LastError: p.GetLastError(), Published: strs(p.GetPublished()),
		PublishedAt: poolTime(p.GetPublishedAt()), CreatedAt: poolTime(p.GetCreateTime()),
		Endpoints: make([]DNSPoolEndpoint, 0, len(p.GetEndpoints())),
	}
	for _, e := range p.GetEndpoints() {
		if e == nil {
			continue
		}
		out.Endpoints = append(out.Endpoints, DNSPoolEndpoint{
			ID: e.GetId(), Address: e.GetAddress(), Label: e.GetLabel(), Priority: int(e.GetPriority()), MonitorID: e.GetMonitorId(),
			Drained: e.GetDrained(), Weight: int(e.GetWeight()), Region: e.GetRegion(), Healthy: e.GetHealthy(),
			HealthySince: poolTime(e.GetHealthySince()), Serving: e.GetServing(), MonitorName: e.GetMonitorName(),
			MonitorState: e.GetMonitorState(), MonitorKind: e.GetMonitorKind(), MonitorTarget: e.GetMonitorTarget(),
		})
	}
	for _, r := range p.GetRegions() {
		if r != nil {
			out.Regions = append(out.Regions, DNSPoolRegion{Region: r.GetRegion(), Answers: strs(r.GetAnswers()), Source: r.GetSource()})
		}
	}
	return out
}

func mapDNSPoolList(resp *protov1.ListDnsPoolsResponse) *DNSPoolList {
	out := &DNSPoolList{Available: resp.GetAvailable(), Plan: mapDNSPoolPlan(resp.GetPlan()), Pools: make([]DNSPool, 0, len(resp.GetPools()))}
	for _, p := range resp.GetPools() {
		if p != nil {
			out.Pools = append(out.Pools, mapDNSPool(p))
		}
	}
	return out
}

func mapDNSPoolDetail(d *protov1.DnsPoolDetail) (*DNSPoolDetail, error) {
	if d.GetPool() == nil || d.GetPool().GetId() == "" {
		return nil, errNotFound("dns pool")
	}
	out := &DNSPoolDetail{Pool: mapDNSPool(d.GetPool()), Plan: mapDNSPoolPlan(d.GetPlan()), Events: make([]DNSPoolEvent, 0, len(d.GetEvents()))}
	for _, e := range d.GetEvents() {
		if e != nil {
			out.Events = append(out.Events, DNSPoolEvent{ID: e.GetId(), Kind: e.GetKind(), FromAnswers: strs(e.GetFromAnswers()),
				ToAnswers: strs(e.GetToAnswers()), Detail: e.GetDetail(), CreatedAt: poolTime(e.GetCreateTime())})
		}
	}
	return out, nil
}

func dnsPoolEndpointsProto(in []DNSPoolEndpointInput) []*protov1.DnsPoolEndpoint {
	out := make([]*protov1.DnsPoolEndpoint, 0, len(in))
	for _, e := range in {
		out = append(out, &protov1.DnsPoolEndpoint{
			Id: e.ID, Address: e.Address, Label: e.Label, Priority: int32(e.Priority), //nolint:gosec // G115: the service layer bounds it
			MonitorId: e.MonitorID, Drained: e.Drained, Weight: int32(e.Weight), Region: e.Region, //nolint:gosec // G115: the service layer bounds it
		})
	}
	return out
}

func createDNSPoolProto(in CreateDNSPoolParams) *protov1.CreateDnsPoolRequest {
	return &protov1.CreateDnsPoolRequest{
		ZoneId: in.ZoneID, Name: in.Name, Type: in.Type,
		Ttl: uint32(in.TTL), HoldSeconds: int32(in.HoldSeconds), //nolint:gosec // G115: the service layer bounds both
		Endpoints: dnsPoolEndpointsProto(in.Endpoints), ChannelIds: in.ChannelIDs,
		Mode: in.Mode, AllDown: in.AllDown, Fallback: in.Fallback,
	}
}

func updateDNSPoolProto(in UpdateDNSPoolParams) *protov1.UpdateDnsPoolRequest {
	return &protov1.UpdateDnsPoolRequest{
		Id:  in.ID,
		Ttl: uint32(in.TTL), HoldSeconds: int32(in.HoldSeconds), //nolint:gosec // G115: the service layer bounds both
		Enabled: in.Enabled, Locked: in.Locked, ForcedEndpointId: in.ForcedEndpointID,
		Endpoints: dnsPoolEndpointsProto(in.Endpoints), ChannelIds: in.ChannelIDs,
		Mode: in.Mode, AllDown: in.AllDown, Fallback: in.Fallback,
	}
}

// gRPC

func (c *grpcClient) ListDNSPools(ctx context.Context, zoneID string) (*DNSPoolList, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.dnsPools.ListDnsPools(ctx, &protov1.ListDnsPoolsRequest{ZoneId: zoneID})
	if err != nil {
		return nil, err
	}
	return mapDNSPoolList(resp), nil
}

func (c *grpcClient) GetDNSPool(ctx context.Context, id string) (*DNSPoolDetail, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.dnsPools.GetDnsPool(ctx, &protov1.GetDnsPoolRequest{Id: id})
	if err != nil {
		return nil, err
	}
	return mapDNSPoolDetail(resp)
}

func (c *grpcClient) CreateDNSPool(ctx context.Context, in CreateDNSPoolParams) (*DNSPoolDetail, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.dnsPools.CreateDnsPool(ctx, createDNSPoolProto(in))
	if err != nil {
		return nil, err
	}
	return mapDNSPoolDetail(resp)
}

func (c *grpcClient) UpdateDNSPool(ctx context.Context, in UpdateDNSPoolParams) (*DNSPoolDetail, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.dnsPools.UpdateDnsPool(ctx, updateDNSPoolProto(in))
	if err != nil {
		return nil, err
	}
	return mapDNSPoolDetail(resp)
}

func (c *grpcClient) DeleteDNSPool(ctx context.Context, id string, deleteRecord bool) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.dnsPools.DeleteDnsPool(ctx, &protov1.DeleteDnsPoolRequest{Id: id, DeleteRecord: deleteRecord})
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

// HTTP gateway

func (c *httpClient) ListDNSPools(ctx context.Context, zoneID string) (*DNSPoolList, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	path := pathDNSPools
	if zoneID != "" {
		path += "?" + url.Values{"zoneId": {zoneID}}.Encode()
	}
	var resp protov1.ListDnsPoolsResponse
	if err := c.do(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	return mapDNSPoolList(&resp), nil
}

func (c *httpClient) GetDNSPool(ctx context.Context, id string) (*DNSPoolDetail, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.DnsPoolDetail
	if err := c.do(ctx, http.MethodGet, pathDNSPools+"/"+url.PathEscape(id), nil, &resp); err != nil {
		return nil, err
	}
	return mapDNSPoolDetail(&resp)
}

func (c *httpClient) CreateDNSPool(ctx context.Context, in CreateDNSPoolParams) (*DNSPoolDetail, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.DnsPoolDetail
	if err := c.do(ctx, http.MethodPost, pathDNSPools, createDNSPoolProto(in), &resp); err != nil {
		return nil, err
	}
	return mapDNSPoolDetail(&resp)
}

func (c *httpClient) UpdateDNSPool(ctx context.Context, in UpdateDNSPoolParams) (*DNSPoolDetail, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.DnsPoolDetail
	if err := c.do(ctx, http.MethodPut, pathDNSPools+"/"+url.PathEscape(in.ID), updateDNSPoolProto(in), &resp); err != nil {
		return nil, err
	}
	return mapDNSPoolDetail(&resp)
}

func (c *httpClient) DeleteDNSPool(ctx context.Context, id string, deleteRecord bool) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	path := pathDNSPools + "/" + url.PathEscape(id)
	if deleteRecord {
		path += "?" + url.Values{"deleteRecord": {"true"}}.Encode()
	}
	var resp protov1.SuccessResponse
	if err := c.do(ctx, http.MethodDelete, path, nil, &resp); err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

// Fake

const fakePoolsClosed = "DNS Failover is not available for this organization yet."

func (f *Fake) poolIndex(id string) int {
	for i := range f.DNSPools {
		if f.DNSPools[i].ID == id {
			return i
		}
	}
	return -1
}

// fakePublish gives a fake pool the answer and status the real controller
// would, as far as the tools can see: forced, then the best priority that is
// healthy and not drained (every such endpoint outside failover mode).
func fakePublish(p *DNSPool) {
	if !p.Enabled {
		p.Status = "disabled"
		return
	}
	var answers []string
	best, first := 0, 0
	for _, e := range p.Endpoints {
		if first == 0 || e.Priority < first {
			first = e.Priority
		}
		if e.Healthy && !e.Drained && (best == 0 || e.Priority < best) {
			best = e.Priority
		}
	}
	p.Status = "healthy"
	for _, e := range p.Endpoints {
		switch {
		case p.ForcedEndpointID != "":
			if e.ID == p.ForcedEndpointID {
				answers, p.Status = []string{e.Address}, "forced"
			}
		case e.Healthy && !e.Drained && (p.Mode != "failover" || e.Priority == best):
			answers = append(answers, e.Address)
		}
	}
	switch {
	case p.ForcedEndpointID != "":
	case len(answers) == 0:
		p.Status = "all_down"
		answers = p.Published
		if p.AllDown == "fallback" {
			answers = []string{p.Fallback}
		}
	case p.Mode == "failover" && best != first:
		p.Status = "failover"
	}
	if p.Locked && p.ForcedEndpointID == "" {
		p.Status = "locked"
		answers = p.Published
	}
	sort.Strings(answers)
	p.Published = strs(answers)
	for i := range p.Endpoints {
		p.Endpoints[i].Serving = false
		for _, a := range p.Published {
			if a == p.Endpoints[i].Address {
				p.Endpoints[i].Serving = true
			}
		}
	}
}

func fakePoolEndpoints(in []DNSPoolEndpointInput, old []DNSPoolEndpoint) ([]DNSPoolEndpoint, error) {
	have := map[string]DNSPoolEndpoint{}
	for _, e := range old {
		have[e.ID] = e
	}
	out := make([]DNSPoolEndpoint, 0, len(in))
	for _, e := range in {
		x := DNSPoolEndpoint{ID: e.ID, Address: e.Address, Label: e.Label, Priority: e.Priority, MonitorID: e.MonitorID,
			Drained: e.Drained, Weight: e.Weight, Region: e.Region, Healthy: true}
		if x.Priority == 0 {
			x.Priority = 1
		}
		if x.Weight == 0 {
			x.Weight = 1
		}
		if x.ID == "" {
			x.ID = uuid.NewString()
		} else {
			prev, ok := have[x.ID]
			if !ok {
				return nil, status.Error(codes.InvalidArgument, "One of the endpoints does not belong to this pool.")
			}
			if prev.Address == x.Address && prev.MonitorID == x.MonitorID {
				x.Healthy = prev.Healthy
			}
		}
		out = append(out, x)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].Address < out[j].Address
	})
	return out, nil
}

func (f *Fake) fakePoolDetail(p DNSPool) *DNSPoolDetail {
	events := make([]DNSPoolEvent, len(f.DNSPoolEvents[p.ID]))
	copy(events, f.DNSPoolEvents[p.ID])
	p.Endpoints = append([]DNSPoolEndpoint{}, p.Endpoints...)
	return &DNSPoolDetail{Pool: p, Events: events, Plan: &DNSPoolPlan{Tier: "customer", MaxPools: 10, MaxEndpoints: 5, MinTTL: 30, MaxTTL: 300}}
}

func (f *Fake) ListDNSPools(ctx context.Context, zoneID string) (*DNSPoolList, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.DNSPoolsClosed {
		return &DNSPoolList{Available: false, Pools: []DNSPool{}}, nil
	}
	out := &DNSPoolList{Available: true, Plan: &DNSPoolPlan{Tier: "customer", MaxPools: 10, MaxEndpoints: 5, MinTTL: 30, MaxTTL: 300}, Pools: []DNSPool{}}
	for _, p := range f.DNSPools {
		if zoneID == "" || p.ZoneID == zoneID {
			out.Pools = append(out.Pools, p)
		}
	}
	return out, nil
}

func (f *Fake) GetDNSPool(ctx context.Context, id string) (*DNSPoolDetail, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.DNSPoolsClosed {
		return nil, status.Error(codes.PermissionDenied, fakePoolsClosed)
	}
	i := f.poolIndex(id)
	if i < 0 {
		return nil, status.Error(codes.NotFound, "Pool was not found.")
	}
	return f.fakePoolDetail(f.DNSPools[i]), nil
}

func (f *Fake) CreateDNSPool(ctx context.Context, in CreateDNSPoolParams) (*DNSPoolDetail, error) {
	f.mu.Lock()
	f.CreateDNSPoolCalls++
	f.LastCreateDNSPool = &in
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.DNSPoolsClosed {
		return nil, status.Error(codes.PermissionDenied, fakePoolsClosed)
	}
	zoneName := ""
	for _, z := range f.Zones {
		if z.ID == in.ZoneID {
			zoneName = z.Name
		}
	}
	for _, p := range f.DNSPools {
		if p.ZoneID == in.ZoneID && strings.EqualFold(p.Name, in.Name) && p.Type == in.Type {
			return nil, status.Error(codes.AlreadyExists, "This record already has a pool.")
		}
	}
	eps, err := fakePoolEndpoints(in.Endpoints, nil)
	if err != nil {
		return nil, err
	}
	p := DNSPool{ID: uuid.NewString(), ZoneID: in.ZoneID, ZoneName: zoneName, Name: in.Name, FQDN: in.Name + "." + zoneName, Type: in.Type,
		TTL: in.TTL, HoldSeconds: in.HoldSeconds, Enabled: true, ChannelIDs: in.ChannelIDs, Mode: in.Mode, AllDown: in.AllDown,
		Fallback: in.Fallback, Endpoints: eps}
	if p.TTL == 0 {
		p.TTL = 60
	}
	if p.HoldSeconds == 0 {
		p.HoldSeconds = 300
	}
	if p.Mode == "" {
		p.Mode = "failover"
	}
	if p.AllDown == "" {
		p.AllDown = "keep"
	}
	fakePublish(&p)
	f.DNSPools = append(f.DNSPools, p)
	return f.fakePoolDetail(p), nil
}

func (f *Fake) UpdateDNSPool(ctx context.Context, in UpdateDNSPoolParams) (*DNSPoolDetail, error) {
	f.mu.Lock()
	f.UpdateDNSPoolCalls++
	f.LastUpdateDNSPool = &in
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.poolIndex(in.ID)
	if i < 0 {
		return nil, status.Error(codes.NotFound, "Pool was not found.")
	}
	p := f.DNSPools[i]
	eps, err := fakePoolEndpoints(in.Endpoints, p.Endpoints)
	if err != nil {
		return nil, err
	}
	if in.ForcedEndpointID != "" {
		kept := false
		for _, e := range p.Endpoints {
			for _, n := range in.Endpoints {
				kept = kept || (e.ID == in.ForcedEndpointID && n.ID == e.ID)
			}
		}
		if !kept {
			return nil, status.Error(codes.InvalidArgument, "The forced endpoint is not one of this pool's endpoints.")
		}
	}
	p.TTL, p.HoldSeconds, p.Enabled, p.Locked, p.ForcedEndpointID = in.TTL, in.HoldSeconds, in.Enabled, in.Locked, in.ForcedEndpointID
	p.ChannelIDs, p.Mode, p.AllDown, p.Fallback, p.Endpoints = in.ChannelIDs, in.Mode, in.AllDown, in.Fallback, eps
	if p.TTL == 0 {
		p.TTL = 60
	}
	fakePublish(&p)
	f.DNSPools[i] = p
	return f.fakePoolDetail(p), nil
}

func (f *Fake) DeleteDNSPool(ctx context.Context, id string, deleteRecord bool) (*WriteResult, error) {
	f.mu.Lock()
	f.DeleteDNSPoolCalls++
	f.LastDeleteDNSPoolRecord = deleteRecord
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	i := f.poolIndex(id)
	if i < 0 {
		return nil, status.Error(codes.NotFound, "Pool was not found.")
	}
	f.DNSPools = append(f.DNSPools[:i], f.DNSPools[i+1:]...)
	return &WriteResult{Success: true}, nil
}
