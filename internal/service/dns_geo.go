package service

import (
	"context"
	"regexp"
	"sort"
	"strings"

	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

// GeoDNS limits. The backend enforces the same TTL window; the map cap keeps
// one tool call from submitting an unbounded policy.
const (
	geoTTLMin      = 30
	geoTTLMax      = 60
	geoMaxMapCodes = 300
)

var (
	geoRecordTypes = map[string]struct{}{"A": {}, "AAAA": {}, "CNAME": {}, "SRV": {}, "NAPTR": {}}
	geoContinents  = map[string]struct{}{"AF": {}, "AN": {}, "AS": {}, "EU": {}, "NA": {}, "OC": {}, "SA": {}}
	geoCountryRe   = regexp.MustCompile(`^[A-Z]{2}$`)
	geoRegionRe    = regexp.MustCompile(`^[A-Z]{2}-[A-Z0-9]{1,8}$`)
	geoKinds       = map[string]struct{}{"continent": {}, "country": {}, "region": {}, "group": {}}
)

func canonicalGeoType(t string) (string, error) {
	n := strings.ToUpper(strings.TrimSpace(t))
	if _, ok := geoRecordTypes[n]; !ok {
		return "", toolerr.New(toolerr.CodeInvalid, "type is invalid", "GeoDNS supports A, AAAA, CNAME, SRV, or NAPTR")
	}
	return n, nil
}

func canonicalGeoName(name string) (string, error) {
	if err := validateRequired("name", name); err != nil {
		return "", err
	}
	n := strings.TrimSpace(name)
	// SRV owners use service labels such as _sip._tcp; check them as hostnames
	// with the leading underscore removed.
	labels := strings.Split(n, ".")
	for i, l := range labels {
		if len(l) > 1 && l[0] == '_' {
			labels[i] = l[1:]
		}
	}
	if !backend.ValidDNSRdata("CNAME", strings.Join(labels, ".")) {
		return "", toolerr.New(toolerr.CodeInvalid, "name is invalid", "use '@', a relative label, or a DNS hostname")
	}
	return n, nil
}

// relativeGeoName mirrors the backend's stored form: "@" for the apex, the
// label part for names inside the zone, lowercase, no trailing dot.
func relativeGeoName(zone, name string) string {
	apex := strings.TrimSuffix(strings.ToLower(zone), ".")
	n := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if n == "" || n == "@" || n == apex {
		return "@"
	}
	return strings.TrimSuffix(n, "."+apex)
}

func validGeoTarget(recordType, target string) bool {
	switch recordType {
	case "A", "AAAA", "CNAME":
		return backend.ValidDNSRdata(recordType, target)
	default:
		// SRV and NAPTR are checked by the backend, which returns the reason.
		return strings.TrimSpace(target) != "" && len(target) <= 1024
	}
}

func geoTargetHint(recordType string) string {
	switch recordType {
	case "A":
		return "use an IPv4 address"
	case "AAAA":
		return "use an IPv6 address"
	case "CNAME":
		return "use a hostname"
	default:
		return "use rdata in presentation format for " + recordType
	}
}

// canonicalGeoMap uppercases codes, checks their shape and validates targets.
func canonicalGeoMap(field, recordType string, in map[string]string, keyOK func(string) bool, keyHint string) (map[string]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if len(in) > geoMaxMapCodes {
		return nil, toolerr.New(toolerr.CodeInvalid, field+" has too many codes", "use at most 300 codes per map")
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		code := strings.ToUpper(strings.TrimSpace(k))
		if !keyOK(code) {
			return nil, toolerr.New(toolerr.CodeInvalid, field+" code "+k+" is invalid", keyHint)
		}
		if _, dup := out[code]; dup {
			return nil, toolerr.New(toolerr.CodeInvalid, field+" code "+code+" is repeated", "give each code once")
		}
		target := strings.TrimSpace(v)
		if !validGeoTarget(recordType, target) {
			return nil, toolerr.New(toolerr.CodeInvalid, field+" "+code+" target is invalid", geoTargetHint(recordType))
		}
		out[code] = target
	}
	return out, nil
}

func (s *Service) lookupDNSZone(ctx context.Context, id string) (*backend.DNSZoneSummary, error) {
	zones, err := s.client.ListDNSZones(s.withTimeout(ctx))
	if err != nil {
		return nil, mapErr(err)
	}
	for i := range zones {
		if zones[i].ID == id {
			return &zones[i], nil
		}
	}
	return nil, errNotFound()
}

// ListDNSGeoLocations returns the codes usable as GeoDNS map keys, filtered by
// kind, parent (e.g. "US" for US regions) and a case-insensitive name/code query.
func (s *Service) ListDNSGeoLocations(ctx context.Context, kind, parent, query string) ([]backend.DNSGeoLocation, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "" {
		if _, ok := geoKinds[kind]; !ok {
			return nil, toolerr.New(toolerr.CodeInvalid, "kind is invalid", "use continent, country, region, or group")
		}
	}
	parent = strings.ToUpper(strings.TrimSpace(parent))
	query = strings.ToLower(strings.TrimSpace(query))
	locs, err := s.client.ListDNSGeoLocations(s.withTimeout(ctx), kind)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]backend.DNSGeoLocation, 0, len(locs))
	for _, l := range locs {
		if parent != "" && !strings.EqualFold(l.Parent, parent) && !strings.EqualFold(l.Continent, parent) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(l.Code), query) && !strings.Contains(strings.ToLower(l.Name), query) {
			continue
		}
		out = append(out, l)
	}
	return out, nil
}

