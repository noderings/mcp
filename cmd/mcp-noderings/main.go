package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/mark3labs/mcp-go/server"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/auth/oauth"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
	"github.com/noderings/mcp/internal/httpx"
	mcpserver "github.com/noderings/mcp/internal/mcp"
	"github.com/noderings/mcp/internal/observability"
	"github.com/noderings/mcp/internal/service"
	"github.com/noderings/mcp/tools"
)

var (
	configPath      string
	transport       string
	address         string
	endpointPath    string
	disableWrite    bool
	enabledTools    []string
	orgType         string
	serverAuthToken string
	version         = "0.1.0"
)

func main() {
	if err := newRoot().Execute(); err != nil {
		os.Exit(1)
	}
}

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "mcp-noderings",
		Short: "Noderings Model Context Protocol server",
		RunE:  run,
	}
	root.Flags().StringVarP(&configPath, "config", "c", "", "path to config YAML")
	root.Flags().StringVarP(&transport, "transport", "t", "", "stdio | streamable-http | sse (overrides config)")
	root.Flags().StringVar(&address, "address", "", "HTTP listen address (overrides config)")
	root.Flags().StringVar(&endpointPath, "endpoint-path", "", "MCP HTTP endpoint path (default /mcp)")
	root.Flags().BoolVar(&disableWrite, "disable-write", true, "do not register mutating tools")
	root.Flags().StringSliceVar(&enabledTools, "enabled-tools", nil, "tool categories (comma-separated)")
	root.Flags().StringVar(&orgType, "org-type", config.OrgTypeAuto,
		"organization type whose tools to register: auto (detect from token) | client | provider")
	root.Flags().StringVar(&serverAuthToken, "server-auth-token", "", "HTTP caller bearer token")
	return root
}

func applyFlagOverrides(cmd *cobra.Command, cfg *config.Config) {
	if transport != "" {
		cfg.Transport = transport
	}
	if address != "" {
		cfg.HTTP.Address = address
	}
	if endpointPath != "" {
		cfg.HTTP.EndpointPath = endpointPath
	}
	if cmd.Flags().Changed("disable-write") {
		cfg.Tools.DisableWrite = disableWrite
	}
	if cmd.Flags().Changed("enabled-tools") {
		cfg.Tools.Enabled = enabledTools
	}
	if cmd.Flags().Changed("org-type") {
		cfg.Tools.OrgType = orgType
	}
	if cmd.Flags().Changed("server-auth-token") {
		cfg.HTTP.ServerAuthToken = serverAuthToken
	}
}

