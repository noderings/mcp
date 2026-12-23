package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/backend"
)

func TestDefaultValidateFailsWithoutBackend(t *testing.T) {
	cfg := Default()
	err := cfg.Validate()
	require.Error(t, err)
}

func TestLoadFromYAMLAndEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
transport: stdio
backend:
  grpcAddress: "127.0.0.1:9000"
  token: "sa-token"
log:
  level: debug
`), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, "stdio", cfg.Transport)
	require.Equal(t, "127.0.0.1:9000", cfg.Backend.GRPCAddress)
	require.Equal(t, "sa-token", cfg.Backend.Token)
	require.Equal(t, "debug", cfg.Log.Level)
	require.True(t, cfg.Tools.DisableWrite)
	require.Equal(t, 30*time.Minute, cfg.Session.IdleTimeout)
	require.False(t, cfg.Health.BackendCheck)
}

func TestLoadFromNRMCPEnv(t *testing.T) {
	t.Setenv("TOKEN", "sa-from-env")
	t.Setenv("NRMCP_BACKEND_GRPCADDRESS", "127.0.0.1:10000")
	t.Setenv("NRMCP_BACKEND_TLSINSECURE", "true")
	t.Setenv("NRMCP_BACKEND_ORGANIZATIONID", "11111111-1111-4111-8111-111111111111")

	cfg, err := Load("")
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1:10000", cfg.Backend.GRPCAddress)
	require.Equal(t, "sa-from-env", cfg.Backend.Token)
	require.True(t, cfg.Backend.TLSInsecure)
	require.Equal(t, "11111111-1111-4111-8111-111111111111", cfg.Backend.OrganizationID)
}

func TestLoadAllowedHostsFromJSONAndCSVEnv(t *testing.T) {
	t.Setenv("TOKEN", "sa-from-env")
	t.Setenv("NRMCP_BACKEND_GRPCADDRESS", "127.0.0.1:10000")
	t.Setenv("NRMCP_HTTP_ALLOWEDHOSTS", `["localhost","127.0.0.1","192.0.2.30"]`)

	cfg, err := Load("")
	require.NoError(t, err)
	require.Equal(t, []string{"localhost", "127.0.0.1", "192.0.2.30"}, cfg.HTTP.AllowedHosts)

	t.Setenv("NRMCP_HTTP_ALLOWEDHOSTS", "localhost, 127.0.0.1, 192.0.2.30")
	cfg, err = Load("")
	require.NoError(t, err)
	require.Equal(t, []string{"localhost", "127.0.0.1", "192.0.2.30"}, cfg.HTTP.AllowedHosts)
}

func TestLoadDisableWriteFalse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
transport: stdio
backend:
  grpcAddress: "127.0.0.1:9000"
  token: "sa-token"
tools:
  disableWrite: false
`), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	require.False(t, cfg.Tools.DisableWrite)
}

