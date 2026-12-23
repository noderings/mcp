package service

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

// DNS Failover limits. The backend enforces the same windows (and the plan's
// own TTL floor and endpoint count); checking here gives the model a precise
// error before anything is sent.
const (
	poolTTLMin        = 30
	poolTTLMax        = 300
	poolHoldMax       = 86400
	poolPriorityMax   = 100
	poolWeightMax     = 1000
	poolLabelMax      = 64
	poolMaxEndpoints  = 50
	poolMaxChannelIDs = 20
)

// DNSPoolsUnavailableNote is returned with an empty list while DNS Failover
// is not open to the organization.
const DNSPoolsUnavailableNote = "DNS Failover is in early access and is not open to this organization yet. Contact NodeRings support to ask for access."

var (
	poolTypes   = map[string]struct{}{"A": {}, "AAAA": {}, "CNAME": {}}
	poolModes   = map[string]struct{}{"failover": {}, "weighted": {}, "geo": {}}
	poolAllDown = map[string]struct{}{"keep": {}, "all": {}, "fallback": {}}
)

// DNSPoolPatch changes part of a pool. A nil field keeps the current value.
type DNSPoolPatch struct {
	ID          string
	TTL         *int64
	HoldSeconds *int
	Enabled     *bool
	Locked      *bool
	Mode        *string
	AllDown     *string
	Fallback    *string
	// ChannelIDs replaces the notification channels when non-nil; an empty
	// list clears them.
	ChannelIDs *[]string
	// Endpoints replaces the whole endpoint list when non-nil. An endpoint
	// without an ID keeps the ID of the current endpoint with the same address.
	Endpoints *[]backend.DNSPoolEndpointInput
}

func errPoolsUnavailable() error {
	return toolerr.New(toolerr.CodeForbidden, "DNS Failover is not available for this organization yet", "it is in early access; contact NodeRings support to ask for access")
}

func poolAddressHint(recordType string) string {
	switch recordType {
	case "A":
		return "use a public IPv4 address"
	case "AAAA":
		return "use a public IPv6 address"
	default:
		return "use a full host name such as origin.example.net"
	}
}

// canonicalPoolAddress checks an endpoint or fallback address for the pool's
// record type and returns it the way the API stores it.
func canonicalPoolAddress(field, recordType, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if !backend.ValidDNSRdata(recordType, v) {
		return "", toolerr.New(toolerr.CodeInvalid, field+" is invalid", poolAddressHint(recordType))
	}
	if recordType == "CNAME" {
		v = strings.TrimSuffix(strings.ToLower(v), ".")
		if !strings.Contains(v, ".") || net.ParseIP(v) != nil {
			return "", toolerr.New(toolerr.CodeInvalid, field+" is invalid", poolAddressHint(recordType))
		}
		return v, nil
	}
	ip := net.ParseIP(v)
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return "", toolerr.New(toolerr.CodeInvalid, field+" is not a public address", poolAddressHint(recordType))
	}
	return ip.String(), nil
}

