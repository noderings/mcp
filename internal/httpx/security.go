package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/rs/zerolog"
	"golang.org/x/time/rate"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/auth/oauth"
	"github.com/noderings/mcp/internal/observability"
)

// OAuthProtectedResourcePath is RFC 9728.
// shared-bearer: 404. oauth: 200 with resource metadata.
const OAuthProtectedResourcePath = "/.well-known/oauth-protected-resource"

// MCPDiscoveryPath is the public server card. Directories fetch it before
// they connect. The Notion document (name, description, icon, endpoint) is
// what Cursor reads. The nested server.endpoints object is what mcpub publishes
// on its own host. The body is metadata only.
const MCPDiscoveryPath = "/.well-known/mcp.json"

const (
	discoveryName        = "NodeRings"
	discoveryServerName  = "noderings-mcp"
	discoveryDescription = "Operate NodeRings virtual machines, DNS, tickets, and provider infrastructure from an MCP client."
	discoveryHomepage    = "https://noderings.com"
	discoveryIcon        = "https://noderings.com/favicon.png"
	discoveryVersion     = "0.1.0"
)

// methodNotificationInitialized is the lifecycle notification sent after
// initialize. mcp-go does not export this method.
const methodNotificationInitialized mcp.MCPMethod = "notifications/initialized"

// SecurityOptions configure Host/Origin and caller auth for the MCP HTTP listener.
type SecurityOptions struct {
	AllowedHosts   []string
	AllowedOrigins []string
	CallerToken    *auth.TokenSource
	// RejectTokens is the process SA (or other secrets that must never be
	// accepted as an HTTP caller). Compared after a caller match.
	RejectTokens *auth.TokenSource
	// OAuthValidator, when set, authenticates Bearer JWTs (authMode=oauth).
	// Mutually exclusive with CallerToken matching.
	OAuthValidator oauth.Validator
	OAuthIssuer    string
	OAuthResource  string
	// AllowAnonymousDiscovery opens the catalog methods (see anonymousDiscovery)
	// to callers without a bearer token in OAuth mode. Off by default.
	AllowAnonymousDiscovery bool
	// DiscoveryEndpoint is the absolute MCP URL written into /.well-known/mcp.json.
	// Empty uses OAuthResource, then the request host plus EndpointPath.
	DiscoveryEndpoint string
	// EndpointPath is the MCP HTTP path. Used only when no absolute discovery URL is set.
	EndpointPath string
	// ServerVersion is the version field in the discovery document.
	ServerVersion string
	// DiscoveryTransport is "streamable-http" or "sse".
	DiscoveryTransport string
	RequireAuth        bool
	MaxBodyBytes       int64
	MinTokenLen        int
	Sessions           *SessionBinder
	Logger             zerolog.Logger
	RequestsPerSecond  float64
	Burst              int
}

