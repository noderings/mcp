package backend

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"time"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/mcp/toolerr"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/emptypb"
)

const defaultListPageSize int32 = 100

// maxListPages bounds pagination (page * pageSize). Hitting the cap with more
// results is an error so membership checks do not silently miss row 101+.
const maxListPages int32 = 50

// buildAuthMetadata builds outbound gRPC metadata for a backend call.
// Exported for unit tests of the auth interceptor contract.
func buildAuthMetadata(token, orgID string) metadata.MD {
	md := metadata.Pairs("authorization", "Bearer "+token)
	if orgID != "" {
		md.Append("x-organization-id", orgID)
	}
	return md
}

// buildAuthMetadataWithActing adds first-party impersonation headers from an
// OAuth identity. Never copies the caller's Bearer token.
func buildAuthMetadataWithActing(token, pinnedOrg string, id auth.Identity) metadata.MD {
	orgID := pinnedOrg
	if id.Source == "oauth" && id.OrgID != "" {
		orgID = id.OrgID
	}
	md := buildAuthMetadata(token, orgID)
	if id.Source == "oauth" && id.UserID != "" && id.OrgID != "" {
		md.Append("x-acting-user-id", id.UserID)
	}
	return md
}

// grpcClient is a Client that dials Noderings over gRPC using generated stubs.
type grpcClient struct {
	conn    *grpc.ClientConn
	tokens  TokenGetter
	orgID   string
	timeout time.Duration

	orgs        protov1.OrganizationServiceClient
	vms         protov1.VirtualMachineServiceClient
	snapshots   protov1.SnapshotServiceClient
	backups     protov1.BackupServiceClient
	firewalls   protov1.FirewallServiceClient
	dnsZones    protov1.DnsZoneServiceClient
	dnsRecords  protov1.DnsRecordServiceClient
	tickets     protov1.TicketServiceClient
	plans       protov1.PlanServiceClient
	marketplace protov1.MarketplaceServiceClient
	nodes       protov1.NodeServiceClient
	platforms   protov1.PlatformServiceClient
	regions     protov1.RegionServiceClient
	sshKeys     protov1.SSHKeyServiceClient
	metadata    protov1.MetadataServiceClient

	agents        protov1.AgentServiceClient
	dashboard     protov1.ProviderDashboardServiceClient
	customers     protov1.ProviderCustomerServiceClient
	ipam          protov1.IPAMServiceClient
	vmTemplates   protov1.VMTemplateServiceClient
	preflight     protov1.PreflightServiceClient
	onboarding    protov1.ProviderOnboardingServiceClient
	nodePlacement protov1.NodePlacementServiceClient
	providerPlans protov1.ProviderPlanServiceClient

	domainSearch   protov1.DomainSearchServiceClient
	domainOrders   protov1.DomainOrderServiceClient
	domains        protov1.RegisteredDomainServiceClient
	domainContacts protov1.DomainContactServiceClient
}

