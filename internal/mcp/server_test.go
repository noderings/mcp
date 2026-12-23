package mcpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	otelcodes "go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	noderingsmcp "github.com/noderings/mcp"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
	mcpserver "github.com/noderings/mcp/internal/mcp"
	"github.com/noderings/mcp/internal/mcp/toolerr"
	"github.com/noderings/mcp/internal/observability"
	"github.com/noderings/mcp/internal/service"
	"github.com/noderings/mcp/tools"
)

func TestInitialize(t *testing.T) {
	c := newInProcessClient(t, &backend.Fake{}, []string{"identity"})
	ctx := context.Background()

	initReq := mcp.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcp.Implementation{Name: "test-client", Version: "0.0.1"}

	result, err := c.Initialize(ctx, initReq)
	require.NoError(t, err)
	require.Equal(t, "noderings-mcp", result.ServerInfo.Name)
	require.Equal(t, "0.1.0", result.ServerInfo.Version)
	require.NotEmpty(t, result.ProtocolVersion)
	require.NotNil(t, result.Capabilities.Tools)
}

func TestCallToolUnauthenticated(t *testing.T) {
	c := newInProcessClientOpts(t, &backend.Fake{
		Err: status.Error(codes.Internal, "backend must not run"),
	}, []string{"identity"}, mcpserver.Options{
		Name:    "noderings-mcp",
		Version: "0.1.0",
		Logger:  zerolog.Nop(),
	})
	ctx := initializeClient(t, c)

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "get_identity"},
	})
	require.NoError(t, err)
	te := parseToolError(t, res)
	require.Equal(t, toolerr.CodeUnauthenticated, te.Code)
	require.NotContains(t, te.Message, "backend must not run")
}

func TestCallToolSuccess(t *testing.T) {
	org := backend.OrganizationSummary{ID: "11111111-1111-1111-1111-111111111111", Name: "acme"}
	c := newInProcessClient(t, &backend.Fake{
		Identity: &backend.Identity{UserID: "sa-1", IsService: true},
		Orgs:     []backend.OrganizationSummary{org},
	}, []string{"identity"})
	ctx := initializeClient(t, c)

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "get_identity"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	var ident backend.Identity
	require.NoError(t, json.Unmarshal([]byte(toolText(t, res)), &ident))
	require.Equal(t, "sa-1", ident.UserID)
	require.True(t, ident.IsService)

	res, err = c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "list_organizations"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	var listed struct {
		Items []backend.OrganizationSummary `json:"items"`
	}
	require.NoError(t, json.Unmarshal([]byte(toolText(t, res)), &listed))
	require.Equal(t, []backend.OrganizationSummary{org}, listed.Items)
}

func TestCallToolBadArgsInvalid(t *testing.T) {
	c := newInProcessClient(t, &backend.Fake{
		Err: status.Error(codes.Internal, "backend must not run"),
	}, []string{"identity"})
	ctx := initializeClient(t, c)

	cases := []struct {
		name string
		args any
	}{
		{"missing", map[string]any{}},
		{"not_uuid", map[string]any{"id": "not-a-uuid"}},
		{"wrong_type", map[string]any{"id": 123}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := c.CallTool(ctx, mcp.CallToolRequest{
				Params: mcp.CallToolParams{Name: "get_organization", Arguments: tc.args},
			})
			require.NoError(t, err)
			te := parseToolError(t, res)
			require.Equal(t, toolerr.CodeInvalid, te.Code)
			require.NotContains(t, te.Message, "backend must not run")
			require.NotContains(t, toolText(t, res), "Bearer")
		})
	}
}

func TestCallToolGetVirtualMachineUnlisted(t *testing.T) {
	fake := &backend.Fake{}
	c := newInProcessClient(t, fake, []string{"vms"})
	ctx := initializeClient(t, c)

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "get_virtual_machine",
			Arguments: map[string]any{"id": "11111111-1111-1111-1111-111111111111"},
		},
	})
	require.NoError(t, err)
	te := parseToolError(t, res)
	require.Equal(t, toolerr.CodeNotFound, te.Code)
	require.Equal(t, 0, fake.GetVirtualMachineCalls)
}

