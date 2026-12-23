package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"

	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

// dnsPoolTiming is repeated in every tool that changes what a pool answers,
// so a model never promises an instant switch.
const dnsPoolTiming = " This is DNS steering, not a proxy: resolvers keep an answer until its TTL runs out, so the change reaches most visitors within one to two minutes and is never instant."

type listDNSPoolsArgs struct {
	ZoneID string `json:"zone_id,omitempty" jsonschema:"description=Optional DNS zone UUID to list only that zone's pools"`
}

type dnsPoolEndpointArgs struct {
	ID        string `json:"id,omitempty" jsonschema:"description=Endpoint UUID. Leave empty for a new endpoint; in update_dns_pool an endpoint without id keeps the id of the current endpoint with the same address"`
	Address   string `json:"address" jsonschema:"required,description=Public IPv4 address (A pool)\\, public IPv6 address (AAAA pool)\\, or full host name (CNAME pool). Each address once per pool"`
	Label     string `json:"label,omitempty" jsonschema:"description=Optional name for the endpoint\\, up to 64 characters"`
	Priority  int    `json:"priority,omitempty" jsonschema:"description=1 answers first (default); a higher number is a backup. Endpoints that share a priority answer together. 1 to 100"`
	MonitorID string `json:"monitor_id,omitempty" jsonschema:"description=UUID of the uptime monitor (ping\\, port\\, HTTP or game check) that decides this endpoint's health. Without one the endpoint always counts as healthy"`
	Drained   bool   `json:"drained,omitempty" jsonschema:"description=If true\\, the endpoint is taken out of the answer until it is undrained; default false"`
	Weight    int    `json:"weight,omitempty" jsonschema:"description=Share of answers in a weighted pool and inside a region of a geo pool\\, 1 to 1000 (default 1)"`
	Region    string `json:"region,omitempty" jsonschema:"description=Geo mode only. Continent this endpoint serves: AF\\, AN\\, AS\\, EU\\, NA\\, OC\\, or SA. Empty serves every continent without an endpoint of its own"`
}

type createDNSPoolArgs struct {
	ZoneID      string                `json:"zone_id" jsonschema:"required,description=DNS zone UUID"`
	Name        string                `json:"name" jsonschema:"required,description=Record name (@\\, relative label\\, or hostname)"`
	Type        string                `json:"type" jsonschema:"required,description=Record type: A\\, AAAA\\, or CNAME. A CNAME pool supports failover mode only"`
	Endpoints   []dnsPoolEndpointArgs `json:"endpoints" jsonschema:"required,description=At least one endpoint. The plan limits how many (plan.max_endpoints in list_dns_pools)"`
	Mode        string                `json:"mode,omitempty" jsonschema:"description=failover (default: the healthy endpoints with the best priority answer)\\, weighted (one healthy endpoint chosen by weight)\\, or geo (the healthy endpoints for the visitor's continent)"`
	TTL         int64                 `json:"ttl,omitempty" jsonschema:"description=Record TTL in seconds\\, 30 to 300. The plan sets the minimum (plan.min_ttl). Default 60 or the plan minimum\\, whichever is higher"`
	HoldSeconds int                   `json:"hold_seconds,omitempty" jsonschema:"description=How long an endpoint must be up again before it answers again\\, up to 86400 (default 300)"`
	AllDown     string                `json:"all_down,omitempty" jsonschema:"description=Answer when no endpoint is healthy: keep (default: the last answer)\\, all (every endpoint)\\, or fallback (the fallback address)"`
	Fallback    string                `json:"fallback,omitempty" jsonschema:"description=Address or host name to answer with when all_down is fallback; leave empty otherwise"`
	ChannelIDs  []string              `json:"channel_ids,omitempty" jsonschema:"description=Notification channel UUIDs for failover alerts. Without any\\, the organization's owners get an e-mail"`
}

