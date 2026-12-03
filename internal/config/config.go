package config

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/go-viper/mapstructure/v2"
	"github.com/google/uuid"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/structs"
	"github.com/knadh/koanf/v2"
	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/auth/oauth"
)

const EnvPrefix = "NRMCP_"

// ChatGPTEndpointPath is the filtered MCP HTTP path for the ChatGPT plugin
// directory listing. It omits tools that start a new billed purchase.
// Existing clients keep using HTTP.EndpointPath (/mcp).
const ChatGPTEndpointPath = "/chatgpt"

// Config is the MCP server configuration.
type Config struct {
	Transport string `config:"transport" validate:"required,oneof=stdio streamable-http sse"`

	HTTP          HTTPConfig          `config:"http"`
	Backend       BackendConfig       `config:"backend"`
	Log           LogConfig           `config:"log"`
	Timeouts      TimeoutsConfig      `config:"timeouts"`
	Limits        LimitsConfig        `config:"limits"`
	Session       SessionConfig       `config:"session"`
	Tools         ToolsConfig         `config:"tools"`
	Observability ObservabilityConfig `config:"observability"`
	Health        HealthConfig        `config:"health"`
}

// HTTP auth modes. Never accept both in one process.
const (
	AuthModeSharedBearer = "shared-bearer"
	AuthModeOAuth        = "oauth"
)

type HTTPConfig struct {
	Address             string      `config:"address"`
	EndpointPath        string      `config:"endpointPath"`
	BasePath            string      `config:"basePath"`
	TLSCertFile         string      `config:"tlsCertFile"`
	TLSKeyFile          string      `config:"tlsKeyFile"`
	AllowedHosts        []string    `config:"allowedHosts"`
	AllowedOrigins      []string    `config:"allowedOrigins"`
	AuthMode            string      `config:"authMode" validate:"omitempty,oneof=shared-bearer oauth"`
	ServerAuthToken     string      `config:"serverAuthToken" sensitive:"true"`
	ServerAuthTokenFile string      `config:"serverAuthTokenFile"`
	OAuth               OAuthConfig `config:"oauth"`
}

// OAuthConfig is required when AuthMode is oauth.
type OAuthConfig struct {
	Issuer   string `config:"issuer"`
	Resource string `config:"resource"`
	JWKSURL  string `config:"jwksURL"`
	// JWKSInsecureSkipVerify skips TLS verification when fetching JWKS.
	// Allowed only for a loopback https jwksURL. Helm always refuses it.
	JWKSInsecureSkipVerify bool `config:"jwksInsecureSkipVerify"`
	// AllowAnonymousDiscovery lets initialize, ping, and the */list methods
	// run without a bearer token so catalogs can read the tool list. Off by
	// default: every MCP request then needs a token and gets a 401 with
	// WWW-Authenticate otherwise, which is what OAuth clients expect.
	AllowAnonymousDiscovery bool `config:"allowAnonymousDiscovery"`
}

// EffectiveAuthMode returns shared-bearer when unset.
func (h HTTPConfig) EffectiveAuthMode() string {
	mode := strings.TrimSpace(h.AuthMode)
	if mode == "" {
		return AuthModeSharedBearer
	}
	return mode
}

// IsOAuth reports whether HTTP caller auth is JWT/JWKS.
func (h HTTPConfig) IsOAuth() bool {
	return h.EffectiveAuthMode() == AuthModeOAuth
}

type BackendConfig struct {
	GRPCAddress    string        `config:"grpcAddress"`
	Token          string        `config:"token" sensitive:"true"`
	TokenFile      string        `config:"tokenFile"`
	OrganizationID string        `config:"organizationID"`
	TLSCAFile      string        `config:"tlsCAFile"`
	TLSServerName  string        `config:"tlsServerName"`
	TLSInsecure    bool          `config:"tlsInsecure"`
	Timeout        time.Duration `config:"timeout"`
	HTTPURL        string        `config:"httpURL"` // gateway base URL; used only when grpcAddress is empty
}

type LogConfig struct {
	Level   string `config:"level" validate:"oneof=trace debug info warn error"`
	NoColor bool   `config:"noColor"`
}

type TimeoutsConfig struct {
	Read     time.Duration `config:"read"`
	Write    time.Duration `config:"write"`
	Idle     time.Duration `config:"idle"`
	Shutdown time.Duration `config:"shutdown"`
}

type LimitsConfig struct {
	MaxBodyBytes          int64   `config:"maxBodyBytes"`
	MaxHeaderBytes        int     `config:"maxHeaderBytes"`
	MaxConcurrentTools    int     `config:"maxConcurrentTools"`
	HTTPRequestsPerSecond float64 `config:"httpRequestsPerSecond"`
	HTTPBurst             int     `config:"httpBurst"`
}

type SessionConfig struct {
	IdleTimeout time.Duration `config:"idleTimeout"`
}