// Dial connects to Noderings. gRPC is used when Address is set; otherwise HTTPURL
// selects the gateway fallback (Q10). Both use the same TokenSource (no caller passthrough).
func Dial(ctx context.Context, opts DialOptions) (Client, error) {
	if opts.TokenSource == nil {
		return nil, fmt.Errorf("backend token source is required")
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if opts.Address != "" {
		return dialGRPC(ctx, opts, timeout)
	}
	if opts.HTTPURL != "" {
		return dialHTTP(opts, timeout)
	}
	return nil, fmt.Errorf("backend grpc address or httpURL is required")
}

func dialGRPC(ctx context.Context, opts DialOptions, timeout time.Duration) (Client, error) {

	creds, err := transportCredentials(opts)
	if err != nil {
		return nil, err
	}

	c := &grpcClient{
		tokens:  opts.TokenSource,
		orgID:   opts.OrganizationID,
		timeout: timeout,
	}

	conn, err := grpc.NewClient(opts.Address,
		grpc.WithTransportCredentials(creds),
		grpc.WithUnaryInterceptor(c.unaryAuthInterceptor),
	)
	if err != nil {
		return nil, fmt.Errorf("dial grpc %s: %w", opts.Address, err)
	}
	c.conn = conn
	c.orgs = protov1.NewOrganizationServiceClient(conn)
	c.vms = protov1.NewVirtualMachineServiceClient(conn)
	c.snapshots = protov1.NewSnapshotServiceClient(conn)
	c.backups = protov1.NewBackupServiceClient(conn)
	c.firewalls = protov1.NewFirewallServiceClient(conn)
	c.dnsZones = protov1.NewDnsZoneServiceClient(conn)
	c.dnsRecords = protov1.NewDnsRecordServiceClient(conn)
	c.tickets = protov1.NewTicketServiceClient(conn)
	c.plans = protov1.NewPlanServiceClient(conn)
	c.marketplace = protov1.NewMarketplaceServiceClient(conn)
	c.nodes = protov1.NewNodeServiceClient(conn)
	c.platforms = protov1.NewPlatformServiceClient(conn)
	c.regions = protov1.NewRegionServiceClient(conn)
	c.sshKeys = protov1.NewSSHKeyServiceClient(conn)
	c.metadata = protov1.NewMetadataServiceClient(conn)
	c.agents = protov1.NewAgentServiceClient(conn)
	c.dashboard = protov1.NewProviderDashboardServiceClient(conn)
	c.customers = protov1.NewProviderCustomerServiceClient(conn)
	c.ipam = protov1.NewIPAMServiceClient(conn)
	c.vmTemplates = protov1.NewVMTemplateServiceClient(conn)
	c.preflight = protov1.NewPreflightServiceClient(conn)
	c.onboarding = protov1.NewProviderOnboardingServiceClient(conn)
	c.nodePlacement = protov1.NewNodePlacementServiceClient(conn)
	c.providerPlans = protov1.NewProviderPlanServiceClient(conn)
	c.domainSearch = protov1.NewDomainSearchServiceClient(conn)
	c.domainOrders = protov1.NewDomainOrderServiceClient(conn)
	c.domains = protov1.NewRegisteredDomainServiceClient(conn)
	c.domainContacts = protov1.NewDomainContactServiceClient(conn)

	_ = ctx
	return c, nil
}

func transportCredentials(opts DialOptions) (credentials.TransportCredentials, error) {
	tlsCfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: opts.TLSInsecure,
	}
	if opts.TLSServerName != "" {
		tlsCfg.ServerName = opts.TLSServerName
	}
	if opts.TLSCAFile != "" {
		pem, err := os.ReadFile(opts.TLSCAFile)
		if err != nil {
			return nil, fmt.Errorf("read tls ca file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("append tls ca certificates")
		}
		tlsCfg.RootCAs = pool
	}
	return credentials.NewTLS(tlsCfg), nil
}

func (c *grpcClient) unaryAuthInterceptor(
	ctx context.Context,
	method string,
	req, reply any,
	cc *grpc.ClientConn,
	invoker grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {
	token, err := c.tokens.Get()
	if err != nil {
		return toolerr.New(toolerr.CodeUnauthenticated, "failed to load backend token", "check TOKEN / TOKEN_FILE")
	}
	if token == "" {
		return toolerr.New(toolerr.CodeUnauthenticated, "backend token is empty", "check TOKEN / TOKEN_FILE")
	}

	// Tenant pin / oauth acting org only. Never copy a tool argument or
	// inbound Authorization into outbound metadata (H2 tenant hop / passthrough).
	id, err := auth.FromContext(ctx)
	if err != nil {
		id = auth.Identity{}
	}
	ctx = metadata.NewOutgoingContext(ctx, buildAuthMetadataWithActing(token, c.orgID, id))
	return invoker(ctx, method, req, reply, cc, opts...)
}

func (c *grpcClient) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, c.timeout)
}