func (s *Service) ListDNSGeoRecords(ctx context.Context, zoneID string) ([]backend.DNSGeoRecord, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("zone_id", zoneID); err != nil {
		return nil, err
	}
	zoneID = strings.TrimSpace(zoneID)
	if err := s.requireDNSZone(ctx, zoneID); err != nil {
		return nil, err
	}
	out, err := s.client.ListDNSGeoRecords(s.withTimeout(ctx), zoneID)
	if err != nil {
		return nil, mapErr(err)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Type < out[j].Type
	})
	return out, nil
}

func (s *Service) CheckDNSGeoRecord(ctx context.Context, in backend.CheckDNSGeoRecordParams) (*backend.DNSGeoCheckResult, error) {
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
	recordType, err := canonicalGeoType(in.Type)
	if err != nil {
		return nil, err
	}
	continent := strings.ToUpper(strings.TrimSpace(in.Continent))
	country := strings.ToUpper(strings.TrimSpace(in.Country))
	region := strings.ToUpper(strings.TrimSpace(in.Region))
	if continent == "" && country == "" && region == "" {
		return nil, toolerr.New(toolerr.CodeInvalid, "location is required", "set continent, country, or region")
	}
	if continent != "" {
		if _, ok := geoContinents[continent]; !ok {
			return nil, toolerr.New(toolerr.CodeInvalid, "continent is invalid", "use AF, AN, AS, EU, NA, OC, or SA")
		}
	}
	if country != "" && !geoCountryRe.MatchString(country) {
		return nil, toolerr.New(toolerr.CodeInvalid, "country is invalid", "use an ISO 3166-1 alpha-2 code such as DE")
	}
	if region != "" && !geoRegionRe.MatchString(region) {
		return nil, toolerr.New(toolerr.CodeInvalid, "region is invalid", "use a code such as US-CA or a group such as US-EAST")
	}
	zoneID := strings.TrimSpace(in.ZoneID)
	if err := s.requireDNSZone(ctx, zoneID); err != nil {
		return nil, err
	}
	out, err := s.client.CheckDNSGeoRecord(s.withTimeout(ctx), backend.CheckDNSGeoRecordParams{
		ZoneID: zoneID, Name: name, Type: recordType,
		Continent: continent, Country: country, Region: region,
	})
	return out, mapErr(err)
}

