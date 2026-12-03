package backend

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"github.com/noderings/mcp/internal/mcp/toolerr"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Paths match backend proto google.api.http annotations (same source as proto.swagger.json).
const (
	pathOrganizations     = "/v1/organizations"
	pathOrganization      = "/v1/organization"
	pathVMs               = "/v1/virtual-machines"
	pathVM                = "/v1/virtual-machines/%s"
	pathVMStart           = "/v1/virtual-machines/%s:start"
	pathVMStop            = "/v1/virtual-machines/%s:stop"
	pathVMRestart         = "/v1/virtual-machines/%s:restart"
	pathSnapshots         = "/v1/virtual-machines/%s/snapshots"
	pathBackups           = "/v1/virtual-machines/%s/backups"
	pathFirewallRuleSets  = "/v1/firewall/rulesets"
	pathFirewallRuleSet   = "/v1/firewall/rulesets/%s"
	pathDNSZones          = "/v1/dns/zones"
	pathDNSZone           = "/v1/dns/zones/%s"
	pathDNSRecords        = "/v1/dns/zones/%s/records"
	pathTickets           = "/v1/tickets"
	pathTicket            = "/v1/tickets/%s"
	pathPlans             = "/v1/plans"
	pathMarketplaceSearch = "/v1/marketplace/search"
	pathNodes             = "/v1/nodes"
	pathNode              = "/v1/node/%s"
	pathPlatforms         = "/v1/platforms"
	pathPlatform          = "/v1/platform/%s"
	pathRegions           = "/v1/regions"
	pathRegion            = "/v1/regions/%s"
	pathAgents            = "/v1/agents"
	pathAgent             = "/v1/agents/%s"
	pathDashboardSummary  = "/v1/provider/dashboard/summary"
	pathDashboardVMs      = "/v1/provider/dashboard/virtual-machines"
	pathProviderCustomers = "/v1/provider/customers"
	pathProviderCustomer  = "/v1/provider/customers/%s"
	pathIPAMNetworks      = "/v1/ipam/networks"
	pathIPAMPrefixes      = "/v1/ipam/prefixes"
	pathIPAMPrefix        = "/v1/ipam/prefixes/%s"
	pathIPAMPrefixUtil    = "/v1/ipam/prefixes/%s/utilization"
	pathIPAMReservedIP    = "/v1/ipam/prefixes/%s/reserved-ips"
	pathIPAMReservedIPDel = "/v1/ipam/prefixes/%s/reserved-ips/%s"
	pathVMTemplates       = "/v1/vmtemplates"
	pathVMTemplate        = "/v1/vmtemplate"
	pathPreflightChecks   = "/v1/provider/preflight-checks"
	pathOnboardingCheck   = "/v1/provider/onboarding/checklist"
	pathNodePlacement     = "/v1/node-placement-policy"
	pathDistros           = "/v1/distros"
	pathSSHKeys           = "/v1/ssh-keys"
	pathMarketplacePlan   = "/v1/marketplace/plans/%s"
	pathHealthz           = "/v1/healthz"
)

var _ Client = (*httpClient)(nil)

type httpClient struct {
	base    string
	http    *http.Client
	tokens  TokenGetter
	orgID   string
	timeout time.Duration
}

func dialHTTP(opts DialOptions, timeout time.Duration) (Client, error) {
	base, err := parseGatewayURL(opts.HTTPURL)
	if err != nil {
		return nil, err
	}
	transport, err := httpTransport(opts)
	if err != nil {
		return nil, err
	}
	return &httpClient{
		base:    base,
		http:    &http.Client{Timeout: timeout, Transport: transport},
		tokens:  opts.TokenSource,
		orgID:   opts.OrganizationID,
		timeout: timeout,
	}, nil
}

func parseGatewayURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("backend httpURL must be an http(s) URL")
	}
	if u.User != nil {
		return "", fmt.Errorf("backend httpURL must not contain userinfo")
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func httpTransport(opts DialOptions) (*http.Transport, error) {
	t := http.DefaultTransport.(*http.Transport).Clone()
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
	t.TLSClientConfig = tlsCfg
	return t, nil
}

func (c *httpClient) Close() error { return nil }

func (c *httpClient) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, c.timeout)
}

