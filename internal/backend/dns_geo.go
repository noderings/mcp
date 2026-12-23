package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
)

const (
	pathDNSGeoRecords     = "/v1/dns/zones/%s/geo-records"
	pathDNSGeoRecordCheck = "/v1/dns/zones/%s/geo-records:check"
	pathDNSGeoLocations   = "/v1/dns/geo-locations"
)

// DNSGeoRecord is one GeoDNS policy: a name+type that answers with a
// different target depending on where the resolver is. The most specific
// match wins: region, region group, country, continent, then the default.
type DNSGeoRecord struct {
	Name          string            `json:"name"`
	Type          string            `json:"type"`
	TTL           int64             `json:"ttl,omitempty"`
	DefaultTarget string            `json:"default_target"`
	Continents    map[string]string `json:"continents,omitempty"`
	Countries     map[string]string `json:"countries,omitempty"`
	Regions       map[string]string `json:"regions,omitempty"`
}

// DNSGeoLocation is one code that can key a GeoDNS map.
type DNSGeoLocation struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Parent    string   `json:"parent,omitempty"`
	Continent string   `json:"continent,omitempty"`
	Members   []string `json:"members,omitempty"`
}

// DNSGeoCheckResult is the answer a resolver at the given location would get.
type DNSGeoCheckResult struct {
	Target      string `json:"target"`
	MatchedBy   string `json:"matched_by"`
	MatchedCode string `json:"matched_code,omitempty"`
}

// UpsertDNSGeoRecordParams is the GeoDNS upsert input.
type UpsertDNSGeoRecordParams struct {
	ZoneID         string
	Record         DNSGeoRecord
	AllowOverwrite bool
}

// CheckDNSGeoRecordParams simulates a lookup from a location.
type CheckDNSGeoRecordParams struct {
	ZoneID    string
	Name      string
	Type      string
	Continent string
	Country   string
	Region    string
}

func mapDNSGeoRecord(r *protov1.DnsGeoRecord) DNSGeoRecord {
	if r == nil {
		return DNSGeoRecord{}
	}
	return DNSGeoRecord{
		Name:          r.GetName(),
		Type:          r.GetType(),
		TTL:           int64(r.GetTtl()),
		DefaultTarget: r.GetDefaultRdata(),
		Continents:    r.GetContinents(),
		Countries:     r.GetCountries(),
		Regions:       r.GetRegions(),
	}
}

func dnsGeoRecordProto(r DNSGeoRecord) *protov1.DnsGeoRecord {
	return &protov1.DnsGeoRecord{
		Name:         r.Name,
		Type:         r.Type,
		Ttl:          uint32(r.TTL),
		DefaultRdata: r.DefaultTarget,
		Continents:   r.Continents,
		Countries:    r.Countries,
		Regions:      r.Regions,
	}
}

func mapDNSGeoLocations(in []*protov1.DnsGeoLocation) []DNSGeoLocation {
	out := make([]DNSGeoLocation, 0, len(in))
	for _, l := range in {
		if l == nil {
			continue
		}
		out = append(out, DNSGeoLocation{
			Code:      l.GetCode(),
			Name:      l.GetName(),
			Kind:      l.GetKind(),
			Parent:    l.GetParent(),
			Continent: l.GetContinent(),
			Members:   l.GetMembers(),
		})
	}
	return out
}

func mapDNSGeoRecords(in []*protov1.DnsGeoRecord) []DNSGeoRecord {
	out := make([]DNSGeoRecord, 0, len(in))
	for _, r := range in {
		if r == nil {
			continue
		}
		out = append(out, mapDNSGeoRecord(r))
	}
	return out
}

// gRPC

func (c *grpcClient) ListDNSGeoRecords(ctx context.Context, zoneID string) ([]DNSGeoRecord, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.dnsRecords.ListDnsGeoRecords(ctx, &protov1.ListDnsGeoRecordsRequest{ZoneId: zoneID})
	if err != nil {
		return nil, err
	}
	return mapDNSGeoRecords(resp.GetRecords()), nil
}