func run(cmd *cobra.Command, _ []string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	applyFlagOverrides(cmd, cfg)
	if err := cfg.Validate(); err != nil {
		return err
	}

	log := newLogger(cfg.Transport, cfg.Log)
	if cfg.Backend.Token != "" && cfg.Backend.TokenFile == "" {
		log.Warn().Msg("prefer TOKEN_FILE (mode 0600) over TOKEN so the SA JWT is not in the process environment")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	tokenSrc := auth.NewTokenSource(cfg.Backend.Token, cfg.Backend.TokenFile)
	client, err := backend.Dial(ctx, backend.DialOptions{
		Address:        cfg.Backend.GRPCAddress,
		HTTPURL:        cfg.Backend.HTTPURL,
		TokenSource:    tokenSrc,
		OrganizationID: cfg.Backend.OrganizationID,
		TLSCAFile:      cfg.Backend.TLSCAFile,
		TLSServerName:  cfg.Backend.TLSServerName,
		TLSInsecure:    cfg.Backend.TLSInsecure,
		Timeout:        cfg.Backend.Timeout,
	})
	if err != nil {
		return fmt.Errorf("backend dial: %w", err)
	}
	defer func() { _ = client.Close() }()

	metrics := observability.NewMetrics(nil)
	tp, err := observability.SetupTracing(ctx, observability.TracerConfig{
		Enabled:     cfg.Observability.OTel.Enabled,
		Endpoint:    cfg.Observability.OTel.Endpoint,
		ServiceName: cfg.Observability.OTel.ServiceName,
	})
	if err != nil {
		return fmt.Errorf("otel: %w", err)
	}
	if tp != nil {
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Timeouts.Shutdown)
			defer cancel()
			_ = tp.Shutdown(shutdownCtx)
		}()
	}

	var ready atomic.Bool
	healthCancel := startAuxServers(ctx, cfg, &ready, log, client)
	defer healthCancel()

	oauthMode := cfg.HTTP.IsOAuth() && cfg.IsHTTPTransport()
	var org backend.OrgType
	if oauthMode {
		// Register the full catalog; per-session filter uses token org_type.
		org = backend.OrgTypeUnknown
		metrics.SetOrgType("unknown") // per-session filter; gauge has no oauth label
	} else {
		var err error
		org, err = resolveOrgType(ctx, client, cfg.Tools.OrgType, log, orgDetectBackoff)
		if errors.Is(err, context.Canceled) {
			return nil
		}
		if err != nil {
			return err
		}
		metrics.SetOrgType(org.String())
	}

	svc := service.NewWithOrganization(client, cfg.Backend.OrganizationID)
	mcpOpts := mcpserver.Options{
		Name:               "noderings-mcp",
		Version:            version,
		Logger:             log,
		Metrics:            metrics,
		StdioIdentity:      cfg.Transport == "stdio",
		MaxConcurrentTools: cfg.Limits.MaxConcurrentTools,
		OAuthToolFilter:    oauthMode,
	}
	if tp != nil {
		mcpOpts.Tracer = observability.ToolTracer(tp)
	}
	mcpSrv := mcpserver.NewServer(mcpOpts)
	registerMCPTools(mcpSrv, svc, cfg, org, oauthMode, log)

	var chatSrv *server.MCPServer
	if cfg.IsHTTPTransport() {
		chatOpts := mcpOpts
		chatOpts.OmitPaidCreate = true
		chatSrv = mcpserver.NewServer(chatOpts)
		registerMCPTools(chatSrv, svc, cfg, org, oauthMode, zerolog.Nop())
		log.Info().Str("path", config.ChatGPTEndpointPath).Msg("registered ChatGPT endpoint without paid-create tools")
	}

	ready.Store(true)

	log.Info().
		Str("transport", cfg.Transport).
		Str("version", version).
		Msg("starting mcp-noderings")

	switch cfg.Transport {
	case "stdio":
		return serveStdio(ctx, mcpSrv)
	case "streamable-http":
		return serveHTTP(ctx, cfg, mcpSrv, chatSrv, log, true, &ready)
	case "sse":
		return serveHTTP(ctx, cfg, mcpSrv, chatSrv, log, false, &ready)
	default:
		return fmt.Errorf("unknown transport %q", cfg.Transport)
	}
}

func newLogger(transportName string, logCfg config.LogConfig) zerolog.Logger {
	level, err := zerolog.ParseLevel(logCfg.Level)
	if err != nil {
		level = zerolog.InfoLevel
	}
	w := logWriter(transportName, logCfg, logOutput(transportName))
	return zerolog.New(w).Level(level).With().Timestamp().Logger()
}

func logWriter(transportName string, logCfg config.LogConfig, out io.Writer) io.Writer {
	if transportName == "stdio" {
		return zerolog.ConsoleWriter{Out: out, NoColor: logCfg.NoColor, TimeFormat: time.RFC3339}
	}
	return out
}

func logOutput(transportName string) io.Writer {
	if transportName == "stdio" {
		return os.Stderr
	}
	return os.Stdout
}

func serveStdio(ctx context.Context, mcpSrv *server.MCPServer) error {
	return serveStdioIO(ctx, mcpSrv, os.Stdin, os.Stdout)
}

func serveStdioIO(ctx context.Context, mcpSrv *server.MCPServer, in io.Reader, out io.Writer) error {
	err := server.NewStdioServer(mcpSrv).Listen(ctx, in, out)
	if err != nil && !isBenignStdioExit(err) {
		return err
	}
	return nil
}

func isBenignStdioExit(err error) bool {
	if err == nil {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "EOF") || strings.Contains(msg, "closed")
}