// Wrap applies fail-closed auth, Host/Origin checks, and body size limits.
func Wrap(next http.Handler, opts SecurityOptions) http.Handler {
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = 1 << 20
	}
	var lim *rate.Limiter
	if opts.RequestsPerSecond > 0 {
		burst := opts.Burst
		if burst < 1 {
			burst = int(opts.RequestsPerSecond)
			if burst < 1 {
				burst = 1
			}
		}
		lim = rate.NewLimiter(rate.Limit(opts.RequestsPerSecond), burst)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostAllowed(r.Host, opts.AllowedHosts, r) {
			opts.Logger.Warn().Str("host", r.Host).Msg("rejected host")
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			if !originAllowed(origin, opts.AllowedOrigins) {
				opts.Logger.Warn().Str("origin", origin).Msg("rejected origin")
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		if lim != nil && !lim.Allow() {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "too many requests", http.StatusTooManyRequests)
			return
		}

		if r.URL.Path == MCPDiscoveryPath {
			writeMCPDiscovery(w, r, opts)
			return
		}

		if isProtectedResourcePath(r.URL.Path) {
			if opts.OAuthValidator != nil && opts.OAuthResource != "" {
				writeProtectedResource(w, opts.OAuthResource, opts.OAuthIssuer, r.URL.Path)
				return
			}
			http.NotFound(w, r)
			return
		}

		body, ok := readLimitedBody(w, r, opts)
		if !ok {
			return
		}

		ctx := r.Context()
		fp := ""
		if opts.RequireAuth {
			tok, hasBearer := auth.ParseBearer(r.Header.Get("Authorization"))
			switch {
			case opts.OAuthValidator != nil && opts.AllowAnonymousDiscovery && !hasBearer && r.Method == http.MethodGet:
				// Unauthenticated GET would open an idle SSE stream and stall
				// directory health checks. A bearer token still gets the stream.
				w.Header().Set("Allow", "POST")
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			case opts.OAuthValidator != nil && opts.AllowAnonymousDiscovery && !hasBearer && anonymousDiscovery(r, body):
				// Catalog discovery. No identity is attached, so tool handlers
				// cannot run even if a method is misclassified.
				fp = anonymousSessionFingerprint
				if sid := sessionIDFromRequest(r); !opts.Sessions.CheckInbound(sid, fp) {
					writeUnauthorized(w, r, opts)
					return
				}
			default:
				if !hasBearer {
					writeUnauthorized(w, r, opts)
					return
				}
				if opts.RejectTokens != nil {
					_, rejected, err := opts.RejectTokens.Match(tok, 0)
					if err != nil || rejected {
						writeUnauthorized(w, r, opts)
						return
					}
				}
				var id auth.Identity
				if opts.OAuthValidator != nil {
					principal, err := opts.OAuthValidator.Validate(r.Context(), tok)
					if err != nil {
						writeUnauthorized(w, r, opts)
						return
					}
					fp = oauth.SessionFingerprint(principal)
					id = auth.Identity{
						Subject:  fp,
						Source:   "oauth",
						UserID:   principal.Subject,
						OrgID:    principal.OrgID,
						OrgType:  principal.OrgType,
						ClientID: principal.ClientID,
					}
					if sid := sessionIDFromRequest(r); !opts.Sessions.ClaimAnonymous(sid, fp) {
						writeSessionNotFound(w)
						return
					}
				} else {
					var matched bool
					var err error
					fp, matched, err = opts.CallerToken.Match(tok, opts.MinTokenLen)
					if err != nil || !matched {
						writeUnauthorized(w, r, opts)
						return
					}
					id = auth.Identity{Subject: fp, Source: "http-bearer"}
					if sid := sessionIDFromRequest(r); !opts.Sessions.CheckInbound(sid, fp) {
						writeSessionNotFound(w)
						return
					}
				}
				ctx = auth.WithIdentity(ctx, id)
			}
		} else {
			// RequireAuth false is test-only. Production HTTP always sets RequireAuth.
			ctx = auth.WithIdentity(ctx, auth.Identity{Subject: "loopback", Source: "http-bearer"})
		}

		reqID := sanitizeRequestID(r.Header.Get("X-Request-ID"))
		if reqID == "" {
			reqID = uuid.NewString()
		}
		w.Header().Set("X-Request-ID", reqID)
		ctx = observability.WithRequestMeta(ctx, observability.RequestMeta{
			RequestID: reqID,
			SessionID: sessionIDFromRequest(r),
		})

		// Never forward inbound Authorization into handlers that might dial backend.
		// Clone shares the already-consumed body; replace it with the buffer.
		r2 := r.Clone(ctx)
		r2.Header.Del("Authorization")
		r2.Body = io.NopCloser(bytes.NewReader(body))
		r2.ContentLength = int64(len(body))
		cap := &sessionCapture{ResponseWriter: w, binder: opts.Sessions, fp: fp} //nolint:revive // redefines-builtin-id: cap is short for capture; the builtin is not used here
		next.ServeHTTP(cap, r2)
		if fp != "" {
			opts.Sessions.BindIssued(issuedSessionID(w, cap), fp)
		}
	})
}

func hostAllowed(host string, allowlist []string, r *http.Request) bool {
	// Use the connection Host only. Do not trust X-Forwarded-Host / Forwarded
	// (no trusted-proxy list). TLS terminates at Ingress; Helm injects Service
	// DNS and Ingress hosts into allowedHosts.
	_ = r
	host = strings.TrimSpace(host)
	if host == "" {
		return false
	}
	// Strip port for comparison flexibility.
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = host
	}
	if len(allowlist) == 0 {
		// Default: allow request host matching server address variants is handled by caller.
		// Empty allowlist with no defaults: reject non-empty unknown — but mcp-go may need
		// at least the listen host. Treat empty as allow loopback hosts only.
		return h == "localhost" || h == "127.0.0.1" || h == "::1"
	}
	for _, a := range allowlist {
		if strings.TrimSpace(a) == "*" {
			continue
		}
		ah, _, err := net.SplitHostPort(a)
		if err != nil {
			ah = a
		}
		if strings.EqualFold(host, a) || strings.EqualFold(h, ah) || strings.EqualFold(h, a) {
			return true
		}
	}
	return false
}

func sanitizeRequestID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 128 {
		return ""
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c < 0x21 || c > 0x7e {
			return ""
		}
	}
	return raw
}