type updateDNSPoolArgs struct {
	ID          string                 `json:"id" jsonschema:"required,description=Pool UUID"`
	Endpoints   *[]dnsPoolEndpointArgs `json:"endpoints,omitempty" jsonschema:"description=Full replacement endpoint list. An endpoint left out is removed. Omit to keep the endpoints as they are"`
	Mode        *string                `json:"mode,omitempty" jsonschema:"description=failover\\, weighted\\, or geo. Omit to keep"`
	TTL         *int64                 `json:"ttl,omitempty" jsonschema:"description=Record TTL in seconds\\, 30 to 300 (the plan sets the minimum). Omit to keep"`
	HoldSeconds *int                   `json:"hold_seconds,omitempty" jsonschema:"description=Seconds an endpoint must be up again before it answers again\\, 0 to 86400. Omit to keep"`
	Enabled     *bool                  `json:"enabled,omitempty" jsonschema:"description=false stops the pool from changing its record; true resumes. Omit to keep"`
	Locked      *bool                  `json:"locked,omitempty" jsonschema:"description=true keeps the record as it is now while health is still tracked; false unlocks. Omit to keep"`
	AllDown     *string                `json:"all_down,omitempty" jsonschema:"description=keep\\, all\\, or fallback. Omit to keep"`
	Fallback    *string                `json:"fallback,omitempty" jsonschema:"description=Address or host name used when all_down is fallback. Omit to keep"`
	ChannelIDs  *[]string              `json:"channel_ids,omitempty" jsonschema:"description=Full replacement list of notification channel UUIDs; an empty list clears them. Omit to keep"`
}

type steerDNSPoolArgs struct {
	ID       string `json:"id" jsonschema:"required,description=Pool UUID"`
	Action   string `json:"action" jsonschema:"required,description=drain (take the endpoint out of the answer)\\, undrain (put it back)\\, force (answer only with this endpoint\\, whatever its health)\\, or unforce (return to health-based answers)"`
	Endpoint string `json:"endpoint,omitempty" jsonschema:"description=Endpoint UUID or address from get_dns_pool. Required for drain\\, undrain and force; ignored for unforce"`
}

type deleteDNSPoolArgs struct {
	ID           string `json:"id" jsonschema:"required,description=Pool UUID"`
	DeleteRecord bool   `json:"delete_record,omitempty" jsonschema:"description=If true\\, also delete the DNS record\\, so the name stops resolving. Default false: the record stays as a normal record with the addresses it answers with now"`
}

func dnsPoolEndpoints(in []dnsPoolEndpointArgs) []backend.DNSPoolEndpointInput {
	out := make([]backend.DNSPoolEndpointInput, 0, len(in))
	for _, e := range in {
		out = append(out, backend.DNSPoolEndpointInput{
			ID: e.ID, Address: e.Address, Label: e.Label, Priority: e.Priority,
			MonitorID: e.MonitorID, Drained: e.Drained, Weight: e.Weight, Region: e.Region,
		})
	}
	return out
}

// RegisterDNSPools registers the read-only DNS Failover tools.
func RegisterDNSPools(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_dns_pools", "List DNS Failover pools. A pool owns one health-checked A, AAAA or CNAME record in a zone hosted on NodeRings DNS and answers with its healthy endpoints. Returns each pool's status, what its record answers with now (published), its endpoints, and the plan limits. DNS Failover is in early access: available is false, with a note, when the organization does not have it yet.",
		func(ctx context.Context, args listDNSPoolsArgs) (*backend.DNSPoolList, error) {
			return svc.ListDNSPools(ctx, args.ZoneID)
		},
		readOnlyOpts("list_dns_pools")).Register(s)

	noderingsmcp.MustTool("get_dns_pool", "Get a DNS Failover pool by UUID with its history: settings, each endpoint's health (healthy, serving, drained, monitor state), what the record answers with now (published), and the latest events (created, failover, recovery, manual, all_down, repair, frozen, unfrozen), newest first. Status is healthy, failover, all_down, forced, locked, frozen, disabled, or pending.",
		func(ctx context.Context, args idArgs) (*backend.DNSPoolDetail, error) {
			return svc.GetDNSPool(ctx, args.ID)
		},
		readOnlyOpts("get_dns_pool")).Register(s)
}