func (c *httpClient) do(ctx context.Context, method, path string, in proto.Message, out proto.Message) error {
	token, err := c.tokens.Get()
	if err != nil {
		return toolerr.New(toolerr.CodeUnauthenticated, "failed to load backend token", "check TOKEN / TOKEN_FILE")
	}
	if token == "" {
		return toolerr.New(toolerr.CodeUnauthenticated, "backend token is empty", "check TOKEN / TOKEN_FILE")
	}

	var body io.Reader
	if in != nil && method != http.MethodGet {
		b, err := protojson.Marshal(in)
		if err != nil {
			return status.Error(codes.Internal, "encode request")
		}
		body = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return status.Error(codes.Internal, "build request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.orgID != "" {
		req.Header.Set("x-organization-id", c.orgID)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return status.Error(codes.Unavailable, "backend request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return status.Error(codes.Unavailable, "backend request failed")
	}
	if err := mapHTTPError(resp.StatusCode, raw); err != nil {
		return err
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := protojson.Unmarshal(raw, out); err != nil {
		return status.Error(codes.Internal, "decode response")
	}
	return nil
}

func mapHTTPStatus(code int) error {
	switch {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusUnauthorized:
		return status.Error(codes.Unauthenticated, "authentication required")
	case code == http.StatusForbidden:
		return status.Error(codes.PermissionDenied, "permission denied")
	case code == http.StatusNotFound:
		return status.Error(codes.NotFound, "not found")
	case code == http.StatusBadRequest:
		return status.Error(codes.InvalidArgument, "invalid argument")
	default:
		return status.Error(codes.Unavailable, "backend request failed")
	}
}

// mapHTTPError prefers the grpc-gateway body. HTTP 400 is both InvalidArgument
// and FailedPrecondition, so the status code alone mislabels credit and other
// precondition failures as invalid argument.
func mapHTTPError(httpStatus int, body []byte) error {
	if httpStatus >= 200 && httpStatus < 300 {
		return nil
	}
	if code, msg, ok := parseGatewayStatus(body); ok {
		st := status.New(code, msg)
		if info := parseGatewayErrorInfo(body); info != nil {
			if withInfo, err := st.WithDetails(info); err == nil {
				st = withInfo
			}
		}
		return st.Err()
	}
	return mapHTTPStatus(httpStatus)
}

// parseGatewayErrorInfo returns the first google.rpc.ErrorInfo in a
// grpc-gateway error body, so HTTP callers see the same stable reasons
// (for example REAUTH_REQUIRED) as gRPC callers.
func parseGatewayErrorInfo(body []byte) *errdetails.ErrorInfo {
	var payload struct {
		Details []struct {
			Type     string            `json:"@type"`
			Reason   string            `json:"reason"`
			Domain   string            `json:"domain"`
			Metadata map[string]string `json:"metadata"`
		} `json:"details"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), &payload); err != nil {
		return nil
	}
	for _, d := range payload.Details {
		if strings.HasSuffix(d.Type, "google.rpc.ErrorInfo") && d.Reason != "" {
			return &errdetails.ErrorInfo{Reason: d.Reason, Domain: d.Domain, Metadata: d.Metadata}
		}
	}
	return nil
}

func parseGatewayStatus(body []byte) (codes.Code, string, bool) {
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' {
		return 0, "", false
	}
	var payload struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return 0, "", false
	}
	code, ok := parseGatewayCode(payload.Code)
	if !ok {
		return 0, "", false
	}
	return code, strings.TrimSpace(payload.Message), true
}

func parseGatewayCode(raw json.RawMessage) (codes.Code, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		c := codes.Code(n)
		if c > codes.OK && c <= codes.Unauthenticated {
			return c, true
		}
		return 0, false
	}
	var name string
	if err := json.Unmarshal(raw, &name); err != nil {
		return 0, false
	}
	c, ok := gatewayCodeNames[strings.ToUpper(strings.TrimSpace(name))]
	return c, ok
}

var gatewayCodeNames = map[string]codes.Code{
	"CANCELLED":           codes.Canceled,
	"UNKNOWN":             codes.Unknown,
	"INVALID_ARGUMENT":    codes.InvalidArgument,
	"DEADLINE_EXCEEDED":   codes.DeadlineExceeded,
	"NOT_FOUND":           codes.NotFound,
	"ALREADY_EXISTS":      codes.AlreadyExists,
	"PERMISSION_DENIED":   codes.PermissionDenied,
	"RESOURCE_EXHAUSTED":  codes.ResourceExhausted,
	"FAILED_PRECONDITION": codes.FailedPrecondition,
	"ABORTED":             codes.Aborted,
	"OUT_OF_RANGE":        codes.OutOfRange,
	"UNIMPLEMENTED":       codes.Unimplemented,
	"INTERNAL":            codes.Internal,
	"UNAVAILABLE":         codes.Unavailable,
	"DATA_LOSS":           codes.DataLoss,
	"UNAUTHENTICATED":     codes.Unauthenticated,
}

func pageQueryAt(path string, page int32) string {
	return path + "?pageSize=" + fmt.Sprint(defaultListPageSize) + "&page=" + fmt.Sprint(page)
}

func (c *httpClient) GetIdentity(ctx context.Context) (*Identity, error) {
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

func (c *httpClient) ListOrganizations(ctx context.Context) ([]OrganizationSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]OrganizationSummary, int32, error) {
		var resp protov1.ListOrganizationsResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathOrganizations, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]OrganizationSummary, 0, len(resp.GetOrganizations()))
		for _, o := range resp.GetOrganizations() {
			out = append(out, mapOrganization(o))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) GetOrganization(ctx context.Context, id string) (*OrganizationSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	if c.orgID != "" && id != c.orgID {
		return nil, errNotFound("organization")
	}
	var resp protov1.GetOrganizationResponse
	if err := c.do(ctx, http.MethodGet, pathOrganization, nil, &resp); err != nil {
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

func (c *httpClient) ListVirtualMachines(ctx context.Context) ([]VMSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]VMSummary, int32, error) {
		var resp protov1.ListVirtualMachinesResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathVMs, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]VMSummary, 0, len(resp.GetVirtualMachines()))
		for _, vm := range resp.GetVirtualMachines() {
			out = append(out, mapVM(vm))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) GetVirtualMachine(ctx context.Context, id string) (*VMSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var vm protov1.VirtualMachine
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathVM, url.PathEscape(id)), nil, &vm); err != nil {
		return nil, err
	}
	summary := mapVM(&vm)
	return &summary, nil
}

func (c *httpClient) CreateVirtualMachine(ctx context.Context, in CreateVirtualMachineParams) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	distroName, ok := CanonicalDistro(in.Distro)
	if !ok {
		return nil, errInvalid("distro is invalid", "use a Distro enum name such as DISTRO_UBUNTU_24_04")
	}
	var resp protov1.CreateVirtualMachineResponse
	err := c.do(ctx, http.MethodPost, pathVMs, &protov1.CreateVirtualMachineRequest{
		Hostname:       in.Hostname,
		PlanId:         in.PlanID,
		RegionId:       in.RegionID,
		Distro:         protov1.Distro(protov1.Distro_value[distroName]),
		SshKeyIds:      in.SSHKeyIDs,
		IdempotencyKey: in.IdempotencyKey,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess(), ID: resp.GetVirtualMachine().GetId()}, nil
}

func (c *httpClient) UpdateVirtualMachinePower(ctx context.Context, id, action string) (*VMSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	canonical, ok := CanonicalPowerAction(action)
	if !ok {
		return nil, errInvalid("action is invalid", "use start, stop, or reboot")
	}
	path := ""
	switch canonical {
	case "start":
		path = fmt.Sprintf(pathVMStart, url.PathEscape(id))
	case "stop":
		path = fmt.Sprintf(pathVMStop, url.PathEscape(id))
	case "reboot":
		path = fmt.Sprintf(pathVMRestart, url.PathEscape(id))
	default:
		return nil, errInvalid("action is invalid", "use start, stop, or reboot")
	}
	var vm protov1.VirtualMachine
	if err := c.do(ctx, http.MethodPost, path, &protov1.UpdateVMOperationStatusRequest{Id: id}, &vm); err != nil {
		return nil, err
	}
	summary := mapVM(&vm)
	return &summary, nil
}

func (c *httpClient) DeleteVirtualMachine(ctx context.Context, id string) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.SuccessResponse
	// The gateway reads the id from the path and discards a body.
	err := c.do(ctx, http.MethodDelete, fmt.Sprintf(pathVM, url.PathEscape(id)), nil, &resp)
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *httpClient) CreateSnapshot(ctx context.Context, vmID, description string) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.CreateSnapshotResponse
	err := c.do(ctx, http.MethodPost, fmt.Sprintf(pathSnapshots, url.PathEscape(vmID)), &protov1.CreateSnapshotRequest{
		VmId:        vmID,
		Description: description,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess(), ID: resp.GetSnapshot().GetId()}, nil
}

func (c *httpClient) ListSnapshots(ctx context.Context, vmID string) ([]SnapshotSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]SnapshotSummary, int32, error) {
		var resp protov1.ListSnapshotsResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(fmt.Sprintf(pathSnapshots, url.PathEscape(vmID)), page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]SnapshotSummary, 0, len(resp.GetSnapshots()))
		for _, s := range resp.GetSnapshots() {
			out = append(out, mapSnapshot(s))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) ListBackups(ctx context.Context, vmID string) ([]BackupSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]BackupSummary, int32, error) {
		var resp protov1.ListBackupsResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(fmt.Sprintf(pathBackups, url.PathEscape(vmID)), page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]BackupSummary, 0, len(resp.GetBackups()))
		for _, b := range resp.GetBackups() {
			out = append(out, mapBackup(b))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) ListFirewallRuleSets(ctx context.Context) ([]FirewallRuleSetSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]FirewallRuleSetSummary, int32, error) {
		var resp protov1.ListFirewallRuleSetsResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathFirewallRuleSets, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]FirewallRuleSetSummary, 0, len(resp.GetRulesets()))
		for _, r := range resp.GetRulesets() {
			out = append(out, mapFirewall(r))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) GetFirewallRuleSet(ctx context.Context, id string) (*FirewallRuleSetSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var rs protov1.FirewallRuleSet
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathFirewallRuleSet, url.PathEscape(id)), nil, &rs); err != nil {
		return nil, err
	}
	summary := mapFirewall(&rs)
	return &summary, nil
}

func (c *httpClient) ListDNSZones(ctx context.Context) ([]DNSZoneSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]DNSZoneSummary, int32, error) {
		var resp protov1.ListDnsZonesResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathDNSZones, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]DNSZoneSummary, 0, len(resp.GetZones()))
		for _, z := range resp.GetZones() {
			out = append(out, mapDNSZone(z))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) GetDNSZone(ctx context.Context, id string) (*DNSZoneSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetDnsZoneResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathDNSZone, url.PathEscape(id)), nil, &resp); err != nil {
		return nil, err
	}
	z := resp.GetZone()
	if z == nil {
		return nil, errNotFound("dns zone")
	}
	summary := mapDNSZone(z)
	return &summary, nil
}

func (c *httpClient) ListDNSRecords(ctx context.Context, zoneID string) ([]DNSRecordSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]DNSRecordSummary, int32, error) {
		var resp protov1.ListDnsRecordsResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(fmt.Sprintf(pathDNSRecords, url.PathEscape(zoneID)), page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]DNSRecordSummary, 0, len(resp.GetRecords()))
		for _, r := range resp.GetRecords() {
			out = append(out, mapDNSRecord(r))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) CreateDNSZone(ctx context.Context, name string) (*DNSZoneSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.CreateDnsZoneResponse
	if err := c.do(ctx, http.MethodPost, pathDNSZones, &protov1.CreateDnsZoneRequest{Name: name}, &resp); err != nil {
		return nil, err
	}
	z := resp.GetZone()
	if z == nil {
		return nil, errNotFound("dns zone")
	}
	summary := mapDNSZone(z)
	return &summary, nil
}

func (c *httpClient) CreateDNSRecord(ctx context.Context, in CreateDNSRecordParams) (*DNSRecordSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var rec protov1.DnsRecord
	err := c.do(ctx, http.MethodPut, fmt.Sprintf(pathDNSRecords, url.PathEscape(in.ZoneID)), &protov1.UpsertDnsRecordRequest{
		ZoneId: in.ZoneID,
		Record: &protov1.DnsRecord{
			Name:  in.Name,
			Type:  in.Type,
			Ttl:   uint32(in.TTL),
			Rdata: []string{in.Content},
		},
	}, &rec)
	if err != nil {
		return nil, err
	}
	summary := mapDNSRecord(&rec)
	return &summary, nil
}

func (c *httpClient) ListTickets(ctx context.Context) ([]TicketSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]TicketSummary, int32, error) {
		var resp protov1.ListTicketsResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathTickets, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]TicketSummary, 0, len(resp.GetTickets()))
		for _, t := range resp.GetTickets() {
			out = append(out, mapTicket(t))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) GetTicket(ctx context.Context, id string) (*TicketSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetTicketResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathTicket, url.PathEscape(id)), nil, &resp); err != nil {
		return nil, err
	}
	t := resp.GetTicket()
	if t == nil {
		return nil, errNotFound("ticket")
	}
	summary := mapTicket(t)
	return &summary, nil
}

func (c *httpClient) CreateTicket(ctx context.Context, title, message string) (*TicketSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.CreateTicketResponse
	err := c.do(ctx, http.MethodPost, pathTickets, &protov1.CreateTicketRequest{
		Ticket: &protov1.Ticket{Title: title, Message: message},
	}, &resp)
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

func (c *httpClient) ListPlans(ctx context.Context) ([]PlanSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]PlanSummary, int32, error) {
		var resp protov1.ListPlansResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathPlans, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]PlanSummary, 0, len(resp.GetPlans()))
		for _, p := range resp.GetPlans() {
			out = append(out, PlanSummary{ID: p.GetId(), Name: p.GetName()})
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) ListTemplatePlans(ctx context.Context) ([]TemplatePlanSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]TemplatePlanSummary, int32, error) {
		q := url.Values{}
		q.Set("page", fmt.Sprint(page))
		q.Set("pageSize", fmt.Sprint(defaultListPageSize))
		q.Set("isTemplate", "true")
		var resp protov1.ListPlansResponse
		if err := c.do(ctx, http.MethodGet, pathPlans+"?"+q.Encode(), nil, &resp); err != nil {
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

func (c *httpClient) CreatePlan(ctx context.Context, in CreatePlanParams) (*WriteResult, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	req := &protov1.CreatePlanRequest{
		PlanId: in.TemplatePlanID, Currency: in.Currency, RegionId: in.RegionID, NodeIds: in.NodeIDs,
	}
	var resp protov1.SuccessResponse
	if err := c.do(ctx, http.MethodPost, pathPlans, req, &resp); err != nil {
		return nil, err
	}
	return &WriteResult{Success: resp.GetSuccess()}, nil
}

func (c *httpClient) ListMarketplaceOfferings(ctx context.Context, query string) ([]MarketplaceOfferingSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]MarketplaceOfferingSummary, int32, error) {
		var resp protov1.SearchMarketplaceResponse
		err := c.do(ctx, http.MethodPost, pathMarketplaceSearch, &protov1.SearchMarketplaceRequest{
			Query:    query,
			Page:     page,
			PageSize: defaultListPageSize,
		}, &resp)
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

func (c *httpClient) ListNodes(ctx context.Context) ([]NodeSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]NodeSummary, int32, error) {
		var resp protov1.ListNodesResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathNodes, page), nil, &resp); err != nil {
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

func (c *httpClient) GetNode(ctx context.Context, id string) (*NodeSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.GetNodeResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathNode, url.PathEscape(id)), nil, &resp); err != nil {
		return nil, err
	}
	node := resp.GetNode()
	if node == nil {
		return nil, errNotFound("node")
	}
	summary := mapNode(node)
	return &summary, nil
}

func (c *httpClient) ListPlatforms(ctx context.Context) ([]PlatformSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]PlatformSummary, int32, error) {
		var resp protov1.ListPlatformsResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathPlatforms, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]PlatformSummary, 0, len(resp.GetPlatforms()))
		for _, p := range resp.GetPlatforms() {
			out = append(out, mapPlatform(p))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) ListRegions(ctx context.Context) ([]RegionSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	return collectPaged(defaultListPageSize, func(page int32) ([]RegionSummary, int32, error) {
		var resp protov1.ListRegionsResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathRegions, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		out := make([]RegionSummary, 0, len(resp.GetRegions()))
		for _, r := range resp.GetRegions() {
			out = append(out, mapRegion(r))
		}
		return out, resp.GetTotalCount(), nil
	})
}

func (c *httpClient) HealthCheck(ctx context.Context) error {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	var resp protov1.HealthCheckResponse
	if err := c.do(ctx, http.MethodGet, pathHealthz, (*emptypb.Empty)(nil), &resp); err != nil {
		return fmt.Errorf("backend health check failed")
	}
	if resp.GetStatus() != protov1.ServingStatus_SERVING {
		return fmt.Errorf("backend not serving")
	}
	return nil
}

func (c *httpClient) GetMarketplacePlan(ctx context.Context, planID string) (*MarketplacePlanSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	var resp protov1.GetMarketplacePlanResponse
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf(pathMarketplacePlan, url.PathEscape(planID)), nil, &resp); err != nil {
		return nil, err
	}
	out := mapMarketplacePlan(&resp)
	return &out, nil
}

func (c *httpClient) ListDistros(ctx context.Context) ([]DistroSummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	var resp protov1.ListDistrosResponse
	if err := c.do(ctx, http.MethodGet, pathDistros, nil, &resp); err != nil {
		return nil, err
	}
	return mapDistros(resp.GetDistros()), nil
}

func (c *httpClient) ListSSHKeys(ctx context.Context) ([]SSHKeySummary, error) {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	return collectPaged(defaultListPageSize, func(page int32) ([]SSHKeySummary, int32, error) {
		var resp protov1.ListSSHKeysResponse
		if err := c.do(ctx, http.MethodGet, pageQueryAt(pathSSHKeys, page), nil, &resp); err != nil {
			return nil, 0, err
		}
		return mapSSHKeys(resp.GetSshKeys()), resp.GetTotalCount(), nil
	})
}
