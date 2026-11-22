package tools

import (
	"context"

	"github.com/mark3labs/mcp-go/server"
	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/service"
)

type vmIDArgs struct {
	VMID string `json:"vm_id" jsonschema:"required,description=Virtual machine UUID"`
}

func RegisterVMs(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("list_virtual_machines", "List virtual machines. Each summary includes id, name, status, region, and ipv4/ipv6 when allocated.",
		func(ctx context.Context, _ emptyArgs) ([]backend.VMSummary, error) {
			return svc.ListVirtualMachines(ctx)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("get_virtual_machine", "Get a virtual machine by UUID, including ipv4 and ipv6 when allocated. Does not return a guest login user or SSH key material.",
		func(ctx context.Context, args idArgs) (*backend.VMSummary, error) {
			return svc.GetVirtualMachine(ctx, args.ID)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("list_snapshots", "List snapshots for a virtual machine.",
		func(ctx context.Context, args vmIDArgs) ([]backend.SnapshotSummary, error) {
			return svc.ListSnapshots(ctx, args.VMID)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("list_backups", "List backups for a virtual machine.",
		func(ctx context.Context, args vmIDArgs) ([]backend.BackupSummary, error) {
			return svc.ListBackups(ctx, args.VMID)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("list_ssh_keys", "List SSH keys of the organization (UUID, name, fingerprint). Use the id values as create_virtual_machine.ssh_key_ids.",
		func(ctx context.Context, _ emptyArgs) ([]backend.SSHKeySummary, error) {
			return svc.ListSSHKeys(ctx)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("list_firewall_rulesets", "List firewall rule sets.",
		func(ctx context.Context, _ emptyArgs) ([]backend.FirewallRuleSetSummary, error) {
			return svc.ListFirewallRuleSets(ctx)
		},
		readOnlyOpts()).Register(s)

	noderingsmcp.MustTool("get_firewall_ruleset", "Get a firewall rule set by UUID.",
		func(ctx context.Context, args idArgs) (*backend.FirewallRuleSetSummary, error) {
			return svc.GetFirewallRuleSet(ctx, args.ID)
		},
		readOnlyOpts()).Register(s)
}

type createVMArgs struct {
	Hostname  string   `json:"hostname" jsonschema:"required,description=Virtual machine hostname"`
	PlanID    string   `json:"plan_id" jsonschema:"required,description=Marketplace plan UUID from list_marketplace_offerings"`
	RegionID  string   `json:"region_id" jsonschema:"required,description=Region UUID from list_marketplace_offerings or get_marketplace_plan"`
	Distro    string   `json:"distro" jsonschema:"required,description=Distro enum name from list_distros, e.g. DISTRO_UBUNTU_24_04"`
	SSHKeyIDs []string `json:"ssh_key_ids" jsonschema:"required,description=SSH key UUIDs from list_ssh_keys; passwords are not accepted"`
}

type updateVMPowerArgs struct {
	ID     string `json:"id" jsonschema:"required,description=Virtual machine UUID"`
	Action string `json:"action" jsonschema:"required,description=Power action: start, stop, or reboot"`
}

type deleteVMArgs struct {
	ID string `json:"id" jsonschema:"required,description=Virtual machine UUID from list_virtual_machines or get_virtual_machine"`
}

type createSnapshotArgs struct {
	VMID        string `json:"vm_id" jsonschema:"required,description=Virtual machine UUID"`
	Description string `json:"description,omitempty" jsonschema:"description=Optional snapshot description"`
}

func RegisterVMWrites(s *server.MCPServer, svc *service.Service) {
	noderingsmcp.MustTool("create_virtual_machine", "Create a virtual machine using SSH keys (no passwords). State the price and billing period from the list_marketplace_offerings row and call this only after the user explicitly asked to buy that plan. A fixed-price plan charges the organization's saved default card. If the result status is requires_action, tell the user to open the URL and approve in their bank app, then call create_virtual_machine again with the same arguments. Do not poll or wait.",
		func(ctx context.Context, args createVMArgs) (*backend.CreateVirtualMachineResult, error) {
			return svc.CreateVirtualMachine(ctx, backend.CreateVirtualMachineParams{
				Hostname:  args.Hostname,
				PlanID:    args.PlanID,
				RegionID:  args.RegionID,
				Distro:    args.Distro,
				SSHKeyIDs: args.SSHKeyIDs,
			})
		},
		writeOpts(false, true)).Register(s)

	noderingsmcp.MustTool("update_virtual_machine_power", "Start, stop, or reboot a virtual machine.",
		func(ctx context.Context, args updateVMPowerArgs) (*backend.VMSummary, error) {
			return svc.UpdateVirtualMachinePower(ctx, args.ID, args.Action)
		},
		writeOpts(true, false)).Register(s)

	noderingsmcp.MustTool("delete_virtual_machine", "Permanently delete a virtual machine. Removes the VM, its snapshots, and its backups, and releases its addresses. If this was the last VM on its subscription, that subscription is cancelled immediately and a final hourly usage charge is recorded. Call only when the user explicitly asked to delete this VM.",
		func(ctx context.Context, args deleteVMArgs) (*backend.WriteResult, error) {
			return svc.DeleteVirtualMachine(ctx, args.ID)
		},
		writeOpts(true, true)).Register(s)

	noderingsmcp.MustTool("create_snapshot", "Create a snapshot of a virtual machine.",
		func(ctx context.Context, args createSnapshotArgs) (*backend.WriteResult, error) {
			return svc.CreateSnapshot(ctx, args.VMID, args.Description)
		},
		writeOpts(false, false)).Register(s)
}
