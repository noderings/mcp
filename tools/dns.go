package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"

	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type zoneIDArgs struct {
	ZoneID string `json:"zone_id" jsonschema:"required,description=DNS zone UUID"`
}

func RegisterDNS(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_dns_zones", "List DNS zones.",
		func(ctx context.Context, _ emptyArgs) ([]backend.DNSZoneSummary, error) {
			return svc.ListDNSZones(ctx)
		},
		readOnlyOpts("list_dns_zones")).Register(s)

	noderingsmcp.MustTool("get_dns_zone", "Get a DNS zone by UUID.",
		func(ctx context.Context, args idArgs) (*backend.DNSZoneSummary, error) {
			return svc.GetDNSZone(ctx, args.ID)
		},
		readOnlyOpts("get_dns_zone")).Register(s)

	noderingsmcp.MustTool("list_dns_records", "List DNS records in a zone.",
		func(ctx context.Context, args zoneIDArgs) ([]backend.DNSRecordSummary, error) {
			return svc.ListDNSRecords(ctx, args.ZoneID)
		},
		readOnlyOpts("list_dns_records")).Register(s)

	RegisterDNSGeo(s, svc)
	RegisterDNSPools(s, svc)
}

type createDNSRecordArgs struct {
	ZoneID         string `json:"zone_id" jsonschema:"required,description=DNS zone UUID"`
	Name           string `json:"name" jsonschema:"required,description=Record name (@\\, relative label\\, or hostname)"`
	Type           string `json:"type" jsonschema:"required,description=Record type: A\\, AAAA\\, CNAME\\, MX\\, or TXT"`
	Content        string `json:"content" jsonschema:"required,description=Record data matching the type"`
	TTL            int64  `json:"ttl,omitempty" jsonschema:"description=TTL in seconds"`
	AllowOverwrite bool   `json:"allow_overwrite,omitempty" jsonschema:"description=If true\\, upsert an existing name+type; default false (create only)"`
}

type createDNSZoneArgs struct {
	Name string `json:"name" jsonschema:"required,description=Apex domain to host\\, e.g. example.com"`
}

func RegisterDNSWrites(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("create_dns_zone", "Create a blank DNS zone for an apex domain. Use the returned id with upsert_dns_record. Does not import existing records. The zone stays pending until the registrar delegates the domain to the returned nameservers. Fails with already_exists if the domain is already hosted (use list_dns_zones) and when the zone quota is reached.",
		func(ctx context.Context, args createDNSZoneArgs) (*backend.DNSZoneSummary, error) {
			return svc.CreateDNSZone(ctx, args.Name)
		},
		writeOpts("create_dns_zone", false, false)).Register(s)

	noderingsmcp.MustTool("upsert_dns_record", "Create a DNS record. Overwrites an existing name+type only when allow_overwrite is true. Types: A, AAAA, CNAME, MX, TXT.",
		func(ctx context.Context, args createDNSRecordArgs) (*backend.DNSRecordSummary, error) {
			return svc.CreateDNSRecord(ctx, backend.CreateDNSRecordParams{
				ZoneID:         args.ZoneID,
				Name:           args.Name,
				Type:           args.Type,
				Content:        args.Content,
				TTL:            args.TTL,
				AllowOverwrite: args.AllowOverwrite,
			})
		},
		writeOpts("upsert_dns_record", true, true)).Register(s)

	RegisterDNSGeoWrites(s, svc)
	RegisterDNSPoolWrites(s, svc)
}

type listDNSGeoLocationsArgs struct {
	Kind   string `json:"kind,omitempty" jsonschema:"description=Optional filter: continent\\, country\\, region\\, or group"`
	Parent string `json:"parent,omitempty" jsonschema:"description=Optional parent code\\, e.g. US for US regions or EU for European countries"`
	Query  string `json:"query,omitempty" jsonschema:"description=Optional case-insensitive match on code or name"`
}

type dnsGeoRecordKeyArgs struct {
	ZoneID string `json:"zone_id" jsonschema:"required,description=DNS zone UUID"`
	Name   string `json:"name" jsonschema:"required,description=Record name (@\\, relative label\\, or hostname)"`
	Type   string `json:"type" jsonschema:"required,description=Record type: A\\, AAAA\\, CNAME\\, SRV\\, or NAPTR"`
}

type checkDNSGeoRecordArgs struct {
	ZoneID    string `json:"zone_id" jsonschema:"required,description=DNS zone UUID"`
	Name      string `json:"name" jsonschema:"required,description=Geo record name (@\\, relative label\\, or hostname)"`
	Type      string `json:"type" jsonschema:"required,description=Record type: A\\, AAAA\\, CNAME\\, SRV\\, or NAPTR"`
	Continent string `json:"continent,omitempty" jsonschema:"description=Resolver continent code: AF\\, AN\\, AS\\, EU\\, NA\\, OC\\, or SA"`
	Country   string `json:"country,omitempty" jsonschema:"description=Resolver ISO 3166-1 alpha-2 country code\\, e.g. DE"`
	Region    string `json:"region,omitempty" jsonschema:"description=Resolver region code\\, e.g. US-CA"`
}

