package backend

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"github.com/noderings/mcp/internal/auth"
)

type staticToken string

func (s staticToken) Get() (string, error) { return string(s), nil }

type errToken struct{ err error }

func (e errToken) Get() (string, error) { return "", e.err }

func TestTransportCredentialsStayTLS(t *testing.T) {
	secure, err := transportCredentials(DialOptions{})
	require.NoError(t, err)
	require.Equal(t, "tls", secure.Info().SecurityProtocol)

	skipVerify, err := transportCredentials(DialOptions{TLSInsecure: true, TLSServerName: "api.example"})
	require.NoError(t, err)
	require.Equal(t, "tls", skipVerify.Info().SecurityProtocol)
}

func TestBuildAuthMetadata(t *testing.T) {
	md := buildAuthMetadata("tok-abc", "org-123")
	require.Equal(t, []string{"Bearer tok-abc"}, md.Get("authorization"))
	require.Equal(t, []string{"org-123"}, md.Get("x-organization-id"))

	mdNoOrg := buildAuthMetadata("tok", "")
	require.Equal(t, []string{"Bearer tok"}, mdNoOrg.Get("authorization"))
	require.Empty(t, mdNoOrg.Get("x-organization-id"))
}

func TestUnaryAuthInterceptorAttachesMetadata(t *testing.T) {
	c := &grpcClient{
		tokens: staticToken("sa-jwt"),
		orgID:  "org-default",
	}

	var gotMD metadata.MD
	invoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		var ok bool
		gotMD, ok = metadata.FromOutgoingContext(ctx)
		require.True(t, ok)
		return nil
	}

	err := c.unaryAuthInterceptor(context.Background(), "/proto.v1.OrganizationService/ListOrganizations", nil, nil, nil, invoker)
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer sa-jwt"}, gotMD.Get("authorization"))
	require.Equal(t, []string{"org-default"}, gotMD.Get("x-organization-id"))
}

func TestUnaryAuthInterceptorPinnedOrgIgnoresOverride(t *testing.T) {
	c := &grpcClient{
		tokens: staticToken("sa-jwt"),
		orgID:  "org-default",
	}

	var gotMD metadata.MD
	invoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		gotMD, _ = metadata.FromOutgoingContext(ctx)
		return nil
	}

	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs(
		"x-organization-id", "org-override",
	))
	err := c.unaryAuthInterceptor(ctx, "/proto.v1.OrganizationService/GetOrganization", nil, nil, nil, invoker)
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer sa-jwt"}, gotMD.Get("authorization"))
	require.Equal(t, []string{"org-default"}, gotMD.Get("x-organization-id"))
}

func TestUnaryAuthInterceptorUnpinnedIgnoresOverride(t *testing.T) {
	const toolOrg = "11111111-1111-1111-1111-111111111111"
	c := &grpcClient{
		tokens: staticToken("sa-jwt"),
	}

	var gotMD metadata.MD
	invoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		gotMD, _ = metadata.FromOutgoingContext(ctx)
		return nil
	}

	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs(
		"x-organization-id", toolOrg,
	))
	err := c.unaryAuthInterceptor(ctx, "/proto.v1.OrganizationService/GetOrganization", nil, nil, nil, invoker)
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer sa-jwt"}, gotMD.Get("authorization"))
	require.Empty(t, gotMD.Get("x-organization-id"))
	require.NotContains(t, gotMD.Get("x-organization-id"), toolOrg)
}