func registerMCPTools(mcpSrv *server.MCPServer, svc *service.Service, cfg *config.Config, org backend.OrgType, oauthMode bool, log zerolog.Logger) {
	if oauthMode {
		tools.RegisterAll(mcpSrv, svc, cfg)
		log.Info().Msg("registered all enabled tools for oauth session filtering")
		return
	}
	if skipped := tools.Register(mcpSrv, svc, cfg, org); len(skipped) > 0 {
		level := zerolog.InfoLevel
		if !org.Known() {
			level = zerolog.WarnLevel
		}
		log.WithLevel(level).
			Str("org_type", org.String()).
			Strs("skipped_groups", skipped).
			Msg("enabled tool groups not registered for this organization type")
	}
}

func mcpTransportHandler(cfg *config.Config, mcpSrv *server.MCPServer, endpointPath string, streamable bool) http.Handler {
	if streamable {
		opts := []server.StreamableHTTPOption{
			server.WithEndpointPath(endpointPath),
		}
		if cfg.Session.IdleTimeout > 0 {
			opts = append(opts, server.WithSessionIdleTTL(cfg.Session.IdleTimeout))
		}
		return server.NewStreamableHTTPServer(mcpSrv, opts...)
	}
	return server.NewSSEServer(mcpSrv,
		server.WithSSEEndpoint(endpointPath),
		server.WithMessageEndpoint(endpointPath+"/message"),
	)
}

func newMCPHTTPHandler(cfg *config.Config, mcpSrv *server.MCPServer, log zerolog.Logger, streamable bool) (http.Handler, error) {
	return newMCPHTTPHandlerWithSessions(cfg, mcpSrv, nil, log, streamable, nil)
}

func newMCPHTTPHandlerWithSessions(cfg *config.Config, mcpSrv, chatSrv *server.MCPServer, log zerolog.Logger, streamable bool, sessions *httpx.SessionBinder) (http.Handler, error) {
	handler := mcpTransportHandler(cfg, mcpSrv, cfg.HTTP.EndpointPath, streamable)
	if chatSrv != nil {
		mux := http.NewServeMux()
		mux.Handle(cfg.HTTP.EndpointPath, handler)
		mux.Handle(config.ChatGPTEndpointPath, mcpTransportHandler(cfg, chatSrv, config.ChatGPTEndpointPath, streamable))
		handler = mux
	}

	hosts := cfg.HTTP.AllowedHosts
	if len(hosts) == 0 {
		hosts = httpx.DefaultAllowedHosts(cfg.HTTP.Address)
	}
	if sessions == nil {
		sessions = httpx.NewSessionBinder(0)
	}
	transportName := "streamable-http"
	if !streamable {
		transportName = "sse"
	}
	opts := httpx.SecurityOptions{
		AllowedHosts:       hosts,
		AllowedOrigins:     cfg.HTTP.AllowedOrigins,
		RejectTokens:       auth.NewTokenSource(cfg.Backend.Token, cfg.Backend.TokenFile),
		DiscoveryEndpoint:  cfg.HTTP.OAuth.Resource,
		EndpointPath:       cfg.HTTP.EndpointPath,
		ServerVersion:      version,
		DiscoveryTransport: transportName,
		RequireAuth:        true,
		MinTokenLen:        auth.MinCallerTokenLen,
		MaxBodyBytes:       cfg.Limits.MaxBodyBytes,
		Sessions:           sessions,
		Logger:             log,
		RequestsPerSecond:  cfg.Limits.HTTPRequestsPerSecond,
		Burst:              cfg.Limits.HTTPBurst,
	}
	if cfg.HTTP.IsOAuth() {
		v, err := oauth.NewValidator(oauth.Config{
			Issuer:                 cfg.HTTP.OAuth.Issuer,
			Resource:               cfg.HTTP.OAuth.Resource,
			JWKSURL:                cfg.HTTP.OAuth.JWKSURL,
			JWKSInsecureSkipVerify: cfg.HTTP.OAuth.JWKSInsecureSkipVerify,
		})
		if err != nil {
			return nil, fmt.Errorf("oauth validator: %w", err)
		}
		opts.OAuthValidator = v
		opts.OAuthIssuer = cfg.HTTP.OAuth.Issuer
		opts.OAuthResource = cfg.HTTP.OAuth.Resource
		opts.AllowAnonymousDiscovery = cfg.HTTP.OAuth.AllowAnonymousDiscovery
		opts.MinTokenLen = 0
	} else {
		opts.CallerToken = auth.NewTokenSource(cfg.HTTP.ServerAuthToken, cfg.HTTP.ServerAuthTokenFile)
	}
	return httpx.Wrap(handler, opts), nil
}