func (c *grpcClient) Close() error {
	if c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// HealthCheck calls MetadataService.HealthCheck. Fail closed unless SERVING.
func (c *grpcClient) HealthCheck(ctx context.Context) error {
	if c.metadata == nil {
		return fmt.Errorf("backend unavailable")
	}
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.metadata.HealthCheck(ctx, &emptypb.Empty{})
	if err != nil {
		return fmt.Errorf("backend health check failed")
	}
	if resp.GetStatus() != protov1.ServingStatus_SERVING {
		return fmt.Errorf("backend not serving")
	}
	return nil
}

// GetIdentity derives identity for the process SA token, or the acting org
// when the request context carries an OAuth identity.
// GetUserRequest only has Id (no "me"); SA JWTs typically have no user.
// A pinned organization is loaded by GetOrganization. Unpinned SAs list
// organizations and fill identity only when exactly one org is visible.
func (c *grpcClient) GetIdentity(ctx context.Context) (*Identity, error) {
	if id, err := auth.FromContext(ctx); err == nil && id.Source == "oauth" && id.OrgID != "" {
		org, err := c.GetOrganization(ctx, id.OrgID)
		if err != nil {
			return nil, err
		}
		return &Identity{
			UserID:    id.UserID,
			IsService: false,
			OrgID:     org.ID,
			Name:      org.Name,
			OrgType:   org.Type,
		}, nil
	}
	if c.orgID != "" {
		org, err := c.GetOrganization(ctx, c.orgID)
		if err != nil {
			return nil, err
		}
		return &Identity{IsService: true, OrgID: org.ID, Name: org.Name, OrgType: org.Type}, nil
	}
	orgs, err := c.ListOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	return identityFromOrganizations("", orgs)
}

func (c *grpcClient) ListOrganizations(ctx context.Context) ([]OrganizationSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]OrganizationSummary, int32, error) {
		resp, err := c.orgs.ListOrganizations(ctx, &protov1.ListOrganizationsRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]OrganizationSummary, 0, len(resp.GetOrganizations()))
		for _, o := range resp.GetOrganizations() {
			out = append(out, mapOrganization(o))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) GetOrganization(ctx context.Context, id string) (*OrganizationSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	if c.orgID != "" && id != c.orgID {
		return nil, errNotFound("organization")
	}
	// Never copy a tool argument into x-organization-id. The interceptor sends
	// the process pin (or the token's default claim when unpinned).
	resp, err := c.orgs.GetOrganization(ctx, &protov1.GetOrganizationRequest{})
	if err != nil {
		return nil, err
	}
	org := resp.GetOrganization()
	if org == nil {
		return nil, errNotFound("organization")
	}
	if org.GetId() != "" && org.GetId() != id {
		return nil, errNotFound("organization")
	}
	summary := mapOrganization(org)
	return &summary, nil
}

func (c *grpcClient) ListVirtualMachines(ctx context.Context) ([]VMSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]VMSummary, int32, error) {
		resp, err := c.vms.ListVirtualMachines(ctx, &protov1.ListVirtualMachinesRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]VMSummary, 0, len(resp.GetVirtualMachines()))
		for _, vm := range resp.GetVirtualMachines() {
			out = append(out, mapVM(vm))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) GetVirtualMachine(ctx context.Context, id string) (*VMSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	vm, err := c.vms.GetVirtualMachine(ctx, &protov1.GetVirtualMachineRequest{Id: id})
	if err != nil {
		return nil, err
	}
	if vm == nil {
		return nil, errNotFound("virtual machine")
	}
	summary := mapVM(vm)
	return &summary, nil
}

func (c *grpcClient) CreateVirtualMachine(ctx context.Context, in CreateVirtualMachineParams) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	distroName, ok := CanonicalDistro(in.Distro)
	if !ok {
		return nil, errInvalid("distro is invalid", "use a Distro enum name such as DISTRO_UBUNTU_24_04")
	}
	resp, err := c.vms.CreateVirtualMachine(ctx, &protov1.CreateVirtualMachineRequest{
		Hostname:       in.Hostname,
		PlanId:         in.PlanID,
		RegionId:       in.RegionID,
		Distro:         protov1.Distro(protov1.Distro_value[distroName]),
		SshKeyIds:      in.SSHKeyIDs,
		IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess(), ID: resp.GetVirtualMachine().GetId()}, nil
}

