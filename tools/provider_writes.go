package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"

	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type createNetworkArgs struct {
	Name             string   `json:"name,omitempty" jsonschema:"description=Network name\\, at most 255 characters"`
	Description      string   `json:"description,omitempty" jsonschema:"description=Network description\\, at most 500 characters"`
	DNSServers       []string `json:"dns_servers,omitempty" jsonschema:"description=DNS server IP addresses"`
	MacAddressPrefix string   `json:"mac_address_prefix,omitempty" jsonschema:"description=First three MAC octets\\, XX:XX:XX"`
}

type createPrefixArgs struct {
	NetworkID                string   `json:"network_id" jsonschema:"required,description=Network UUID from list_networks"`
	CIDR                     string   `json:"cidr" jsonschema:"required,description=Prefix in CIDR notation\\, for example 10.0.0.0/24"`
	Gateway                  string   `json:"gateway,omitempty" jsonschema:"description=Gateway address inside the CIDR"`
	ReservedIPs              []string `json:"reserved_ips,omitempty" jsonschema:"description=Addresses inside the CIDR to reserve"`
	AllocationStrategy       string   `json:"allocation_strategy,omitempty" jsonschema:"description=ALLOCATION_STRATEGY_SEQUENTIAL\\, ALLOCATION_STRATEGY_RANDOM\\, ALLOCATION_STRATEGY_FIRST_AVAILABLE\\, or ALLOCATION_STRATEGY_LAST_AVAILABLE"`
	Description              string   `json:"description,omitempty" jsonschema:"description=Prefix description\\, at most 500 characters"`
	VMAssignmentPrefixLength int32    `json:"vm_assignment_prefix_length,omitempty" jsonschema:"description=Required for IPv6. Assignment prefix length\\, for example 64"`
}

type reservedIPArgs struct {
	PrefixID  string `json:"prefix_id" jsonschema:"required,description=Prefix UUID from list_prefixes"`
	IPAddress string `json:"ip_address" jsonschema:"required,description=Address inside the prefix CIDR"`
}

type placementOverrideArgs struct {
	RegionID string `json:"region_id" jsonschema:"required,description=Region UUID from list_regions"`
	Strategy string `json:"strategy" jsonschema:"required,description=NODE_PLACEMENT_STRATEGY_FIRST_STABLE\\, NODE_PLACEMENT_STRATEGY_ROUND_ROBIN\\, NODE_PLACEMENT_STRATEGY_LEAST_ASSIGNED_VMS\\, or NODE_PLACEMENT_STRATEGY_RANDOM"`
}

type updatePlacementArgs struct {
	DefaultStrategy string                  `json:"default_strategy" jsonschema:"required,description=NODE_PLACEMENT_STRATEGY_FIRST_STABLE\\, NODE_PLACEMENT_STRATEGY_ROUND_ROBIN\\, NODE_PLACEMENT_STRATEGY_LEAST_ASSIGNED_VMS\\, or NODE_PLACEMENT_STRATEGY_RANDOM"`
	RegionOverrides []placementOverrideArgs `json:"region_overrides,omitempty" jsonschema:"description=Full replacement list. Omitting overrides clears them. Read get_node_placement_policy first."`
}

type createPlanArgs struct {
	PlanID   string   `json:"plan_id" jsonschema:"required,description=Template plan UUID from list_template_plans"`
	RegionID string   `json:"region_id" jsonschema:"required,description=Region UUID from list_regions"`
	NodeIDs  []string `json:"node_ids" jsonschema:"required,description=Node UUIDs from list_nodes. At least one\\, at most 32"`
	Currency string   `json:"currency" jsonschema:"required,description=ISO 4217 currency code. Must match the template currency from list_template_plans"`
}

type createVMTemplateArgs struct {
	Name                string `json:"name" jsonschema:"required,description=Template name\\, 3 to 255 characters"`
	Distro              string `json:"distro" jsonschema:"required,description=Distro enum name from list_distros\\, for example DISTRO_UBUNTU_24_04"`
	TemplateID          int32  `json:"template_id" jsonschema:"required,description=Hypervisor template id already present on the node. Proxmox ids start at 100"`
	NodeID              string `json:"node_id" jsonschema:"required,description=Node UUID from list_nodes"`
	CloudInitTemplateID string `json:"cloud_init_template_id" jsonschema:"required,description=UUID of a Cloud-Init template that already exists. This tool does not create Cloud-Init scripts"`
}