func (s *Service) UpsertDNSGeoRecord(ctx context.Context, in backend.UpsertDNSGeoRecordParams) (*backend.DNSGeoRecord, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("zone_id", in.ZoneID); err != nil {
		return nil, err
	}
	name, err := canonicalGeoName(in.Record.Name)
	if err != nil {
		return nil, err
	}
	recordType, err := canonicalGeoType(in.Record.Type)
	if err != nil {
		return nil, err
	}
	if in.Record.TTL != 0 && (in.Record.TTL < geoTTLMin || in.Record.TTL > geoTTLMax) {
		return nil, toolerr.New(toolerr.CodeInvalid, "ttl is invalid", "GeoDNS TTL must be between 30 and 60 seconds; omit it for 60")
	}
	if err := validateRequired("default_target", in.Record.DefaultTarget); err != nil {
		return nil, err
	}
	def := strings.TrimSpace(in.Record.DefaultTarget)
	if !validGeoTarget(recordType, def) {
		return nil, toolerr.New(toolerr.CodeInvalid, "default_target is invalid", geoTargetHint(recordType))
	}
	continents, err := canonicalGeoMap("continents", recordType, in.Record.Continents,
		func(c string) bool { _, ok := geoContinents[c]; return ok }, "use AF, AN, AS, EU, NA, OC, or SA")
	if err != nil {
		return nil, err
	}
	countries, err := canonicalGeoMap("countries", recordType, in.Record.Countries,
		geoCountryRe.MatchString, "use ISO 3166-1 alpha-2 codes such as DE")
	if err != nil {
		return nil, err
	}
	regions, err := canonicalGeoMap("regions", recordType, in.Record.Regions,
		geoRegionRe.MatchString, "use codes such as US-CA, or groups such as US-EAST (see list_dns_geo_locations)")
	if err != nil {
		return nil, err
	}
	zoneID := strings.TrimSpace(in.ZoneID)
	zone, err := s.lookupDNSZone(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	if !in.AllowOverwrite {
		existing, err := s.client.ListDNSGeoRecords(s.withTimeout(ctx), zoneID)
		if err != nil {
			return nil, mapErr(err)
		}
		want := relativeGeoName(zone.Name, name)
		for _, rec := range existing {
			if relativeGeoName(zone.Name, rec.Name) == want && strings.EqualFold(rec.Type, recordType) {
				return nil, toolerr.New(toolerr.CodeInvalid, "geo record already exists", "set allow_overwrite true to replace it")
			}
		}
	}
	out, err := s.client.UpsertDNSGeoRecord(s.withTimeout(ctx), backend.UpsertDNSGeoRecordParams{
		ZoneID: zoneID,
		Record: backend.DNSGeoRecord{
			Name:          name,
			Type:          recordType,
			TTL:           in.Record.TTL,
			DefaultTarget: def,
			Continents:    continents,
			Countries:     countries,
			Regions:       regions,
		},
		AllowOverwrite: in.AllowOverwrite,
	})
	if err != nil {
		return nil, toolerr.MapKeepingInvalidMessage(err)
	}
	return out, nil
}

func (s *Service) DeleteDNSGeoRecord(ctx context.Context, zoneID, name, recordType string) (*backend.WriteResult, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if err := validateUUID("zone_id", zoneID); err != nil {
		return nil, err
	}
	n, err := canonicalGeoName(name)
	if err != nil {
		return nil, err
	}
	t, err := canonicalGeoType(recordType)
	if err != nil {
		return nil, err
	}
	zoneID = strings.TrimSpace(zoneID)
	if err := s.requireDNSZone(ctx, zoneID); err != nil {
		return nil, err
	}
	out, err := s.client.DeleteDNSGeoRecord(s.withTimeout(ctx), zoneID, n, t)
	if err != nil {
		return nil, toolerr.MapKeepingInvalidMessage(err)
	}
	return out, nil
}