// RegisterDNSPoolWrites registers the mutating DNS Failover tools.
func RegisterDNSPoolWrites(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("create_dns_pool", "Create a DNS Failover pool: a health-checked A, AAAA or CNAME record that answers with its healthy endpoints. The pool takes over the record with this name and type in the zone, so do not also manage it with upsert_dns_record. Give each endpoint the UUID of an uptime monitor to decide its health; an endpoint without a monitor always counts as healthy. Fails with already_exists if the record already has a pool, and when the name has a GeoDNS record or the plan's pool limit is reached. Needs DNS Failover (early access) to be open to the organization."+dnsPoolTiming,
		func(ctx context.Context, args createDNSPoolArgs) (*backend.DNSPoolDetail, error) {
			return svc.CreateDNSPool(ctx, backend.CreateDNSPoolParams{
				ZoneID: args.ZoneID, Name: args.Name, Type: args.Type,
				DNSPoolSettings: backend.DNSPoolSettings{
					TTL: args.TTL, HoldSeconds: args.HoldSeconds, Endpoints: dnsPoolEndpoints(args.Endpoints),
					ChannelIDs: args.ChannelIDs, Mode: args.Mode, AllDown: args.AllDown, Fallback: args.Fallback,
				},
			})
		},
		writeOpts("create_dns_pool", true, false)).Register(s)

	noderingsmcp.MustTool("update_dns_pool", "Change a DNS Failover pool. Only the fields you send change; everything else stays as it is. endpoints, when sent, replaces the whole list: include every endpoint you want to keep (read get_dns_pool first). The record name and type cannot be changed. To drain or force a single endpoint, use update_dns_pool_steering."+dnsPoolTiming,
		func(ctx context.Context, args updateDNSPoolArgs) (*backend.DNSPoolDetail, error) {
			patch := service.DNSPoolPatch{
				ID: args.ID, TTL: args.TTL, HoldSeconds: args.HoldSeconds, Enabled: args.Enabled, Locked: args.Locked,
				Mode: args.Mode, AllDown: args.AllDown, Fallback: args.Fallback, ChannelIDs: args.ChannelIDs,
			}
			if args.Endpoints != nil {
				eps := dnsPoolEndpoints(*args.Endpoints)
				patch.Endpoints = &eps
			}
			return svc.UpdateDNSPool(ctx, patch)
		},
		writeOpts("update_dns_pool", true, true)).Register(s)

	noderingsmcp.MustTool("update_dns_pool_steering", "Manually steer a DNS Failover pool. drain takes one endpoint out of the answer (for maintenance) and undrain puts it back; force answers only with one endpoint whatever its health, and unforce returns to health-based answers. Nothing else about the pool changes. Returns the pool with what its record answers with now."+dnsPoolTiming,
		func(ctx context.Context, args steerDNSPoolArgs) (*backend.DNSPoolDetail, error) {
			return svc.SteerDNSPool(ctx, args.ID, args.Action, args.Endpoint)
		},
		writeOpts("update_dns_pool_steering", true, true)).Register(s)

	noderingsmcp.MustTool("delete_dns_pool", "Delete a DNS Failover pool. Health checks stop steering the name. By default the DNS record stays as a normal record with the addresses it answers with now; set delete_record true to remove the record as well, after which the name stops resolving.",
		func(ctx context.Context, args deleteDNSPoolArgs) (*backend.WriteResult, error) {
			return svc.DeleteDNSPool(ctx, args.ID, args.DeleteRecord)
		},
		writeOpts("delete_dns_pool", true, true)).Register(s)
}