func RegisterProviderWrites(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("create_network", "Create an IPAM network. This does not allocate addresses.",
		func(ctx context.Context, args createNetworkArgs) (*backend.WriteResult, error) {
			return svc.CreateNetwork(ctx, backend.CreateNetworkParams{
				Name: args.Name, Description: args.Description, DNSServers: args.DNSServers, MacAddressPrefix: args.MacAddressPrefix,
			})
		},
		writeOpts("create_network", false, false)).Register(s)

	noderingsmcp.MustTool("create_prefix", "Create an IPAM prefix on an existing network. Gateway and reserved addresses must sit inside the CIDR.",
		func(ctx context.Context, args createPrefixArgs) (*backend.WriteResult, error) {
			return svc.CreatePrefix(ctx, backend.CreatePrefixParams{
				NetworkID: args.NetworkID, CIDR: args.CIDR, Gateway: args.Gateway, ReservedIPs: args.ReservedIPs,
				AllocationStrategy: args.AllocationStrategy, Description: args.Description,
				VMAssignmentPrefixLength: args.VMAssignmentPrefixLength,
			})
		},
		writeOpts("create_prefix", false, false)).Register(s)

	noderingsmcp.MustTool("add_reserved_ip", "Reserve one address inside an existing prefix.",
		func(ctx context.Context, args reservedIPArgs) (*backend.WriteResult, error) {
			return svc.AddReservedIP(ctx, args.PrefixID, args.IPAddress)
		},
		writeOpts("add_reserved_ip", false, false)).Register(s)

	noderingsmcp.MustTool("remove_reserved_ip", "Remove one reserved address from a prefix.",
		func(ctx context.Context, args reservedIPArgs) (*backend.WriteResult, error) {
			return svc.RemoveReservedIP(ctx, args.PrefixID, args.IPAddress)
		},
		writeOpts("remove_reserved_ip", true, true)).Register(s)

	noderingsmcp.MustTool("update_node_placement_policy", "Replace the node placement policy. Omitted region overrides are cleared. Read get_node_placement_policy first.",
		func(ctx context.Context, args updatePlacementArgs) (*backend.NodePlacementPolicy, error) {
			overrides := make([]backend.NodePlacementRegionOverride, 0, len(args.RegionOverrides))
			for _, o := range args.RegionOverrides {
				overrides = append(overrides, backend.NodePlacementRegionOverride{RegionID: o.RegionID, Strategy: o.Strategy})
			}
			return svc.UpdateNodePlacementPolicy(ctx, backend.UpdateNodePlacementPolicyParams{
				DefaultStrategy: args.DefaultStrategy, RegionOverrides: overrides,
			})
		},
		writeOpts("update_node_placement_policy", true, true)).Register(s)

	noderingsmcp.MustTool("create_vm_template", "Record a VM template that already exists on a node. template_id is the hypervisor template id, not a value to invent. cloud_init_template_id must already exist.",
		func(ctx context.Context, args createVMTemplateArgs) (*backend.WriteResult, error) {
			return svc.CreateVMTemplate(ctx, backend.CreateVMTemplateParams{
				Name: args.Name, Distro: args.Distro, TemplateID: args.TemplateID, NodeID: args.NodeID,
				CloudInitTemplateID: args.CloudInitTemplateID,
			})
		},
		writeOpts("create_vm_template", false, false)).Register(s)

	noderingsmcp.MustTool("create_plan", "Clone a template plan into one region on the given nodes. Prices, CPU limits, and credit policy stay on the template. Returns success only; call list_preflight_checks to find the new plan.",
		func(ctx context.Context, args createPlanArgs) (*backend.WriteResult, error) {
			return svc.CreatePlan(ctx, backend.CreatePlanParams{
				TemplatePlanID: args.PlanID, RegionID: args.RegionID, NodeIDs: args.NodeIDs, Currency: args.Currency,
			})
		},
		writeOpts("create_plan", false, false)).Register(s)
}