func TestUnaryAuthInterceptorEmptyToken(t *testing.T) {
	c := &grpcClient{tokens: staticToken("")}
	err := c.unaryAuthInterceptor(context.Background(), "/test", nil, nil, nil, func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error {
		t.Fatal("invoker should not run")
		return nil
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unauthenticated")
}

func TestUnaryAuthInterceptorTokenError(t *testing.T) {
	c := &grpcClient{tokens: errToken{err: context.Canceled}}
	err := c.unaryAuthInterceptor(context.Background(), "/test", nil, nil, nil, func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error {
		t.Fatal("invoker should not run")
		return nil
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unauthenticated")
}

func TestUnaryAuthInterceptorDoesNotForwardCallerAuthorization(t *testing.T) {
	c := &grpcClient{
		tokens: staticToken("sa-jwt"),
		orgID:  "org-default",
	}

	var gotMD metadata.MD
	invoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		gotMD, _ = metadata.FromOutgoingContext(ctx)
		return nil
	}

	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs(
		"authorization", "Bearer user-stolen-jwt",
		"cookie", "session=abc",
	))
	ctx = auth.WithIdentity(ctx, auth.Identity{
		Subject: "caller-fp",
		Source:  "oauth",
		UserID:  "user-1",
		OrgID:   "org-acting",
	})
	err := c.unaryAuthInterceptor(ctx, "/proto.v1.OrganizationService/ListOrganizations", nil, nil, nil, invoker)
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer sa-jwt"}, gotMD.Get("authorization"))
	require.NotContains(t, gotMD.Get("authorization"), "Bearer user-stolen-jwt")
	require.Empty(t, gotMD.Get("cookie"))
	require.Equal(t, []string{"user-1"}, gotMD.Get("x-acting-user-id"))
	require.Equal(t, []string{"org-acting"}, gotMD.Get("x-organization-id"))
}

type stubMetadata struct {
	status  protov1.ServingStatus
	err     error
	distros []*protov1.DistroCatalogEntry
}

func (s stubMetadata) ListDistros(context.Context, *emptypb.Empty, ...grpc.CallOption) (*protov1.ListDistrosResponse, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &protov1.ListDistrosResponse{Distros: s.distros}, nil
}

func (s stubMetadata) HealthCheck(context.Context, *emptypb.Empty, ...grpc.CallOption) (*protov1.HealthCheckResponse, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &protov1.HealthCheckResponse{Status: s.status}, nil
}

func TestHealthCheckRequiresServing(t *testing.T) {
	c := &grpcClient{metadata: stubMetadata{status: protov1.ServingStatus_SERVING}, timeout: time.Second}
	require.NoError(t, c.HealthCheck(context.Background()))

	c = &grpcClient{metadata: stubMetadata{status: protov1.ServingStatus_NOT_SERVING}, timeout: time.Second}
	err := c.HealthCheck(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "not serving")

	secret := "sa-jwt-leaked"
	c = &grpcClient{
		metadata: stubMetadata{err: status.Error(codes.Internal, "Authorization: Bearer "+secret)},
		timeout:  time.Second,
	}
	err = c.HealthCheck(context.Background())
	require.Error(t, err)
	require.NotContains(t, err.Error(), secret)
	require.NotContains(t, err.Error(), "Bearer")
	require.Equal(t, "backend health check failed", err.Error())
}

func TestMapVMIncludesReachableAddresses(t *testing.T) {
	got := mapVM(&protov1.VirtualMachine{
		Id:            "vm-1",
		Hostname:      "web",
		RegionCity:    "Ashburn",
		RegionCountry: "United States",
		Ipv4:          " 203.0.113.10 ",
		Ipv6:          "2001:db8::1",
		Capabilities:  []string{"guest_firewall", "snapshots"},
	})
	require.Equal(t, VMSummary{
		ID:           "vm-1",
		Name:         "web",
		Status:       protov1.OperationStatus_OPERATION_STATUS_UNSPECIFIED.String(),
		Region:       "Ashburn, United States",
		IPv4:         "203.0.113.10",
		IPv6:         "2001:db8::1",
		Capabilities: []string{"guest_firewall", "snapshots"},
	}, got)
	require.True(t, got.HasCapability("snapshots"))
	require.False(t, got.HasCapability("on_demand_backup"))

	privateVM := mapVM(&protov1.VirtualMachine{Ipv4: "10.1.2.3", Ipv6: "fd00::1"})
	require.NotNil(t, privateVM.Capabilities, "capabilities must encode as [] rather than null")
	require.Empty(t, privateVM.Capabilities)
	require.Equal(t, "10.1.2.3", privateVM.IPv4)
	require.Equal(t, "fd00::1", privateVM.IPv6)

	for _, raw := range []string{"", "   ", "not-an-ip", "127.0.0.1", "::1", "169.254.1.1", "fe80::1", "224.0.0.1"} {
		require.Empty(t, hostAddress(raw), raw)
	}
	require.Equal(t, VMSummary{}, mapVM(nil))
}

func TestHealthCheckNilClient(t *testing.T) {
	c := &grpcClient{}
	err := c.HealthCheck(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "unavailable")
}

type stubOrgs struct {
	protov1.OrganizationServiceClient
	org *protov1.Organization
}

func (s stubOrgs) GetOrganization(context.Context, *protov1.GetOrganizationRequest, ...grpc.CallOption) (*protov1.GetOrganizationResponse, error) {
	return &protov1.GetOrganizationResponse{Organization: s.org}, nil
}

func TestGetIdentityOAuthReturnsUserID(t *testing.T) {
	c := &grpcClient{
		orgs:    stubOrgs{org: &protov1.Organization{Id: "org-acting", Name: "Acme"}},
		timeout: time.Second,
	}
	ctx := auth.WithIdentity(context.Background(), auth.Identity{
		Subject: "caller-fp",
		Source:  "oauth",
		UserID:  "user-1",
		OrgID:   "org-acting",
	})
	id, err := c.GetIdentity(ctx)
	require.NoError(t, err)
	require.Equal(t, "user-1", id.UserID)
	require.Equal(t, "org-acting", id.OrgID)
	require.Equal(t, "Acme", id.Name)
	require.False(t, id.IsService)
}