func (c *grpcClient) UpdateVirtualMachinePower(ctx context.Context, id, action string) (*VMSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	req := &protov1.UpdateVMOperationStatusRequest{Id: id}
	var (
		vm  *protov1.VirtualMachine
		err error
	)
	canonical, ok := CanonicalPowerAction(action)
	if !ok {
		return nil, errInvalid("action is invalid", "use start, stop, or reboot")
	}
	switch canonical {
	case "start":
		vm, err = c.vms.StartVirtualMachine(ctx, req)
	case "stop":
		vm, err = c.vms.StopVirtualMachine(ctx, req)
	case "reboot":
		vm, err = c.vms.RestartVirtualMachine(ctx, req)
	default:
		return nil, errInvalid("action is invalid", "use start, stop, or reboot")
	}
	if err != nil {
		return nil, err
	}
	if vm == nil {
		return nil, errNotFound("virtual machine")
	}
	summary := mapVM(vm)
	return &summary, nil
}

func (c *grpcClient) DeleteVirtualMachine(ctx context.Context, id string) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.vms.DeleteVirtualMachine(ctx, &protov1.DeleteVirtualMachineRequest{Id: id})
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, errNotFound("virtual machine")
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *grpcClient) CreateSnapshot(ctx context.Context, vmID, description string) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.snapshots.CreateSnapshot(ctx, &protov1.CreateSnapshotRequest{
		VmId:        vmID,
		Description: description,
	})
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess(), ID: resp.GetSnapshot().GetId()}, nil
}

func (c *grpcClient) ListSnapshots(ctx context.Context, vmID string) ([]SnapshotSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]SnapshotSummary, int32, error) {
		resp, err := c.snapshots.ListSnapshots(ctx, &protov1.ListSnapshotsRequest{
			VmId:     vmID,
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]SnapshotSummary, 0, len(resp.GetSnapshots()))
		for _, s := range resp.GetSnapshots() {
			out = append(out, mapSnapshot(s))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) ListBackups(ctx context.Context, vmID string) ([]BackupSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]BackupSummary, int32, error) {
		resp, err := c.backups.ListBackups(ctx, &protov1.ListBackupsRequest{
			VmId:     vmID,
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]BackupSummary, 0, len(resp.GetBackups()))
		for _, b := range resp.GetBackups() {
			out = append(out, mapBackup(b))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) ListFirewallRuleSets(ctx context.Context) ([]FirewallRuleSetSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]FirewallRuleSetSummary, int32, error) {
		resp, err := c.firewalls.ListFirewallRuleSets(ctx, &protov1.ListFirewallRuleSetsRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]FirewallRuleSetSummary, 0, len(resp.GetRulesets()))
		for _, r := range resp.GetRulesets() {
			out = append(out, mapFirewall(r))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) GetFirewallRuleSet(ctx context.Context, id string) (*FirewallRuleSetSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	rs, err := c.firewalls.GetFirewallRuleSet(ctx, &protov1.GetFirewallRuleSetRequest{Id: id})
	if err != nil {
		return nil, err
	}
	if rs == nil {
		return nil, errNotFound("firewall rule set")
	}
	summary := mapFirewall(rs)
	return &summary, nil
}

func (c *grpcClient) ListDNSZones(ctx context.Context) ([]DNSZoneSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]DNSZoneSummary, int32, error) {
		resp, err := c.dnsZones.ListDnsZones(ctx, &protov1.ListDnsZonesRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]DNSZoneSummary, 0, len(resp.GetZones()))
		for _, z := range resp.GetZones() {
			out = append(out, mapDNSZone(z))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) GetDNSZone(ctx context.Context, id string) (*DNSZoneSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.dnsZones.GetDnsZone(ctx, &protov1.GetDnsZoneRequest{Id: id})
	if err != nil {
		return nil, err
	}
	z := resp.GetZone()
	if z == nil {
		return nil, errNotFound("dns zone")
	}
	summary := mapDNSZone(z)
	return &summary, nil
}