// Organization type selectors for ToolsConfig.OrgType.
const (
	OrgTypeAuto     = "auto"
	OrgTypeClient   = "client"
	OrgTypeProvider = "provider"
)

type ToolsConfig struct {
	Enabled      []string `config:"enabled"`
	DisableWrite bool     `config:"disableWrite"`
	// OrgType selects which organization's tools are registered. "auto" (default)
	// detects it from the service-account token at startup. "client" or "provider"
	// pins it and must match the detected type when detection succeeds.
	OrgType string `config:"orgType" validate:"omitempty,oneof=auto client provider"`
}

type ObservabilityConfig struct {
	MetricsAddress string     `config:"metricsAddress"`
	HealthzAddress string     `config:"healthzAddress"`
	OTel           OTelConfig `config:"otel"`
}

// OTelConfig is opt-in OTLP HTTP tracing (Q8). Default off; Prometheus stays the metrics path.
type OTelConfig struct {
	Enabled     bool   `config:"enabled"`
	Endpoint    string `config:"endpoint"`
	ServiceName string `config:"serviceName"`
}

type HealthConfig struct {
	// BackendCheck, when true, makes GET /readyz require MetadataService.HealthCheck = SERVING.
	BackendCheck bool `config:"backendCheck"`
}

// Default returns safe defaults (stdio local).
func Default() Config {
	return Config{
		Transport: "stdio",
		HTTP: HTTPConfig{
			Address:      "localhost:8000",
			EndpointPath: "/mcp",
			AuthMode:     AuthModeSharedBearer,
		},
		Backend: BackendConfig{
			Timeout: 30 * time.Second,
		},
		Log: LogConfig{
			Level: "info",
		},
		Timeouts: TimeoutsConfig{
			Read:     30 * time.Second,
			Write:    0, // no write deadline; Streamable HTTP GET / SSE must not be cut off
			Idle:     120 * time.Second,
			Shutdown: 15 * time.Second,
		},
		Limits: LimitsConfig{
			MaxBodyBytes:          1 << 20, // 1 MiB
			MaxHeaderBytes:        1 << 20,
			MaxConcurrentTools:    32,
			HTTPRequestsPerSecond: 32,
			HTTPBurst:             32,
		},
		Session: SessionConfig{
			IdleTimeout: 30 * time.Minute,
		},
		Tools: ToolsConfig{
			Enabled: []string{
				"identity", "vms", "dns", "domains", "tickets", "catalog",
			},
			DisableWrite: true,
			OrgType:      OrgTypeAuto,
		},
		Observability: ObservabilityConfig{},
		Health:        HealthConfig{BackendCheck: false},
	}
}