type upsertDNSGeoRecordArgs struct {
	ZoneID         string            `json:"zone_id" jsonschema:"required,description=DNS zone UUID"`
	Name           string            `json:"name" jsonschema:"required,description=Record name (@\\, relative label\\, or hostname)"`
	Type           string            `json:"type" jsonschema:"required,description=Record type: A\\, AAAA\\, CNAME\\, SRV\\, or NAPTR"`
	DefaultTarget  string            `json:"default_target" jsonschema:"required,description=Answer for resolvers that match no continent\\, country\\, or region"`
	Continents     map[string]string `json:"continents,omitempty" jsonschema:"description=Continent code to target\\, e.g. {\"EU\": \"203.0.113.10\"}"`
	Countries      map[string]string `json:"countries,omitempty" jsonschema:"description=ISO 3166-1 alpha-2 country code to target\\, e.g. {\"DE\": \"203.0.113.20\"}"`
	Regions        map[string]string `json:"regions,omitempty" jsonschema:"description=Region or region-group code to target\\, e.g. {\"US-CA\": \"203.0.113.30\"}"`
	TTL            int64             `json:"ttl,omitempty" jsonschema:"description=TTL in seconds\\, 30 to 60 (default 60)"`
	AllowOverwrite bool              `json:"allow_overwrite,omitempty" jsonschema:"description=If true\\, replace an existing geo record with the same name+type; default false (create only)"`
}

func RegisterDNSGeo(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_dns_geo_locations", "List the continent, country, region, and region-group codes that GeoDNS records can target. Filter by kind, parent, or query; the full catalog has a few hundred entries.",
		func(ctx context.Context, args listDNSGeoLocationsArgs) ([]backend.DNSGeoLocation, error) {
			return svc.ListDNSGeoLocations(ctx, args.Kind, args.Parent, args.Query)
		},
		readOnlyOpts("list_dns_geo_locations")).Register(s)

	noderingsmcp.MustTool("list_dns_geo_records", "List GeoDNS records in a zone. Each one answers with a different target by resolver location: region, then region group, then country, then continent, then default_target.",
		func(ctx context.Context, args zoneIDArgs) ([]backend.DNSGeoRecord, error) {
			return svc.ListDNSGeoRecords(ctx, args.ZoneID)
		},
		readOnlyOpts("list_dns_geo_records")).Register(s)

	noderingsmcp.MustTool("check_dns_geo_record", "Show which target a GeoDNS record returns to a resolver in the given continent, country, or region, and which rule matched.",
		func(ctx context.Context, args checkDNSGeoRecordArgs) (*backend.DNSGeoCheckResult, error) {
			return svc.CheckDNSGeoRecord(ctx, backend.CheckDNSGeoRecordParams{
				ZoneID: args.ZoneID, Name: args.Name, Type: args.Type,
				Continent: args.Continent, Country: args.Country, Region: args.Region,
			})
		},
		readOnlyOpts("check_dns_geo_record")).Register(s)
}

func RegisterDNSGeoWrites(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("upsert_dns_geo_record", "Create a GeoDNS record that answers with different targets by resolver location. Set default_target plus any of continents, countries, and regions (codes from list_dns_geo_locations). Replaces an existing geo record with the same name+type only when allow_overwrite is true; the whole policy is replaced, so include every location you want to keep. Types: A, AAAA, CNAME, SRV, NAPTR. TTL 30-60 s.",
		func(ctx context.Context, args upsertDNSGeoRecordArgs) (*backend.DNSGeoRecord, error) {
			return svc.UpsertDNSGeoRecord(ctx, backend.UpsertDNSGeoRecordParams{
				ZoneID: args.ZoneID,
				Record: backend.DNSGeoRecord{
					Name:          args.Name,
					Type:          args.Type,
					TTL:           args.TTL,
					DefaultTarget: args.DefaultTarget,
					Continents:    args.Continents,
					Countries:     args.Countries,
					Regions:       args.Regions,
				},
				AllowOverwrite: args.AllowOverwrite,
			})
		},
		writeOpts("upsert_dns_geo_record", true, true)).Register(s)

	noderingsmcp.MustTool("delete_dns_geo_record", "Delete a GeoDNS record by name and type. The name stops resolving unless a plain record also exists.",
		func(ctx context.Context, args dnsGeoRecordKeyArgs) (*backend.WriteResult, error) {
			return svc.DeleteDNSGeoRecord(ctx, args.ZoneID, args.Name, args.Type)
		},
		writeOpts("delete_dns_geo_record", true, true)).Register(s)
}
