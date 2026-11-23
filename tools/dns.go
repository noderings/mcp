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
}

type createDNSRecordArgs struct {
	ZoneID         string `json:"zone_id" jsonschema:"required,description=DNS zone UUID"`
	Name           string `json:"name" jsonschema:"required,description=Record name (@, relative label, or hostname)"`
	Type           string `json:"type" jsonschema:"required,description=Record type: A, AAAA, CNAME, MX, or TXT"`
	Content        string `json:"content" jsonschema:"required,description=Record data matching the type"`
	TTL            int64  `json:"ttl,omitempty" jsonschema:"description=TTL in seconds"`
	AllowOverwrite bool   `json:"allow_overwrite,omitempty" jsonschema:"description=If true, upsert an existing name+type; default false (create only)"`
}

type createDNSZoneArgs struct {
	Name string `json:"name" jsonschema:"required,description=Apex domain to host, e.g. example.com"`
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
}