// Load merges defaults → YAML file → NRMCP_ env, then validates.
func Load(path string) (*Config, error) {
	k := koanf.New(".")

	def := Default()
	if err := k.Load(structs.Provider(def, "config"), nil); err != nil {
		return nil, fmt.Errorf("load defaults: %w", err)
	}

	if path != "" {
		if _, err := os.Stat(path); err == nil {
			if err := k.Load(file.Provider(path), yaml.Parser()); err != nil {
				return nil, fmt.Errorf("load config file %s: %w", path, err)
			}
		} else if !os.IsNotExist(err) {
			return nil, fmt.Errorf("stat config file: %w", err)
		}
	}

	canonical := make(map[string]string, len(k.Keys()))
	for _, key := range k.Keys() {
		canonical[strings.ToLower(key)] = key
	}

	err := k.Load(env.Provider(EnvPrefix, ".", func(s string) string {
		s = strings.TrimPrefix(s, EnvPrefix)
		s = strings.ToLower(s)
		s = strings.ReplaceAll(s, "_", ".")
		if key, ok := canonical[s]; ok {
			return key
		}
		return s
	}), nil)
	if err != nil {
		return nil, fmt.Errorf("load env: %w", err)
	}

	var cfg Config
	if err := k.UnmarshalWithConf("", &cfg, koanf.UnmarshalConf{
		Tag: "config",
		DecoderConfig: &mapstructure.DecoderConfig{
			TagName:          "config",
			WeaklyTypedInput: true,
			Result:           &cfg,
			DecodeHook:       stringToStringSliceHook(),
			MatchName: func(mapKey, fieldName string) bool {
				return strings.EqualFold(mapKey, fieldName)
			},
		},
	}); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	// Convenience aliases common in Grafana-style deploys.
	if v := os.Getenv("TOKEN"); v != "" && cfg.Backend.Token == "" {
		cfg.Backend.Token = v
	}
	if v := os.Getenv("TOKEN_FILE"); v != "" && cfg.Backend.TokenFile == "" {
		cfg.Backend.TokenFile = v
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// stringToStringSliceHook accepts a JSON array or a comma-separated list for
// []string fields. Kubernetes env values are strings, so NRMCP_HTTP_ALLOWEDHOSTS
// cannot be a native YAML list.
func stringToStringSliceHook() mapstructure.DecodeHookFuncType {
	return func(from reflect.Type, to reflect.Type, data interface{}) (interface{}, error) {
		if from.Kind() != reflect.String || to.Kind() != reflect.Slice || to.Elem().Kind() != reflect.String {
			return data, nil
		}
		raw, ok := data.(string)
		if !ok {
			return data, nil
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return []string{}, nil
		}
		if strings.HasPrefix(raw, "[") {
			var parsed []string
			if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
				return parsed, nil
			}
		}
		parts := strings.Split(raw, ",")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
		return out, nil
	}
}

// Validate checks cross-field rules.
func (c *Config) Validate() error {
	v := validator.New()
	if err := v.Struct(c); err != nil {
		return fmt.Errorf("config validation: %w", err)
	}

	if c.Backend.Token == "" && c.Backend.TokenFile == "" {
		return fmt.Errorf("backend.token or backend.tokenFile (or TOKEN / TOKEN_FILE) is required")
	}
	if _, err := auth.NewTokenSource(c.Backend.Token, c.Backend.TokenFile).Get(); err != nil {
		return fmt.Errorf("backend token: %w", err)
	}
	if err := rejectWorldAccessibleSecretFile(c.Backend.TokenFile); err != nil {
		return err
	}
	if c.Backend.GRPCAddress == "" && strings.TrimSpace(c.Backend.HTTPURL) == "" {
		return fmt.Errorf("backend.grpcAddress or backend.httpURL is required")
	}
	if c.Backend.HTTPURL != "" {
		if err := validateBackendHTTPURL(c.Backend.HTTPURL); err != nil {
			return err
		}
	}

	if org := strings.TrimSpace(c.Backend.OrganizationID); org != "" {
		if _, err := uuid.Parse(org); err != nil {
			return fmt.Errorf("backend.organizationID must be a UUID")
		}
	}
	if c.IsHTTPTransport() {
		if c.HTTP.EndpointPath == "" {
			return fmt.Errorf("http.endpointPath is required for HTTP transports")
		}
		if err := c.validateHTTPAuth(); err != nil {
			return err
		}
		// OAuth mode binds org from the access token; do not require a pinned org.
		if !c.HTTP.IsOAuth() && !c.HTTP.IsLoopback() && strings.TrimSpace(c.Backend.OrganizationID) == "" {
			return fmt.Errorf("backend.organizationID is required when binding non-loopback HTTP")
		}
		if c.Backend.TLSInsecure && !c.HTTP.IsLoopback() {
			return fmt.Errorf("backend.tlsInsecure is not allowed when binding non-loopback HTTP")
		}
	}
	if err := rejectWildcard("http.allowedHosts", c.HTTP.AllowedHosts); err != nil {
		return err
	}
	if err := rejectWildcard("http.allowedOrigins", c.HTTP.AllowedOrigins); err != nil {
		return err
	}
	if err := c.Observability.OTel.validate(); err != nil {
		return err
	}
	if c.Limits.HTTPRequestsPerSecond < 0 {
		return fmt.Errorf("limits.httpRequestsPerSecond must be >= 0")
	}
	if c.Limits.HTTPBurst < 0 {
		return fmt.Errorf("limits.httpBurst must be >= 0")
	}
	return nil
}

func (c *Config) validateHTTPAuth() error {
	switch c.HTTP.EffectiveAuthMode() {
	case AuthModeOAuth:
		return c.validateOAuthAuth()
	case AuthModeSharedBearer:
		return c.validateCallerSecrets()
	default:
		return fmt.Errorf("http.authMode must be shared-bearer or oauth")
	}
}

func (c *Config) validateOAuthAuth() error {
	if c.HTTP.ServerAuthToken != "" || c.HTTP.ServerAuthTokenFile != "" {
		return fmt.Errorf("http.serverAuthToken must not be set when http.authMode is oauth")
	}
	if strings.TrimSpace(c.Backend.GRPCAddress) == "" {
		return fmt.Errorf("backend.grpcAddress is required when http.authMode is oauth")
	}
	if strings.TrimSpace(c.Backend.OrganizationID) != "" {
		return fmt.Errorf("backend.organizationID must not be set when http.authMode is oauth")
	}
	o := c.HTTP.OAuth
	if strings.TrimSpace(o.Issuer) == "" || strings.TrimSpace(o.Resource) == "" || strings.TrimSpace(o.JWKSURL) == "" {
		return fmt.Errorf("http.oauth.issuer, resource, and jwksURL are required when authMode is oauth")
	}
	for _, pair := range []struct {
		name string
		raw  string
	}{
		{"http.oauth.issuer", o.Issuer},
		{"http.oauth.resource", o.Resource},
		{"http.oauth.jwksURL", o.JWKSURL},
	} {
		u, err := url.Parse(strings.TrimSpace(pair.raw))
		if err != nil || u.Scheme == "" || u.Host == "" {
			return fmt.Errorf("%s must be an absolute URL", pair.name)
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("%s must be an http(s) URL", pair.name)
		}
		if u.Scheme == "http" && !loopbackHost(u.Hostname()) {
			return fmt.Errorf("%s must be https unless the host is loopback", pair.name)
		}
	}
	if _, err := auth.NewTokenSource(c.Backend.Token, c.Backend.TokenFile).Get(); err != nil {
		return fmt.Errorf("backend token: %w", err)
	}
	if _, err := oauth.NewValidator(oauth.Config{
		Issuer:                 o.Issuer,
		Resource:               o.Resource,
		JWKSURL:                o.JWKSURL,
		JWKSInsecureSkipVerify: o.JWKSInsecureSkipVerify,
	}); err != nil {
		return fmt.Errorf("http.oauth: %w", err)
	}
	return nil
}

func (c *Config) validateCallerSecrets() error {
	if c.HTTP.ServerAuthToken == "" && c.HTTP.ServerAuthTokenFile == "" {
		return fmt.Errorf("http.serverAuthToken or http.serverAuthTokenFile is required for HTTP transports")
	}
	ts := auth.NewTokenSource(c.HTTP.ServerAuthToken, c.HTTP.ServerAuthTokenFile)
	toks, err := ts.List()
	if err != nil {
		return fmt.Errorf("http.serverAuthTokenFile: %w", err)
	}
	if len(toks) == 0 {
		return fmt.Errorf("http.serverAuthToken or http.serverAuthTokenFile must contain at least one secret")
	}
	for _, tok := range toks {
		if !auth.CallerTokenLongEnough(tok) {
			return fmt.Errorf("each HTTP caller secret must be at least %d characters", auth.MinCallerTokenLen)
		}
	}
	sa, err := auth.NewTokenSource(c.Backend.Token, c.Backend.TokenFile).Get()
	if err != nil {
		return fmt.Errorf("backend token: %w", err)
	}
	if sa != "" && auth.MatchSecret(sa, toks, 0) {
		return fmt.Errorf("http caller secret must not equal the backend service-account token")
	}
	if err := rejectWorldAccessibleSecretFile(c.HTTP.ServerAuthTokenFile); err != nil {
		return err
	}
	return nil
}

func rejectWorldAccessibleSecretFile(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	fi, err := os.Stat(path)
	if err != nil {
		return nil // missing file is handled by TokenSource
	}
	if fi.Mode().Perm()&0o007 != 0 {
		return fmt.Errorf("token file %s must not be world-accessible (mode %04o)", filepath.Base(path), fi.Mode().Perm())
	}
	return nil
}

func (o OTelConfig) validate() error {
	if !o.Enabled {
		return nil
	}
	return validateOTelEndpoint(o.Endpoint)
}

func validateOTelEndpoint(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("observability.otel.endpoint is required when otel.enabled is true")
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("observability.otel.endpoint must be an http(s) URL or host:port")
		}
		if u.User != nil {
			return fmt.Errorf("observability.otel.endpoint must not contain userinfo")
		}
		return nil
	}
	host, port, err := net.SplitHostPort(raw)
	if err != nil || host == "" || port == "" {
		return fmt.Errorf("observability.otel.endpoint must be an http(s) URL or host:port")
	}
	return nil
}

func validateBackendHTTPURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("backend.httpURL must be an http(s) URL")
	}
	if u.User != nil {
		return fmt.Errorf("backend.httpURL must not contain userinfo")
	}
	return nil
}

func rejectWildcard(name string, values []string) error {
	for _, v := range values {
		if strings.TrimSpace(v) == "*" {
			return fmt.Errorf("%s must not contain * (DNS rebinding / CORS)", name)
		}
	}
	return nil
}

func (c *Config) IsHTTPTransport() bool {
	return c.Transport == "streamable-http" || c.Transport == "sse"
}

func loopbackHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (h HTTPConfig) IsLoopback() bool {
	host, _, err := net.SplitHostPort(h.Address)
	if err != nil {
		// bare host or :port
		host = h.Address
		if strings.HasPrefix(host, ":") {
			return false
		}
	}
	// Empty host after SplitHostPort (e.g. ":8000") means all interfaces.
	if host == "" {
		return false
	}
	return loopbackHost(host)
}

// CategoryEnabled reports whether a tool category is enabled.
func (c *Config) CategoryEnabled(cat string) bool {
	if len(c.Tools.Enabled) == 0 {
		return false
	}
	for _, e := range c.Tools.Enabled {
		if e == cat || e == "all" {
			return true
		}
	}
	return false
}