func (c *grpcClient) ListDNSRecords(ctx context.Context, zoneID string) ([]DNSRecordSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]DNSRecordSummary, int32, error) {
		resp, err := c.dnsRecords.ListDnsRecords(ctx, &protov1.ListDnsRecordsRequest{
			ZoneId:   zoneID,
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]DNSRecordSummary, 0, len(resp.GetRecords()))
		for _, r := range resp.GetRecords() {
			out = append(out, mapDNSRecord(r))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) CreateDNSZone(ctx context.Context, name string) (*DNSZoneSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.dnsZones.CreateDnsZone(ctx, &protov1.CreateDnsZoneRequest{Name: name})
	if err != nil {
		return nil, err
	}
	z := resp.GetZone()
	if z == nil {
		return nil, errNotFound("dns zone")
	}
	summary := mapDNSZone(z)
	return &summary, nil
}

func (c *grpcClient) CreateDNSRecord(ctx context.Context, in CreateDNSRecordParams) (*DNSRecordSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	rec, err := c.dnsRecords.UpsertDnsRecord(ctx, &protov1.UpsertDnsRecordRequest{
		ZoneId: in.ZoneID,
		Record: &protov1.DnsRecord{
			Name:  in.Name,
			Type:  in.Type,
			Ttl:   uint32(in.TTL),
			Rdata: []string{in.Content},
		},
	})
	if err != nil {
		return nil, err
	}
	summary := mapDNSRecord(rec)
	return &summary, nil
}

func (c *grpcClient) ListTickets(ctx context.Context) ([]TicketSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]TicketSummary, int32, error) {
		resp, err := c.tickets.ListTickets(ctx, &protov1.ListTicketsRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]TicketSummary, 0, len(resp.GetTickets()))
		for _, t := range resp.GetTickets() {
			out = append(out, mapTicket(t))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) GetTicket(ctx context.Context, id string) (*TicketSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.tickets.GetTicket(ctx, &protov1.GetTicketRequest{Id: id})
	if err != nil {
		return nil, err
	}
	t := resp.GetTicket()
	if t == nil {
		return nil, errNotFound("ticket")
	}
	summary := mapTicket(t)
	return &summary, nil
}

func (c *grpcClient) CreateTicket(ctx context.Context, title, message string) (*TicketSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.tickets.CreateTicket(ctx, &protov1.CreateTicketRequest{
		Ticket: &protov1.Ticket{Title: title, Message: message},
	})
	if err != nil {
		return nil, err
	}
	ticket := resp.GetTicket()
	if ticket == nil {
		return nil, errNotFound("ticket")
	}
	summary := mapTicket(ticket)
	return &summary, nil
}