func TestCallToolGetOrganizationMembership(t *testing.T) {
	fake := &backend.Fake{}
	c := newInProcessClient(t, fake, []string{"identity"})
	ctx := initializeClient(t, c)

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "get_organization",
			Arguments: map[string]any{"id": "11111111-1111-1111-1111-111111111111"},
		},
	})
	require.NoError(t, err)
	te := parseToolError(t, res)
	require.Equal(t, toolerr.CodeNotFound, te.Code)
	require.Equal(t, 0, fake.GetOrganizationCalls)
}

func TestCallToolForbidden(t *testing.T) {
	detail := "permission denied for user secret-sa"
	c := newInProcessClient(t, &backend.Fake{
		Err: status.Error(codes.PermissionDenied, detail),
	}, []string{"identity"})
	ctx := initializeClient(t, c)

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "list_organizations"},
	})
	require.NoError(t, err)
	te := parseToolError(t, res)
	require.Equal(t, toolerr.CodeForbidden, te.Code)
	require.NotContains(t, te.Message, detail)
	require.NotContains(t, te.Hint, detail)
	require.NotContains(t, toolText(t, res), detail)
	require.NotContains(t, toolText(t, res), "Bearer")
}

func TestToolCallLogsAtInfo(t *testing.T) {
	var buf bytes.Buffer
	log := zerolog.New(&buf).Level(zerolog.InfoLevel)
	c := newInProcessClientOpts(t, &backend.Fake{}, []string{"identity"}, mcpserver.Options{
		Name:          "noderings-mcp",
		Version:       "0.1.0",
		Logger:        log,
		StdioIdentity: true,
	})
	ctx := initializeClient(t, c)

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "get_organization",
			Arguments: map[string]any{"id": "not-a-uuid"},
		},
	})
	require.NoError(t, err)
	require.True(t, res.IsError)
	out := buf.String()
	require.Contains(t, out, `"tool":"get_organization"`)
	require.Contains(t, out, `"status":"error"`)
	require.Contains(t, out, `"error_class":"invalid"`)
	require.NotContains(t, out, "Bearer")
}

type holdOut struct {
	OK bool `json:"ok"`
}

func TestMaxConcurrentTools(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := mcpserver.NewServer(mcpserver.Options{
		Name:               "noderings-mcp",
		Version:            "0.1.0",
		Logger:             zerolog.Nop(),
		StdioIdentity:      true,
		MaxConcurrentTools: 1,
	})
	noderingsmcp.MustTool("hold", "Block until released (test-only).",
		func(_ context.Context, _ struct{}) (holdOut, error) {
			started <- struct{}{}
			<-release
			return holdOut{OK: true}, nil
		},
		nil,
	).Register(srv)

	c1, err := client.NewInProcessClient(srv)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c1.Close() })
	c2, err := client.NewInProcessClient(srv)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c2.Close() })
	ctx1 := initializeClient(t, c1)
	ctx2 := initializeClient(t, c2)

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c1.CallTool(ctx1, mcp.CallToolRequest{
			Params: mcp.CallToolParams{Name: "hold"},
		})
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first tool did not start")
	}

	res, err := c2.CallTool(ctx2, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "hold"},
	})
	require.NoError(t, err)
	te := parseToolError(t, res)
	require.Equal(t, toolerr.CodeBackend, te.Code)
	require.Contains(t, te.Message, "concurrent")

	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("first tool did not finish")
	}
}

func newInProcessClient(t *testing.T, fake *backend.Fake, enabled []string) *client.Client {
	t.Helper()
	return newInProcessClientOpts(t, fake, enabled, mcpserver.Options{
		Name:          "noderings-mcp",
		Version:       "0.1.0",
		Logger:        zerolog.Nop(),
		StdioIdentity: true,
	})
}