func (c *grpcClient) ListDNSGeoLocations(ctx context.Context, kind string) ([]DNSGeoLocation, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.dnsRecords.ListDnsGeoLocations(ctx, &protov1.ListDnsGeoLocationsRequest{Kind: kind})
	if err != nil {
		return nil, err
	}
	return mapDNSGeoLocations(resp.GetLocations()), nil
}

func (c *grpcClient) CheckDNSGeoRecord(ctx context.Context, in CheckDNSGeoRecordParams) (*DNSGeoCheckResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.dnsRecords.CheckDnsGeoRecord(ctx, &protov1.CheckDnsGeoRecordRequest{
		ZoneId:    in.ZoneID,
		Name:      in.Name,
		Type:      in.Type,
		Continent: in.Continent,
		Country:   in.Country,
		Region:    in.Region,
	})
	if err != nil {
		return nil, err
	}
	return &DNSGeoCheckResult{Target: resp.GetRdata(), MatchedBy: resp.GetMatchedBy(), MatchedCode: resp.GetMatchedCode()}, nil
}

func (c *grpcClient) UpsertDNSGeoRecord(ctx context.Context, in UpsertDNSGeoRecordParams) (*DNSGeoRecord, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	rec, err := c.dnsRecords.UpsertDnsGeoRecord(ctx, &protov1.UpsertDnsGeoRecordRequest{
		ZoneId: in.ZoneID,
		Record: dnsGeoRecordProto(in.Record),
	})
	if err != nil {
		return nil, err
	}
	out := mapDNSGeoRecord(rec)
	return &out, nil
}

func (c *grpcClient) DeleteDNSGeoRecord(ctx context.Context, zoneID, name, recordType string) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.dnsRecords.DeleteDnsGeoRecord(ctx, &protov1.DeleteDnsGeoRecordRequest{ZoneId: zoneID, Name: name, Type: recordType})
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

// HTTP gateway

func (c *httpClient) ListDNSGeoRecords(ctx context.Context, zoneID string) ([]DNSGeoRecord, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.ListDnsGeoRecordsResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathDNSGeoRecords, url.PathEscape(zoneID)), nil, &resp); err != nil {
		return nil, err
	}
	return mapDNSGeoRecords(resp.GetRecords()), nil
}