func TestLoadHealthBackendCheck(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
transport: stdio
backend:
  grpcAddress: "127.0.0.1:9000"
  token: "sa-token"
health:
  backendCheck: true
observability:
  healthzAddress: ":8081"
  metricsAddress: ":8082"
`), 0o600))

	cfg, err := Load(path)
	require.NoError(t, err)
	require.True(t, cfg.Health.BackendCheck)
	require.Equal(t, ":8081", cfg.Observability.HealthzAddress)
	require.Equal(t, ":8082", cfg.Observability.MetricsAddress)
}

func TestValidateRejectsWorldAccessibleTokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sa")
	require.NoError(t, os.WriteFile(path, []byte("sa-jwt-line\n"), 0o644))

	cfg := Default()
	cfg.Backend.TokenFile = path
	cfg.Backend.GRPCAddress = "127.0.0.1:9000"
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "world-accessible")
	require.NotContains(t, err.Error(), "sa-jwt-line")

	require.NoError(t, os.Chmod(path, 0o600))
	require.NoError(t, cfg.Validate())
}

func TestValidateRejectsEmptyOrMultiLineBackendTokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sa")
	require.NoError(t, os.WriteFile(path, []byte("# only comments\n"), 0o600))

	cfg := Default()
	cfg.Backend.TokenFile = path
	cfg.Backend.GRPCAddress = "127.0.0.1:9000"
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "backend token")

	require.NoError(t, os.WriteFile(path, []byte("first-jwt\nsecond-jwt\n"), 0o600))
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "single secret")
	require.NotContains(t, err.Error(), "first-jwt")

	require.NoError(t, os.WriteFile(path, []byte("# header\nsa-jwt-line\n"), 0o600))
	require.NoError(t, cfg.Validate())
}

func TestValidateHTTPURLWithoutGRPC(t *testing.T) {
	cfg := Default()
	cfg.Backend.Token = "sa"
	cfg.Backend.HTTPURL = "https://api.noderings.com"
	require.NoError(t, cfg.Validate())

	cfg.Backend.HTTPURL = "https://user:pass@api.noderings.com"
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "userinfo")

	cfg.Backend.HTTPURL = "not-a-url"
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "httpURL")
}

func TestLoadHTTPURLFromEnv(t *testing.T) {
	t.Setenv("TOKEN", "sa-from-env")
	t.Setenv("NRMCP_BACKEND_HTTPURL", "https://gateway.example:20000")

	cfg, err := Load("")
	require.NoError(t, err)
	require.Equal(t, "https://gateway.example:20000", cfg.Backend.HTTPURL)
	require.Empty(t, cfg.Backend.GRPCAddress)
}

func TestValidateOTelRequiresEndpoint(t *testing.T) {
	cfg := Default()
	cfg.Backend.Token = "sa"
	cfg.Backend.GRPCAddress = "127.0.0.1:9000"
	require.NoError(t, cfg.Validate())
	require.False(t, cfg.Observability.OTel.Enabled)

	cfg.Observability.OTel.Enabled = true
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "otel.endpoint")

	cfg.Observability.OTel.Endpoint = "https://user:pass@collector:4318"
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "userinfo")

	cfg.Observability.OTel.Endpoint = "collector:4318"
	require.NoError(t, cfg.Validate())
}

func TestLoadOTelFromEnv(t *testing.T) {
	t.Setenv("TOKEN", "sa-from-env")
	t.Setenv("NRMCP_BACKEND_GRPCADDRESS", "127.0.0.1:10000")
	t.Setenv("NRMCP_OBSERVABILITY_OTEL_ENABLED", "true")
	t.Setenv("NRMCP_OBSERVABILITY_OTEL_ENDPOINT", "http://otel-collector:4318")
	t.Setenv("NRMCP_OBSERVABILITY_OTEL_SERVICENAME", "mcp-test")

	cfg, err := Load("")
	require.NoError(t, err)
	require.True(t, cfg.Observability.OTel.Enabled)
	require.Equal(t, "http://otel-collector:4318", cfg.Observability.OTel.Endpoint)
	require.Equal(t, "mcp-test", cfg.Observability.OTel.ServiceName)
}

func TestNonLoopbackRequiresCallerAuth(t *testing.T) {
	cfg := Default()
	cfg.Transport = "streamable-http"
	cfg.HTTP.Address = "0.0.0.0:8000"
	cfg.Backend.GRPCAddress = "backend:9000"
	cfg.Backend.Token = "sa"
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "serverAuthToken")

	cfg.HTTP.ServerAuthToken = "caller"
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "32")

	cfg.HTTP.ServerAuthToken = "caller-secret-token-32-bytes-min!!"
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "organizationID")

	cfg.Backend.OrganizationID = "not-a-uuid"
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "organizationID")

	cfg.Backend.OrganizationID = "11111111-1111-4111-8111-111111111111"
	require.NoError(t, cfg.Validate())

	cfg.HTTP.ServerAuthToken = "caller-secret-token-32-bytes-min!!"
	cfg.Backend.Token = "caller-secret-token-32-bytes-min!!"
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "must not equal")
}

func TestHTTPRequiresCallerAuthOnLoopback(t *testing.T) {
	cfg := Default()
	cfg.Transport = "streamable-http"
	cfg.HTTP.Address = "127.0.0.1:8000"
	cfg.Backend.GRPCAddress = "backend:9000"
	cfg.Backend.Token = "sa"
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "serverAuthToken")

	cfg.HTTP.ServerAuthToken = "short"
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "32")

	cfg.HTTP.ServerAuthToken = "caller-secret-token-32-bytes-min!!"
	require.NoError(t, cfg.Validate())
}

func TestValidateCallerTokenFileMultipleSecrets(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "callers")
	require.NoError(t, os.WriteFile(path, []byte("token-aaaaaaaaaaaaaaaaaaaaaaaaaaaa\ntoken-bbbbbbbbbbbbbbbbbbbbbbbbbbbb\n"), 0o600))

	cfg := Default()
	cfg.Transport = "streamable-http"
	cfg.HTTP.Address = "0.0.0.0:8000"
	cfg.HTTP.ServerAuthTokenFile = path
	cfg.Backend.GRPCAddress = "backend:9000"
	cfg.Backend.Token = "sa-jwt"
	cfg.Backend.OrganizationID = "11111111-1111-4111-8111-111111111111"
	require.NoError(t, cfg.Validate())
}

func TestValidateRejectsWildcardHostAndOrigin(t *testing.T) {
	cfg := Default()
	cfg.Transport = "streamable-http"
	cfg.HTTP.Address = "127.0.0.1:8000"
	cfg.Backend.GRPCAddress = "backend:9000"
	cfg.Backend.Token = "sa"

	cfg.HTTP.ServerAuthToken = "caller-secret-token-32-bytes-min!!"
	cfg.HTTP.AllowedHosts = []string{"*"}
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "allowedHosts")

	cfg.HTTP.AllowedHosts = nil
	cfg.HTTP.AllowedOrigins = []string{"*"}
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "allowedOrigins")
}

func TestValidateRejectsTLSInsecureOnNonLoopbackHTTP(t *testing.T) {
	cfg := Default()
	cfg.Transport = "streamable-http"
	cfg.HTTP.Address = "0.0.0.0:8000"
	cfg.HTTP.ServerAuthToken = "caller-secret-token-32-bytes-min!!"
	cfg.Backend.GRPCAddress = "backend:9000"
	cfg.Backend.Token = "sa"
	cfg.Backend.OrganizationID = "11111111-1111-4111-8111-111111111111"
	cfg.Backend.TLSInsecure = true
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "tlsInsecure")

	cfg.HTTP.Address = "127.0.0.1:8000"
	require.NoError(t, cfg.Validate())

	cfg.HTTP.Address = "0.0.0.0:8000"
	cfg.Transport = "stdio"
	require.NoError(t, cfg.Validate())
}

func TestValidateRejectsTLSInsecureOnNonLoopbackOAuth(t *testing.T) {
	cfg := oauthHTTPConfig()
	cfg.Backend.TLSInsecure = true
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "tlsInsecure")
}

func TestValidateOAuthRequiresGRPCAddress(t *testing.T) {
	cfg := oauthHTTPConfig()
	cfg.Backend.GRPCAddress = ""
	cfg.Backend.HTTPURL = "http://127.0.0.1:20000"
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "grpcAddress")
}

func TestValidateOAuthRejectsCleartextOffLoopback(t *testing.T) {
	cfg := oauthHTTPConfig()
	cfg.HTTP.OAuth.Issuer = "http://issuer.example"
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "https")

	cfg = oauthHTTPConfig()
	cfg.HTTP.OAuth.Resource = "http://mcp.example/mcp"
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "https")

	cfg = oauthHTTPConfig()
	cfg.HTTP.OAuth.JWKSInsecureSkipVerify = true
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "loopback")
}

func TestValidateOAuthRejectsPinnedOrganization(t *testing.T) {
	cfg := oauthHTTPConfig()
	cfg.Backend.OrganizationID = "11111111-1111-4111-8111-111111111111"
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "organizationID")
}

func oauthHTTPConfig() Config {
	cfg := Default()
	cfg.Transport = "streamable-http"
	cfg.HTTP.Address = "0.0.0.0:8000"
	cfg.HTTP.AuthMode = AuthModeOAuth
	cfg.HTTP.OAuth = OAuthConfig{
		Issuer:   "http://127.0.0.1:20000",
		Resource: "http://127.0.0.1:8000/mcp",
		JWKSURL:  "https://grpc-gateway:20000/oauth/jwks",
	}
	cfg.Backend.GRPCAddress = "grpc-server:10000"
	cfg.Backend.Token = "sa"
	return cfg
}

func TestValidateRejectsNegativeHTTPRateLimit(t *testing.T) {
	cfg := Default()
	cfg.Backend.Token = "sa"
	cfg.Backend.GRPCAddress = "127.0.0.1:9000"
	cfg.Limits.HTTPRequestsPerSecond = -1
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "httpRequestsPerSecond")

	cfg.Limits.HTTPRequestsPerSecond = 32
	cfg.Limits.HTTPBurst = -1
	err = cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "httpBurst")
}

func TestIsLoopback(t *testing.T) {
	require.True(t, HTTPConfig{Address: "localhost:8000"}.IsLoopback())
	require.True(t, HTTPConfig{Address: "127.0.0.1:8000"}.IsLoopback())
	require.False(t, HTTPConfig{Address: "0.0.0.0:8000"}.IsLoopback())
	require.False(t, HTTPConfig{Address: ":8000"}.IsLoopback())
}

func TestCategoryEnabled(t *testing.T) {
	cfg := Default()
	require.True(t, cfg.CategoryEnabled("identity"))
	require.False(t, cfg.CategoryEnabled("provider"))
	cfg.Tools.Enabled = []string{"all"}
	require.True(t, cfg.CategoryEnabled("provider"))
	cfg.Tools.Enabled = []string{}
	require.False(t, cfg.CategoryEnabled("identity"))
	require.False(t, cfg.CategoryEnabled("provider"))
	require.False(t, cfg.CategoryEnabled("vms"))
}

func TestToolsOrgTypeDefaultAndValidation(t *testing.T) {
	cfg := Default()
	cfg.Backend.Token = "sa"
	cfg.Backend.GRPCAddress = "127.0.0.1:9000"
	require.Equal(t, OrgTypeAuto, cfg.Tools.OrgType)
	require.NoError(t, cfg.Validate())

	for _, ok := range []string{OrgTypeAuto, OrgTypeClient, OrgTypeProvider, ""} {
		cfg.Tools.OrgType = ok
		require.NoError(t, cfg.Validate(), ok)
	}

	cfg.Tools.OrgType = "tenant"
	err := cfg.Validate()
	require.Error(t, err)
	require.Contains(t, err.Error(), "OrgType")
}

func TestOrgTypeConstantsMatchBackend(t *testing.T) {
	require.Equal(t, string(backend.OrgTypeClient), OrgTypeClient)
	require.Equal(t, string(backend.OrgTypeProvider), OrgTypeProvider)
	for _, v := range []string{OrgTypeClient, OrgTypeProvider} {
		got, err := backend.ParseOrgType(v)
		require.NoError(t, err, v)
		require.Equal(t, v, string(got))
	}
}

func TestLoadOAuthAnonymousDiscoveryDefaultsOff(t *testing.T) {
	require.False(t, Default().HTTP.OAuth.AllowAnonymousDiscovery)

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
transport: stdio
backend:
  grpcAddress: "127.0.0.1:9000"
  token: "sa-token"
http:
  oauth:
    allowAnonymousDiscovery: true
`), 0o600))
	cfg, err := Load(path)
	require.NoError(t, err)
	require.True(t, cfg.HTTP.OAuth.AllowAnonymousDiscovery)
}