func newInProcessClientOpts(t *testing.T, fake *backend.Fake, enabled []string, opts mcpserver.Options) *client.Client {
	t.Helper()
	cfg := config.Default()
	cfg.Tools.Enabled = enabled

	srv := mcpserver.NewServer(opts)
	tools.Register(srv, service.New(fake), &cfg, backend.OrgTypeClient)

	c, err := client.NewInProcessClient(srv)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	require.NoError(t, c.Start(context.Background()))
	return c
}

func initializeClient(t *testing.T, c *client.Client) context.Context {
	t.Helper()
	ctx := context.Background()
	req := mcp.InitializeRequest{}
	req.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	req.Params.ClientInfo = mcp.Implementation{Name: "test-client", Version: "0.0.1"}
	_, err := c.Initialize(ctx, req)
	require.NoError(t, err)
	return ctx
}

func toolText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	require.NotNil(t, res)
	require.NotEmpty(t, res.Content)
	text := mcp.GetTextFromContent(res.Content[0])
	require.NotEmpty(t, text)
	return text
}

func parseToolError(t *testing.T, res *mcp.CallToolResult) toolerr.Error {
	t.Helper()
	require.True(t, res.IsError)
	var te toolerr.Error
	require.NoError(t, json.Unmarshal([]byte(toolText(t, res)), &te))
	return te
}

func TestToolCallRecordsDurationHistogram(t *testing.T) {
	reg := prometheus.NewRegistry()
	metrics := observability.NewMetrics(reg)
	c := newInProcessClientOpts(t, &backend.Fake{
		Identity: &backend.Identity{UserID: "sa-1", IsService: true},
	}, []string{"identity"}, mcpserver.Options{
		Name:          "noderings-mcp",
		Version:       "0.1.0",
		Logger:        zerolog.Nop(),
		Metrics:       metrics,
		StdioIdentity: true,
	})
	ctx := initializeClient(t, c)

	_, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "get_identity"},
	})
	require.NoError(t, err)

	rr := httptest.NewRecorder()
	observability.Handler(reg).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	body := rr.Body.String()
	require.Contains(t, body, "noderings_mcp_tool_duration_seconds")
	require.Contains(t, body, "noderings_mcp_tool_calls_total")
	require.Contains(t, body, `tool="get_identity"`)
	require.Contains(t, body, `status="ok"`)
	require.NotContains(t, body, "Bearer")
}

func TestToolCallSpanOmitsSecretsAndKeepsMetrics(t *testing.T) {
	const secret = "super-secret-caller-token"
	reg := prometheus.NewRegistry()
	metrics := observability.NewMetrics(reg)
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })

	c := newInProcessClientOpts(t, &backend.Fake{
		Identity: &backend.Identity{UserID: "sa-1", IsService: true},
	}, []string{"catalog"}, mcpserver.Options{
		Name:          "noderings-mcp",
		Version:       "0.1.0",
		Logger:        zerolog.Nop(),
		Metrics:       metrics,
		Tracer:        observability.ToolTracer(tp),
		StdioIdentity: true,
	})
	ctx := initializeClient(t, c)

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "list_marketplace_offerings",
			Arguments: map[string]any{"query": "Bearer " + secret},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	ended := sr.Ended()
	require.NotEmpty(t, ended)
	var toolSpan sdktrace.ReadOnlySpan
	for _, s := range ended {
		if s.Name() == "list_marketplace_offerings" {
			toolSpan = s
			break
		}
	}
	require.NotNil(t, toolSpan)
	for _, a := range toolSpan.Attributes() {
		v := a.Value.AsString()
		require.NotContains(t, v, secret)
		require.NotContains(t, v, "Bearer")
		require.NotContains(t, string(a.Key), "authorization")
		require.NotContains(t, string(a.Key), "cookie")
		require.NotContains(t, string(a.Key), "token")
		require.NotContains(t, v, "Authorization")
	}

	rr := httptest.NewRecorder()
	observability.Handler(reg).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	body := rr.Body.String()
	require.Contains(t, body, "noderings_mcp_tool_calls_total")
	require.Contains(t, body, `tool="list_marketplace_offerings"`)
	require.Contains(t, body, `status="ok"`)
	require.NotContains(t, body, "Bearer")
}