func (c *httpClient) ListDNSGeoLocations(ctx context.Context, kind string) ([]DNSGeoLocation, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	path := pathDNSGeoLocations
	if kind != "" {
		path += "?" + url.Values{"kind": {kind}}.Encode()
	}
	var resp protov1.ListDnsGeoLocationsResponse
	if err := c.do(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	return mapDNSGeoLocations(resp.GetLocations()), nil
}

func (c *httpClient) CheckDNSGeoRecord(ctx context.Context, in CheckDNSGeoRecordParams) (*DNSGeoCheckResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.CheckDnsGeoRecordResponse
	err := c.do(ctx, http.MethodPost, fmt.Sprintf(pathDNSGeoRecordCheck, url.PathEscape(in.ZoneID)), &protov1.CheckDnsGeoRecordRequest{
		ZoneId:    in.ZoneID,
		Name:      in.Name,
		Type:      in.Type,
		Continent: in.Continent,
		Country:   in.Country,
		Region:    in.Region,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &DNSGeoCheckResult{Target: resp.GetRdata(), MatchedBy: resp.GetMatchedBy(), MatchedCode: resp.GetMatchedCode()}, nil
}

func (c *httpClient) UpsertDNSGeoRecord(ctx context.Context, in UpsertDNSGeoRecordParams) (*DNSGeoRecord, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var rec protov1.DnsGeoRecord
	err := c.do(ctx, http.MethodPut, fmt.Sprintf(pathDNSGeoRecords, url.PathEscape(in.ZoneID)), &protov1.UpsertDnsGeoRecordRequest{
		ZoneId: in.ZoneID,
		Record: dnsGeoRecordProto(in.Record),
	}, &rec)
	if err != nil {
		return nil, err
	}
	out := mapDNSGeoRecord(&rec)
	return &out, nil
}

func (c *httpClient) DeleteDNSGeoRecord(ctx context.Context, zoneID, name, recordType string) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	q := url.Values{"name": {name}, "type": {recordType}}
	var resp protov1.SuccessResponse
	if err := c.do(ctx, http.MethodDelete, fmt.Sprintf(pathDNSGeoRecords, url.PathEscape(zoneID))+"?"+q.Encode(), nil, &resp); err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

// Fake

func geoKey(name, recordType string) string {
	return strings.ToLower(name) + "/" + strings.ToUpper(recordType)
}

func (f *Fake) ListDNSGeoRecords(ctx context.Context, zoneID string) ([]DNSGeoRecord, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]DNSGeoRecord, len(f.GeoRecords))
	copy(out, f.GeoRecords)
	return out, nil
}

func (f *Fake) ListDNSGeoLocations(ctx context.Context, kind string) ([]DNSGeoLocation, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]DNSGeoLocation, 0, len(f.GeoLocations))
	for _, l := range f.GeoLocations {
		if kind == "" || l.Kind == kind {
			out = append(out, l)
		}
	}
	return out, nil
}

func (f *Fake) CheckDNSGeoRecord(ctx context.Context, in CheckDNSGeoRecordParams) (*DNSGeoCheckResult, error) {
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.GeoRecords {
		if geoKey(r.Name, r.Type) != geoKey(in.Name, in.Type) {
			continue
		}
		if v, ok := r.Regions[in.Region]; ok && in.Region != "" {
			return &DNSGeoCheckResult{Target: v, MatchedBy: "region", MatchedCode: in.Region}, nil
		}
		if v, ok := r.Countries[in.Country]; ok && in.Country != "" {
			return &DNSGeoCheckResult{Target: v, MatchedBy: "country", MatchedCode: in.Country}, nil
		}
		if v, ok := r.Continents[in.Continent]; ok && in.Continent != "" {
			return &DNSGeoCheckResult{Target: v, MatchedBy: "continent", MatchedCode: in.Continent}, nil
		}
		return &DNSGeoCheckResult{Target: r.DefaultTarget, MatchedBy: "default"}, nil
	}
	return nil, status.Error(codes.NotFound, "Geo record was not found.")
}

func (f *Fake) UpsertDNSGeoRecord(ctx context.Context, in UpsertDNSGeoRecordParams) (*DNSGeoRecord, error) {
	f.mu.Lock()
	f.UpsertDNSGeoRecordCalls++
	f.LastUpsertDNSGeoRecord = &in
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := in.Record
	if rec.TTL == 0 {
		rec.TTL = 60
	}
	for i, r := range f.GeoRecords {
		if geoKey(r.Name, r.Type) == geoKey(rec.Name, rec.Type) {
			f.GeoRecords[i] = rec
			return &rec, nil
		}
	}
	f.GeoRecords = append(f.GeoRecords, rec)
	return &rec, nil
}

func (f *Fake) DeleteDNSGeoRecord(ctx context.Context, zoneID, name, recordType string) (*WriteResult, error) {
	f.mu.Lock()
	f.DeleteDNSGeoRecordCalls++
	f.mu.Unlock()
	if err := f.fail(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, r := range f.GeoRecords {
		if geoKey(r.Name, r.Type) == geoKey(name, recordType) {
			f.GeoRecords = append(f.GeoRecords[:i], f.GeoRecords[i+1:]...)
			return &WriteResult{Success: true}, nil
		}
	}
	return nil, status.Error(codes.NotFound, "Geo record was not found.")
}
