package service

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
)

func itEnabled() bool {
	return os.Getenv("NRMCP_IT") == "1"
}

func requireIT(t *testing.T) {
	t.Helper()
	if !itEnabled() {
		t.Skip("set NRMCP_IT=1 to run against a real gRPC server")
	}
}

func liveTokenFile() error {
	if strings.TrimSpace(os.Getenv("TOKEN_FILE")) == "" {
		return fmt.Errorf("NRMCP_IT requires TOKEN_FILE (do not inline the SA JWT)")
	}
	return nil
}

func TestITEnabledOnlyWhenOne(t *testing.T) {
	t.Setenv("NRMCP_IT", "")
	require.False(t, itEnabled())
	t.Setenv("NRMCP_IT", "true")
	require.False(t, itEnabled())
	t.Setenv("NRMCP_IT", "1")
	require.True(t, itEnabled())
}

func TestLiveRequiresTokenFileNotInlineJWT(t *testing.T) {
	t.Setenv("TOKEN_FILE", "")
	t.Setenv("TOKEN", "inline-sa-jwt-must-not-be-used")
	err := liveTokenFile()
	require.Error(t, err)
	require.Contains(t, err.Error(), "TOKEN_FILE")
	require.NotContains(t, err.Error(), "inline-sa-jwt-must-not-be-used")
}

// TestLiveIdentityAndListOrganizations hits a real Noderings gRPC server.
//
//	NRMCP_IT=1 TOKEN_FILE=/path/to/sa.jwt \
//	NRMCP_BACKEND_GRPCADDRESS=127.0.0.1:10000 \
//	NRMCP_BACKEND_TLSINSECURE=true \
//	go test ./internal/service -run TestLiveIdentityAndListOrganizations -count=1
func TestLiveIdentityAndListOrganizations(t *testing.T) {
	requireIT(t)
	require.NoError(t, liveTokenFile())

	cfg, err := config.Load("")
	require.NoError(t, err)
	require.NotEmpty(t, cfg.Backend.TokenFile, "TOKEN_FILE must load into backend.tokenFile")
	require.NotEmpty(t, cfg.Backend.GRPCAddress, "NRMCP_IT requires NRMCP_BACKEND_GRPCADDRESS")
	cfg.Backend.Token = ""   // file only; never send an env-inlined JWT from this test
	cfg.Backend.HTTPURL = "" // Phase 23 is gRPC, not the HTTP-gateway fallback

	secretBytes, err := os.ReadFile(cfg.Backend.TokenFile)
	require.NoError(t, err)
	secret := strings.TrimSpace(string(secretBytes))
	require.NotEmpty(t, secret, "TOKEN_FILE is empty")

	ctx := context.Background()
	client, err := backend.Dial(ctx, backend.DialOptions{
		Address:        cfg.Backend.GRPCAddress,
		TokenSource:    auth.NewTokenSource("", cfg.Backend.TokenFile),
		OrganizationID: cfg.Backend.OrganizationID,
		TLSCAFile:      cfg.Backend.TLSCAFile,
		TLSServerName:  cfg.Backend.TLSServerName,
		TLSInsecure:    cfg.Backend.TLSInsecure,
		Timeout:        cfg.Backend.Timeout,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	svc := NewWithOrganization(client, cfg.Backend.OrganizationID)
	ctx = auth.WithIdentity(ctx, auth.Identity{Subject: "it", Source: "stdio"})

	ident, err := svc.GetIdentity(ctx)
	require.NoError(t, err)
	require.NotNil(t, ident)
	require.True(t, ident.IsService, "live identity should be the process service account")
	assertNoSecret(t, secret, ident)

	orgs, err := svc.ListOrganizations(ctx)
	require.NoError(t, err)
	require.NotNil(t, orgs)
	assertNoSecret(t, secret, orgs)

	if cfg.Backend.OrganizationID != "" {
		require.Equal(t, cfg.Backend.OrganizationID, ident.OrgID)
		found := false
		for _, o := range orgs {
			if o.ID == cfg.Backend.OrganizationID {
				found = true
				break
			}
		}
		require.True(t, found, "list_organizations should include the configured organization")
	}
}

func assertNoSecret(t *testing.T, secret string, v any) {
	t.Helper()
	dump := fmt.Sprintf("%+v", v)
	require.NotContains(t, dump, secret)
	require.NotContains(t, dump, "Bearer ")
}