func TestToolCallLogsOmitSecrets(t *testing.T) {
	const secret = "super-secret-caller-token"
	var buf bytes.Buffer
	log := zerolog.New(&buf).Level(zerolog.DebugLevel)
	c := newInProcessClientOpts(t, &backend.Fake{}, []string{"catalog"}, mcpserver.Options{
		Name:          "noderings-mcp",
		Version:       "0.1.0",
		Logger:        log,
		StdioIdentity: true,
	})
	ctx := initializeClient(t, c)

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "list_marketplace_offerings",
			Arguments: map[string]any{"query": "Bearer " + secret},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	logs := buf.String()
	require.NotContains(t, logs, secret)
	require.NotContains(t, logs, "Bearer")
	require.NotContains(t, logs, "Authorization")
	require.Contains(t, logs, "list_marketplace_offerings")
}

func TestToolCallLogsHashSessionID(t *testing.T) {
	const raw = "raw-mcp-session-id"
	var buf bytes.Buffer
	log := zerolog.New(&buf).Level(zerolog.InfoLevel)
	c := newInProcessClientOpts(t, &backend.Fake{}, []string{"catalog"}, mcpserver.Options{
		Name:          "noderings-mcp",
		Version:       "0.1.0",
		Logger:        log,
		StdioIdentity: true,
	})
	ctx := observability.WithRequestMeta(initializeClient(t, c), observability.RequestMeta{
		RequestID: "req-1",
		SessionID: raw,
	})

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "list_marketplace_offerings",
			Arguments: map[string]any{"query": "vps"},
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	logs := buf.String()
	require.NotContains(t, logs, raw)
	require.Contains(t, logs, "req-1")
	require.Contains(t, logs, observability.HashID(raw))
}

func TestToolCallSpanRecordsErrorClassOnly(t *testing.T) {
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })

	c := newInProcessClientOpts(t, &backend.Fake{
		Err: status.Error(codes.Internal, "backend must not run Bearer leaked"),
	}, []string{"identity"}, mcpserver.Options{
		Name:          "noderings-mcp",
		Version:       "0.1.0",
		Logger:        zerolog.Nop(),
		Tracer:        observability.ToolTracer(tp),
		StdioIdentity: true,
	})
	ctx := initializeClient(t, c)

	res, err := c.CallTool(ctx, mcp.CallToolRequest{
		Params: mcp.CallToolParams{Name: "get_organization", Arguments: map[string]any{"id": "not-a-uuid"}},
	})
	require.NoError(t, err)
	te := parseToolError(t, res)
	require.Equal(t, toolerr.CodeInvalid, te.Code)

	var toolSpan sdktrace.ReadOnlySpan
	for _, s := range sr.Ended() {
		if s.Name() == "get_organization" {
			toolSpan = s
			break
		}
	}
	require.NotNil(t, toolSpan)
	got := map[string]string{}
	for _, a := range toolSpan.Attributes() {
		got[string(a.Key)] = a.Value.AsString()
		require.NotContains(t, a.Value.AsString(), "Bearer")
		require.NotContains(t, a.Value.AsString(), "leaked")
		require.NotContains(t, a.Value.AsString(), "not-a-uuid")
	}
	require.Equal(t, "error", got["mcp.tool.status"])
	require.Equal(t, "invalid", got["mcp.tool.error_code"])
	require.Equal(t, otelcodes.Error, toolSpan.Status().Code)
	require.Equal(t, "invalid", toolSpan.Status().Description)
}