// canonicalPoolSettings validates everything a create and an update share and
// returns the normalised settings.
func canonicalPoolSettings(recordType string, in backend.DNSPoolSettings) (backend.DNSPoolSettings, error) {
	out := backend.DNSPoolSettings{TTL: in.TTL, HoldSeconds: in.HoldSeconds}
	if in.TTL != 0 && (in.TTL < poolTTLMin || in.TTL > poolTTLMax) {
		return out, toolerr.New(toolerr.CodeInvalid, "ttl is invalid", "use 30 to 300 seconds (your plan may set a higher minimum); omit it for the default")
	}
	if in.HoldSeconds < 0 || in.HoldSeconds > poolHoldMax {
		return out, toolerr.New(toolerr.CodeInvalid, "hold_seconds is invalid", "use 0 to 86400 seconds")
	}
	out.Mode = strings.ToLower(strings.TrimSpace(in.Mode))
	if out.Mode == "" {
		out.Mode = "failover"
	}
	if _, ok := poolModes[out.Mode]; !ok {
		return out, toolerr.New(toolerr.CodeInvalid, "mode is invalid", "use failover, weighted, or geo")
	}
	if recordType == "CNAME" && out.Mode != "failover" {
		return out, toolerr.New(toolerr.CodeInvalid, "a CNAME pool can only use failover mode", "it answers with one host name; use an A or AAAA pool for weighted or geo")
	}
	out.AllDown = strings.ToLower(strings.TrimSpace(in.AllDown))
	if out.AllDown == "" {
		out.AllDown = "keep"
	}
	if _, ok := poolAllDown[out.AllDown]; !ok {
		return out, toolerr.New(toolerr.CodeInvalid, "all_down is invalid", "use keep, all, or fallback")
	}
	if out.AllDown == "fallback" {
		fb, err := canonicalPoolAddress("fallback", recordType, in.Fallback)
		if err != nil {
			return out, err
		}
		out.Fallback = fb
	} else if strings.TrimSpace(in.Fallback) != "" {
		return out, toolerr.New(toolerr.CodeInvalid, "fallback is only used when all_down is fallback", "set all_down to fallback or leave fallback empty")
	}
	if len(in.Endpoints) == 0 {
		return out, toolerr.New(toolerr.CodeInvalid, "endpoints is required", "give at least one endpoint")
	}
	if len(in.Endpoints) > poolMaxEndpoints {
		return out, toolerr.New(toolerr.CodeInvalid, "too many endpoints", "your plan sets the limit; see plan.max_endpoints in list_dns_pools")
	}
	seen := map[string]struct{}{}
	for i, e := range in.Endpoints {
		field := fmt.Sprintf("endpoints[%d]", i)
		addr, err := canonicalPoolAddress(field+".address", recordType, e.Address)
		if err != nil {
			return out, err
		}
		if _, dup := seen[addr]; dup {
			return out, toolerr.New(toolerr.CodeInvalid, "address "+addr+" is listed twice", "give each address once")
		}
		seen[addr] = struct{}{}
		x := backend.DNSPoolEndpointInput{Address: addr, Label: strings.TrimSpace(e.Label), Priority: e.Priority, Drained: e.Drained, Weight: e.Weight}
		if x.Priority == 0 {
			x.Priority = 1
		}
		if x.Priority < 1 || x.Priority > poolPriorityMax {
			return out, toolerr.New(toolerr.CodeInvalid, field+".priority is invalid", "use 1 (answers first) to 100; a higher number is a backup")
		}
		if x.Weight == 0 {
			x.Weight = 1
		}
		if x.Weight < 1 || x.Weight > poolWeightMax {
			return out, toolerr.New(toolerr.CodeInvalid, field+".weight is invalid", "use 1 to 1000")
		}
		if len(x.Label) > poolLabelMax {
			return out, toolerr.New(toolerr.CodeInvalid, field+".label is too long", "use up to 64 characters")
		}
		if region := strings.ToUpper(strings.TrimSpace(e.Region)); region != "" {
			if out.Mode != "geo" {
				return out, toolerr.New(toolerr.CodeInvalid, field+".region is only used in geo mode", "set mode to geo or leave region empty")
			}
			if _, ok := geoContinents[region]; !ok {
				return out, toolerr.New(toolerr.CodeInvalid, field+".region is invalid", "use AF, AN, AS, EU, NA, OC, or SA, or leave it empty")
			}
			x.Region = region
		}
		if id := strings.TrimSpace(e.ID); id != "" {
			if err := validateUUID(field+".id", id); err != nil {
				return out, err
			}
			x.ID = id
		}
		if id := strings.TrimSpace(e.MonitorID); id != "" {
			if err := validateUUID(field+".monitor_id", id); err != nil {
				return out, err
			}
			x.MonitorID = id
		}
		out.Endpoints = append(out.Endpoints, x)
	}
	if len(in.ChannelIDs) > poolMaxChannelIDs {
		return out, toolerr.New(toolerr.CodeInvalid, "too many channel_ids", "use at most 20 notification channels")
	}
	out.ChannelIDs = []string{}
	for _, raw := range in.ChannelIDs {
		id := strings.TrimSpace(raw)
		if _, err := uuid.Parse(id); err != nil {
			return out, toolerr.New(toolerr.CodeInvalid, "channel_ids must be UUIDs", "use notification channel UUIDs")
		}
		out.ChannelIDs = append(out.ChannelIDs, id)
	}
	return out, nil
}