func (c *grpcClient) ListPlans(ctx context.Context) ([]PlanSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]PlanSummary, int32, error) {
		resp, err := c.plans.ListPlans(ctx, &protov1.ListPlansRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]PlanSummary, 0, len(resp.GetPlans()))
		for _, p := range resp.GetPlans() {
			out = append(out, PlanSummary{ID: p.GetId(), Name: p.GetName()})
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) ListTemplatePlans(ctx context.Context) ([]TemplatePlanSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	templatesOnly := true
	return collectPaged(defaultListPageSize, func(page int32) ([]TemplatePlanSummary, int32, error) {
		resp, err := c.plans.ListPlans(ctx, &protov1.ListPlansRequest{
			Page: page, PageSize: defaultListPageSize, IsTemplate: &templatesOnly,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]TemplatePlanSummary, 0, len(resp.GetPlans()))
		for _, p := range resp.GetPlans() {
			if p == nil {
				continue
			}
			out = append(out, TemplatePlanSummary{ID: p.GetId(), Name: p.GetName(), Code: p.GetCode(), Currency: p.GetCurrency()})
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) CreatePlan(ctx context.Context, in CreatePlanParams) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	resp, err := c.providerPlans.CreatePlan(ctx, &protov1.CreatePlanRequest{
		PlanId: in.TemplatePlanID, Currency: in.Currency, RegionId: in.RegionID, NodeIds: in.NodeIDs,
	})
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *grpcClient) ListMarketplaceOfferings(ctx context.Context, query string) ([]MarketplaceOfferingSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]MarketplaceOfferingSummary, int32, error) {
		resp, err := c.marketplace.SearchMarketplace(ctx, &protov1.SearchMarketplaceRequest{
			Query:    query,
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]MarketplaceOfferingSummary, 0, len(resp.GetResults()))
		for _, r := range resp.GetResults() {
			out = append(out, mapMarketplaceResult(r))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) ListNodes(ctx context.Context) ([]NodeSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]NodeSummary, int32, error) {
		resp, err := c.nodes.ListNodes(ctx, &protov1.ListNodesRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]NodeSummary, 0, len(resp.GetNodes()))
		for _, n := range resp.GetNodes() {
			if node := n.GetNode(); node != nil {
				out = append(out, mapNode(node))
			}
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) GetNode(ctx context.Context, id string) (*NodeSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.nodes.GetNode(ctx, &protov1.GetNodeRequest{Id: id})
	if err != nil {
		return nil, err
	}
	node := resp.GetNode()
	if node == nil {
		return nil, errNotFound("node")
	}
	summary := mapNode(node)
	return &summary, nil
}

func (c *grpcClient) ListPlatforms(ctx context.Context) ([]PlatformSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]PlatformSummary, int32, error) {
		resp, err := c.platforms.ListPlatforms(ctx, &protov1.ListPlatformsRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]PlatformSummary, 0, len(resp.GetPlatforms()))
		for _, p := range resp.GetPlatforms() {
			out = append(out, mapPlatform(p))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *grpcClient) ListRegions(ctx context.Context) ([]RegionSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]RegionSummary, int32, error) {
		resp, err := c.regions.ListRegions(ctx, &protov1.ListRegionsRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		out := make([]RegionSummary, 0, len(resp.GetRegions()))
		for _, r := range resp.GetRegions() {
			out = append(out, mapRegion(r))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func mapOrganization(o *protov1.Organization) OrganizationSummary {
	if o == nil {
		return OrganizationSummary{}
	}
	return OrganizationSummary{
		ID:   o.GetId(),
		Name: o.GetName(),
		Type: orgTypeFromProto(o.GetType()),
	}
}

func mapVM(vm *protov1.VirtualMachine) VMSummary {
	if vm == nil {
		return VMSummary{}
	}
	return VMSummary{
		ID:     vm.GetId(),
		Name:   vm.GetHostname(),
		Status: vm.GetOperationStatus().String(),
		Region: vmRegion(vm),
		IPv4:   hostAddress(vm.GetIpv4()),
		IPv6:   hostAddress(vm.GetIpv6()),
		// Copy so the summary never aliases the proto slice; non-nil so the
		// JSON field is [] rather than null.
		Capabilities: append([]string{}, vm.GetCapabilities()...),
	}
}

func vmRegion(vm *protov1.VirtualMachine) string {
	region := strings.TrimSpace(vm.GetRegionCity())
	country := strings.TrimSpace(vm.GetRegionCountry())
	if region != "" && country != "" {
		return region + ", " + country
	}
	if region != "" {
		return region
	}
	return country
}

// hostAddress returns the canonical form of an address a client can connect to.
// Missing, malformed, loopback, link-local, and multicast values are dropped.
// Private and unique-local addresses are kept.
func hostAddress(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil || !addr.IsGlobalUnicast() {
		return ""
	}
	return addr.Unmap().WithZone("").String()
}

func mapSnapshot(s *protov1.Snapshot) SnapshotSummary {
	if s == nil {
		return SnapshotSummary{}
	}
	return SnapshotSummary{
		ID:    s.GetId(),
		Name:  s.GetName(),
		VMID:  s.GetVirtualMachineId(),
		State: s.GetSnapshotStatus().String(),
	}
}

func mapBackup(b *protov1.Backup) BackupSummary {
	if b == nil {
		return BackupSummary{}
	}
	return BackupSummary{
		ID:    b.GetId(),
		Name:  b.GetName(),
		VMID:  b.GetVirtualMachineId(),
		State: b.GetBackupStatus().String(),
	}
}

func mapFirewall(r *protov1.FirewallRuleSet) FirewallRuleSetSummary {
	if r == nil {
		return FirewallRuleSetSummary{}
	}
	desc := ""
	if r.GetRuleCount() > 0 || r.GetAttachedVmCount() > 0 {
		desc = fmt.Sprintf("%d rules, %d VMs attached", r.GetRuleCount(), r.GetAttachedVmCount())
	}
	return FirewallRuleSetSummary{
		ID:          r.GetId(),
		Name:        r.GetName(),
		Description: desc,
	}
}

func mapDNSZone(z *protov1.DnsZone) DNSZoneSummary {
	if z == nil {
		return DNSZoneSummary{}
	}
	return DNSZoneSummary{
		ID:          z.GetId(),
		Name:        z.GetName(),
		Status:      z.GetState().String(),
		Nameservers: z.GetAssignedNameservers(),
	}
}

func mapDNSRecord(r *protov1.DnsRecord) DNSRecordSummary {
	if r == nil {
		return DNSRecordSummary{}
	}
	return DNSRecordSummary{
		ID:      r.GetName(),
		Name:    r.GetName(),
		Type:    r.GetType(),
		Content: strings.Join(r.GetRdata(), " "),
		TTL:     int64(r.GetTtl()),
	}
}

func mapTicket(t *protov1.Ticket) TicketSummary {
	if t == nil {
		return TicketSummary{}
	}
	return TicketSummary{
		ID:       t.GetId(),
		Subject:  t.GetTitle(),
		Status:   t.GetTicketStatus().String(),
		Priority: t.GetPriority().String(),
	}
}

func mapNode(n *protov1.Node) NodeSummary {
	if n == nil {
		return NodeSummary{}
	}
	return NodeSummary{
		ID:     n.GetId(),
		Name:   n.GetName(),
		Status: n.GetServiceStatus().String(),
	}
}

func mapRegion(r *protov1.Region) RegionSummary {
	if r == nil {
		return RegionSummary{}
	}
	name := r.GetId()
	code := ""
	if cc := r.GetCityCountry(); cc != nil {
		city := strings.TrimSpace(cc.GetCityName())
		country := strings.TrimSpace(cc.GetCountryName())
		switch {
		case city != "" && country != "":
			name = city + ", " + country
		case city != "":
			name = city
		case country != "":
			name = country
		}
		code = country
	}
	return RegionSummary{
		ID:   r.GetId(),
		Name: name,
		Code: code,
	}
}

func (c *grpcClient) GetMarketplacePlan(ctx context.Context, planID string) (*MarketplacePlanSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.marketplace.GetMarketplacePlan(ctx, &protov1.GetMarketplacePlanRequest{PlanId: planID})
	if err != nil {
		return nil, err
	}
	out := mapMarketplacePlan(resp)
	return &out, nil
}

func (c *grpcClient) ListDistros(ctx context.Context) ([]DistroSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	resp, err := c.metadata.ListDistros(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	return mapDistros(resp.GetDistros()), nil
}

func (c *grpcClient) ListSSHKeys(ctx context.Context) ([]SSHKeySummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]SSHKeySummary, int32, error) {
		resp, err := c.sshKeys.ListSSHKeys(ctx, &protov1.ListSSHKeysRequest{
			Page:     page,
			PageSize: defaultListPageSize,
		})
		if err != nil {
			return nil, 0, err
		}
		return mapSSHKeys(resp.GetSshKeys()), resp.GetTotalCount(), nil
	})
}