func serveHTTP(ctx context.Context, cfg *config.Config, mcpSrv, chatSrv *server.MCPServer, log zerolog.Logger, streamable bool, ready *atomic.Bool) error {
	sessions := httpx.NewSessionBinder(cfg.Session.IdleTimeout)
	defer sessions.Close()
	handler, err := newMCPHTTPHandlerWithSessions(cfg, mcpSrv, chatSrv, log, streamable, sessions)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTP.Address,
		Handler:           handler,
		ReadTimeout:       cfg.Timeouts.Read,
		WriteTimeout:      cfg.Timeouts.Write,
		IdleTimeout:       cfg.Timeouts.Idle,
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    cfg.Limits.MaxHeaderBytes,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info().Str("address", cfg.HTTP.Address).Str("path", cfg.HTTP.EndpointPath).Str("chatgpt_path", config.ChatGPTEndpointPath).Msg("listening")
		var err error
		if cfg.HTTP.TLSCertFile != "" && cfg.HTTP.TLSKeyFile != "" {
			err = srv.ListenAndServeTLS(cfg.HTTP.TLSCertFile, cfg.HTTP.TLSKeyFile)
		} else {
			err = srv.ListenAndServe()
		}
		if err != nil && err != http.ErrServerClosed {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		if ready != nil {
			ready.Store(false)
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Timeouts.Shutdown)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		return err
	}
}

func startAuxServers(_ context.Context, cfg *config.Config, ready *atomic.Bool, log zerolog.Logger, client backend.Client) context.CancelFunc {
	// Independent of the process signal ctx so /healthz stays up while MCP drains.
	auxCtx, cancel := context.WithCancel(context.Background())
	var servers []*http.Server

	if addr := cfg.Observability.HealthzAddress; addr != "" {
		mux := http.NewServeMux()
		mux.Handle("/healthz", httpx.Healthz(ready))
		mux.Handle("/readyz", httpx.Readyz(ready, backendReadyCheck(cfg, client, log)))
		srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
		servers = append(servers, srv)
		go func() {
			log.Info().Str("address", addr).Msg("healthz listening")
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Error().Err(err).Msg("healthz server error")
			}
		}()
	}

	if addr := cfg.Observability.MetricsAddress; addr != "" {
		mux := http.NewServeMux()
		mux.Handle("/metrics", observability.Handler(nil))
		srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
		servers = append(servers, srv)
		go func() {
			log.Info().Str("address", addr).Msg("metrics listening")
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Error().Err(err).Msg("metrics server error")
			}
		}()
	}

	go func() { //nolint:gosec // G118: shutdown runs after auxCtx is cancelled, so it needs a fresh context
		<-auxCtx.Done()
		for _, srv := range servers {
			shutdownCtx, c := context.WithTimeout(context.Background(), 5*time.Second)
			_ = srv.Shutdown(shutdownCtx)
			c()
		}
	}()
	return cancel
}

func backendReadyCheck(cfg *config.Config, client backend.Client, log zerolog.Logger) func(context.Context) error {
	if cfg == nil || !cfg.Health.BackendCheck {
		return nil
	}
	return func(ctx context.Context) error {
		if client == nil {
			log.Warn().Msg("backend health check failed")
			return fmt.Errorf("backend unavailable")
		}
		if err := client.HealthCheck(ctx); err != nil {
			log.Warn().Str("error", observability.Redact(err.Error())).Msg("backend health check failed")
			return err
		}
		return nil
	}
}