// ListDNSPools returns the organization's DNS Failover pools, optionally of
// one zone, with the plan limits.
func (s *Service) ListDNSPools(ctx context.Context, zoneID string) (*backend.DNSPoolList, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	zoneID = strings.TrimSpace(zoneID)
	if zoneID != "" {
		if err := validateUUID("zone_id", zoneID); err != nil {
			return nil, err
		}
		if err := s.requireDNSZone(ctx, zoneID); err != nil {
			return nil, err
		}
	}
	out, err := s.client.ListDNSPools(s.withTimeout(ctx), zoneID)
	if err != nil {
		return nil, mapErr(err)
	}
	if !out.Available {
		out.Note = DNSPoolsUnavailableNote
	}
	if out.Pools == nil {
		out.Pools = []backend.DNSPool{}
	}
	sort.SliceStable(out.Pools, func(i, j int) bool {
		if out.Pools[i].FQDN != out.Pools[j].FQDN {
			return out.Pools[i].FQDN < out.Pools[j].FQDN
		}
		return out.Pools[i].Type < out.Pools[j].Type
	})
	return out, nil
}

// requireDNSPool confirms the pool is one of the organization's pools.
func (s *Service) requireDNSPool(ctx context.Context, id string) error {
	list, err := s.client.ListDNSPools(s.withTimeout(ctx), "")
	if err != nil {
		return mapErr(err)
	}
	if !list.Available {
		return errPoolsUnavailable()
	}
	if !listed(list.Pools, id, func(p backend.DNSPool) string { return p.ID }) {
		return errNotFound()
	}
	return nil
}