func originAllowed(origin string, allowlist []string) bool {
	if len(allowlist) == 0 {
		return false // reject any Origin by default
	}
	for _, a := range allowlist {
		if strings.TrimSpace(a) == "*" {
			continue
		}
		if strings.EqualFold(a, origin) {
			return true
		}
	}
	return false
}

const readyCheckTimeout = 3 * time.Second

// Healthz is process liveness. It does not consult the readiness flag so
// Kubernetes does not kill the pod while it is draining (ready=false).
func Healthz(_ *atomic.Bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

// Readyz is readiness: process flag plus optional backend check.
func Readyz(ready *atomic.Bool, check func(context.Context) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ready != nil && !ready.Load() {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		if check != nil {
			ctx, cancel := context.WithTimeout(r.Context(), readyCheckTimeout)
			defer cancel()
			if err := check(ctx); err != nil {
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

func readLimitedBody(w http.ResponseWriter, r *http.Request, opts SecurityOptions) ([]byte, bool) {
	if r == nil || r.Body == nil {
		return nil, true
	}
	limit := opts.MaxBodyBytes
	if limit <= 0 {
		limit = 1 << 20
	}
	limited := http.MaxBytesReader(w, r.Body, limit)
	buf, err := io.ReadAll(limited)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return nil, false
		}
		opts.Logger.Warn().Err(err).Msg("read body")
		http.Error(w, "bad request", http.StatusBadRequest)
		return nil, false
	}
	return buf, true
}

// anonymousDiscovery is the OAuth catalog surface. These methods return server
// metadata or empty built-in lists. They do not call the Noderings backend.
// tools/call, resources/read, and prompts/get are intentionally absent.
func anonymousDiscovery(r *http.Request, body []byte) bool {
	if r == nil || r.Method != http.MethodPost {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return false
	}
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' {
		return false
	}
	var msg struct {
		Method string `json:"method"`
	}
	if err := json.Unmarshal(body, &msg); err != nil {
		return false
	}
	switch mcp.MCPMethod(msg.Method) {
	case mcp.MethodInitialize,
		methodNotificationInitialized,
		mcp.MethodPing,
		mcp.MethodToolsList,
		mcp.MethodPromptsList,
		mcp.MethodResourcesList,
		mcp.MethodResourcesTemplatesList:
		return true
	default:
		return false
	}
}

type discoveryDocument struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Icon        string          `json:"icon"`
	Endpoint    string          `json:"endpoint"`
	Transport   string          `json:"transport"`
	Version     string          `json:"version"`
	Homepage    string          `json:"homepage"`
	Server      discoveryServer `json:"server"`
}

type discoveryServer struct {
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Description string            `json:"description"`
	Homepage    string            `json:"homepage"`
	Endpoints   map[string]string `json:"endpoints"`
}

func writeMCPDiscovery(w http.ResponseWriter, r *http.Request, opts SecurityOptions) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	endpoint := discoveryEndpoint(r, opts)
	version := opts.ServerVersion
	if version == "" {
		version = discoveryVersion
	}
	transport := opts.DiscoveryTransport
	if transport == "" {
		transport = "streamable-http"
	}
	doc := discoveryDocument{
		Name:        discoveryName,
		Description: discoveryDescription,
		Icon:        discoveryIcon,
		Endpoint:    endpoint,
		Transport:   transport,
		Version:     version,
		Homepage:    discoveryHomepage,
		Server: discoveryServer{
			Name:        discoveryServerName,
			Version:     version,
			Description: discoveryDescription,
			Homepage:    discoveryHomepage,
			Endpoints:   map[string]string{transport: endpoint},
		},
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(doc)
}

func discoveryEndpoint(r *http.Request, opts SecurityOptions) string {
	if ep := strings.TrimSpace(opts.DiscoveryEndpoint); ep != "" {
		return strings.TrimRight(ep, "/")
	}
	if ep := strings.TrimSpace(opts.OAuthResource); ep != "" {
		return strings.TrimRight(ep, "/")
	}
	path := opts.EndpointPath
	if path == "" {
		path = "/mcp"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	scheme := "http"
	host := ""
	if r != nil {
		if r.TLS != nil {
			scheme = "https"
		}
		host = r.Host
	}
	return scheme + "://" + host + path
}

func isProtectedResourcePath(path string) bool {
	if path == OAuthProtectedResourcePath {
		return true
	}
	return strings.HasPrefix(path, OAuthProtectedResourcePath+"/")
}

// writeSessionNotFound answers a valid caller whose session ID is unknown,
// idle-expired, lost in a restart, or bound to another caller. The MCP spec
// requires 404 here so the client starts a new session. A 401 would tell the
// client its token is bad, and refreshing the token cannot bring the session
// back, so OAuth clients give up and ask the user to reconnect. Unknown and
// foreign sessions get the same answer, so this is not a session oracle.
func writeSessionNotFound(w http.ResponseWriter) {
	http.Error(w, "session not found", http.StatusNotFound)
}

func writeUnauthorized(w http.ResponseWriter, r *http.Request, opts SecurityOptions) {
	if opts.OAuthValidator != nil && opts.OAuthResource != "" {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(
			`Bearer resource_metadata=%q, scope="mcp:tools", error="invalid_token"`,
			protectedResourceMetadataURLForRequest(opts.OAuthResource, r),
		))
	}
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

// protectedResourceMetadataURLForRequest points a 401 on an alternate MCP
// endpoint (such as /chatgpt) at that endpoint's own RFC 9728 document, so a
// client that checks the advertised resource against the URL it connected to
// finds a match. Requests on the configured resource path, or on the root,
// keep the configured resource's metadata URL.
func protectedResourceMetadataURLForRequest(resource string, r *http.Request) string {
	base := protectedResourceMetadataURL(resource)
	if r == nil {
		return base
	}
	reqPath := resourcePathOnly(r.URL.Path)
	if reqPath == "" || reqPath == resourcePathOnly(resourceURLPath(resource)) {
		return base
	}
	origin := resourceOrigin(resource)
	if origin == "" {
		return base
	}
	return origin + OAuthProtectedResourcePath + reqPath
}

func resourceOrigin(resource string) string {
	resource = strings.TrimSpace(resource)
	i := strings.Index(resource, "://")
	if i < 0 {
		return ""
	}
	rest := resource[i+3:]
	if slash := strings.Index(rest, "/"); slash >= 0 {
		return resource[:i+3+slash]
	}
	return resource
}

func resourceURLPath(resource string) string {
	origin := resourceOrigin(resource)
	if origin == "" {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(resource), origin)
}

func resourcePathOnly(path string) string {
	if path == "" || path == "/" {
		return ""
	}
	return strings.TrimRight(path, "/")
}

func protectedResourceMetadataURL(resource string) string {
	resource = strings.TrimSpace(resource)
	if resource == "" {
		return OAuthProtectedResourcePath
	}
	// RFC 9728: insert the resource path into /.well-known/oauth-protected-resource{path}
	if i := strings.Index(resource, "://"); i >= 0 {
		rest := resource[i+3:]
		slash := strings.Index(rest, "/")
		if slash < 0 {
			return resource + OAuthProtectedResourcePath
		}
		origin := resource[:i+3+slash]
		path := rest[slash:]
		return origin + OAuthProtectedResourcePath + path
	}
	return OAuthProtectedResourcePath
}

func writeProtectedResource(w http.ResponseWriter, resource, issuer, requestPath string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	doc := map[string]any{
		"resource":                 protectedResourceForPath(resource, requestPath),
		"authorization_servers":    []string{issuer},
		"scopes_supported":         []string{"mcp:tools"},
		"bearer_methods_supported": []string{"header"},
	}
	_ = json.NewEncoder(w).Encode(doc)
}

// protectedResourceForPath returns the resource identifier for the RFC 9728
// document at requestPath. The configured resource (for example
// https://mcp.example.com/mcp) is advertised at the base path and at its own
// path suffix. Any other suffix names an alternate endpoint on the same host
// (for example /chatgpt); MCP clients require the advertised resource to equal
// the URL they connected to or its origin, so those documents advertise the
// origin. The authorization server maps the origin onto the configured
// resource, so tokens keep the same audience.
func protectedResourceForPath(resource, requestPath string) string {
	suffix := resourcePathOnly(strings.TrimPrefix(requestPath, OAuthProtectedResourcePath))
	if suffix == "" || suffix == resourcePathOnly(resourceURLPath(resource)) {
		return resource
	}
	if origin := resourceOrigin(resource); origin != "" {
		return origin
	}
	return resource
}

// DefaultAllowedHosts builds host allowlist from listen address.
func DefaultAllowedHosts(addr string) []string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return []string{"localhost", "127.0.0.1", "[::1]"}
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		if port == "" {
			return []string{"localhost", "127.0.0.1", "[::1]"}
		}
		return []string{
			"localhost:" + port,
			"127.0.0.1:" + port,
			"[::1]:" + port,
			"localhost",
			"127.0.0.1",
			"::1",
		}
	}
	return []string{addr, host, net.JoinHostPort(host, port)}
}