// GetDNSPool returns one pool with its endpoints' health and its latest events.
func (s *Service) GetDNSPool(ctx context.Context, id string) (*backend.DNSPoolDetail, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	if err := s.requireDNSPool(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.GetDNSPool(s.withTimeout(ctx), id)
	return out, mapErr(err)
}

func (s *Service) CreateDNSPool(ctx context.Context, in backend.CreateDNSPoolParams) (*backend.DNSPoolDetail, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("zone_id", in.ZoneID); err != nil {
		return nil, err
	}
	name, err := canonicalGeoName(in.Name)
	if err != nil {
		return nil, err
	}
	recordType := strings.ToUpper(strings.TrimSpace(in.Type))
	if _, ok := poolTypes[recordType]; !ok {
		return nil, toolerr.New(toolerr.CodeInvalid, "type is invalid", "a pool can be an A, AAAA, or CNAME record")
	}
	for i, e := range in.Endpoints {
		if strings.TrimSpace(e.ID) != "" {
			return nil, toolerr.New(toolerr.CodeInvalid, fmt.Sprintf("endpoints[%d].id must be empty", i), "a new pool's endpoints get their IDs from the API")
		}
	}
	set, err := canonicalPoolSettings(recordType, in.DNSPoolSettings)
	if err != nil {
		return nil, err
	}
	zoneID := strings.TrimSpace(in.ZoneID)
	if err := s.requireDNSZone(ctx, zoneID); err != nil {
		return nil, err
	}
	out, err := s.client.CreateDNSPool(s.withTimeout(ctx), backend.CreateDNSPoolParams{ZoneID: zoneID, Name: name, Type: recordType, DNSPoolSettings: set})
	if err != nil {
		return nil, mapPoolErr(err)
	}
	return out, nil
}

// mapPoolErr keeps the API's own sentence for a rejected pool (for example
// "Monitor web cannot decide health: use a ping, port, HTTP or game check.")
// and explains a refusal that means the feature is not open.
func mapPoolErr(err error) error {
	te := toolerr.MapKeepingInvalidMessage(err)
	if te.Code == toolerr.CodeForbidden {
		te.Hint = "DNS Failover is in early access: the organization may not have it yet. Otherwise check the service account's DNS roles."
	}
	return te
}

func currentEndpoints(p backend.DNSPool) []backend.DNSPoolEndpointInput {
	out := make([]backend.DNSPoolEndpointInput, 0, len(p.Endpoints))
	for _, e := range p.Endpoints {
		out = append(out, backend.DNSPoolEndpointInput{
			ID: e.ID, Address: e.Address, Label: e.Label, Priority: e.Priority,
			MonitorID: e.MonitorID, Drained: e.Drained, Weight: e.Weight, Region: e.Region,
		})
	}
	return out
}

// loadDNSPool reads the pool an update starts from. The API replaces every
// setting on update, so each change is applied on top of the current state.
func (s *Service) loadDNSPool(ctx context.Context, id string) (*backend.DNSPool, error) {
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	if err := s.requireDNSPool(ctx, id); err != nil {
		return nil, err
	}
	cur, err := s.client.GetDNSPool(s.withTimeout(ctx), id)
	if err != nil {
		return nil, mapErr(err)
	}
	return &cur.Pool, nil
}

func fullUpdate(p *backend.DNSPool) backend.UpdateDNSPoolParams {
	return backend.UpdateDNSPoolParams{
		ID: p.ID, Enabled: p.Enabled, Locked: p.Locked, ForcedEndpointID: p.ForcedEndpointID,
		DNSPoolSettings: backend.DNSPoolSettings{
			TTL: p.TTL, HoldSeconds: p.HoldSeconds, Endpoints: currentEndpoints(*p), ChannelIDs: p.ChannelIDs,
			Mode: p.Mode, AllDown: p.AllDown, Fallback: p.Fallback,
		},
	}
}

func (s *Service) sendPoolUpdate(ctx context.Context, recordType string, up backend.UpdateDNSPoolParams) (*backend.DNSPoolDetail, error) {
	set, err := canonicalPoolSettings(recordType, up.DNSPoolSettings)
	if err != nil {
		return nil, err
	}
	up.DNSPoolSettings = set
	out, err := s.client.UpdateDNSPool(s.withTimeout(ctx), up)
	if err != nil {
		return nil, mapPoolErr(err)
	}
	return out, nil
}

// UpdateDNSPool applies the given changes to a pool and leaves every other
// setting as it is.
func (s *Service) UpdateDNSPool(ctx context.Context, patch DNSPoolPatch) (*backend.DNSPoolDetail, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	cur, err := s.loadDNSPool(ctx, patch.ID)
	if err != nil {
		return nil, err
	}
	up := fullUpdate(cur)
	if patch.TTL != nil {
		if *patch.TTL == 0 {
			return nil, toolerr.New(toolerr.CodeInvalid, "ttl is invalid", "use 30 to 300 seconds, or omit ttl to keep the current value")
		}
		up.TTL = *patch.TTL
	}
	if patch.HoldSeconds != nil {
		up.HoldSeconds = *patch.HoldSeconds
	}
	if patch.Enabled != nil {
		up.Enabled = *patch.Enabled
	}
	if patch.Locked != nil {
		up.Locked = *patch.Locked
	}
	if patch.Mode != nil {
		up.Mode = strings.ToLower(strings.TrimSpace(*patch.Mode))
	}
	if patch.AllDown != nil {
		up.AllDown = *patch.AllDown
		// Leaving fallback mode drops the stored fallback address.
		if strings.ToLower(strings.TrimSpace(*patch.AllDown)) != "fallback" && patch.Fallback == nil {
			up.Fallback = ""
		}
	}
	if patch.Fallback != nil {
		up.Fallback = *patch.Fallback
	}
	if patch.ChannelIDs != nil {
		up.ChannelIDs = *patch.ChannelIDs
	}
	if patch.Endpoints != nil {
		byAddr := map[string]string{}
		for _, e := range cur.Endpoints {
			byAddr[strings.ToLower(e.Address)] = e.ID
		}
		eps := make([]backend.DNSPoolEndpointInput, 0, len(*patch.Endpoints))
		kept := map[string]struct{}{}
		for _, e := range *patch.Endpoints {
			if strings.TrimSpace(e.ID) == "" {
				if addr, err := canonicalPoolAddress("address", cur.Type, e.Address); err == nil {
					e.ID = byAddr[addr]
				}
			}
			kept[strings.TrimSpace(e.ID)] = struct{}{}
			eps = append(eps, e)
		}
		up.Endpoints = eps
		if _, ok := kept[up.ForcedEndpointID]; up.ForcedEndpointID != "" && !ok {
			return nil, toolerr.New(toolerr.CodeInvalid, "the new endpoint list drops the forced endpoint",
				"keep that endpoint, or clear the force first with update_dns_pool_steering action unforce")
		}
	} else if up.Mode != "geo" && (patch.Mode != nil) {
		// Regions only exist in geo mode; the API clears them on other modes.
		for i := range up.Endpoints {
			up.Endpoints[i].Region = ""
		}
	}
	return s.sendPoolUpdate(ctx, cur.Type, up)
}

// SteerDNSPool is the manual control of a pool: drain or undrain one
// endpoint, or force one endpoint to answer and clear that again.
func (s *Service) SteerDNSPool(ctx context.Context, id, action, endpoint string) (*backend.DNSPoolDetail, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "drain", "undrain", "force", "unforce":
	default:
		return nil, toolerr.New(toolerr.CodeInvalid, "action is invalid", "use drain, undrain, force, or unforce")
	}
	endpoint = strings.TrimSpace(endpoint)
	if action != "unforce" && endpoint == "" {
		return nil, toolerr.New(toolerr.CodeInvalid, "endpoint is required", "give the endpoint's id or address (see get_dns_pool)")
	}
	cur, err := s.loadDNSPool(ctx, id)
	if err != nil {
		return nil, err
	}
	up := fullUpdate(cur)
	if action == "unforce" {
		up.ForcedEndpointID = ""
		return s.sendPoolUpdate(ctx, cur.Type, up)
	}
	target := -1
	for i, e := range up.Endpoints {
		if e.ID == endpoint || strings.EqualFold(e.Address, endpoint) || strings.EqualFold(e.Address, strings.TrimSuffix(endpoint, ".")) {
			target = i
		}
	}
	if target < 0 {
		if ip := net.ParseIP(endpoint); ip != nil {
			for i, e := range up.Endpoints {
				if other := net.ParseIP(e.Address); other != nil && other.Equal(ip) {
					target = i
				}
			}
		}
	}
	if target < 0 {
		return nil, toolerr.New(toolerr.CodeNotFound, "endpoint is not in this pool", "use an endpoint id or address from get_dns_pool")
	}
	switch action {
	case "drain":
		up.Endpoints[target].Drained = true
	case "undrain":
		up.Endpoints[target].Drained = false
	case "force":
		up.ForcedEndpointID = up.Endpoints[target].ID
	}
	return s.sendPoolUpdate(ctx, cur.Type, up)
}

// DeleteDNSPool removes a pool. With deleteRecord the DNS record goes too;
// otherwise it stays as a normal record with the addresses it answers with now.
func (s *Service) DeleteDNSPool(ctx context.Context, id string, deleteRecord bool) (*backend.WriteResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("id", id); err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	if err := s.requireDNSPool(ctx, id); err != nil {
		return nil, err
	}
	out, err := s.client.DeleteDNSPool(s.withTimeout(ctx), id, deleteRecord)
	if err != nil {
		return nil, mapPoolErr(err)
	}
	return out, nil
}
