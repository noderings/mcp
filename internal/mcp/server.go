package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/mcp/toolerr"
	"github.com/noderings/mcp/internal/observability"
	"github.com/noderings/mcp/tools"
)

// Options configure the MCP protocol server.
type Options struct {
	Name    string
	Version string
	Logger  zerolog.Logger
	Metrics *observability.Metrics
	// Tracer records tool spans. Nil uses a no-op tracer; Prometheus metrics still apply.
	Tracer trace.Tracer
	// StdioIdentity injects process-local identity when HTTP auth did not.
	StdioIdentity bool
	// MaxConcurrentTools caps overlapping tool handlers (0 = unlimited).
	MaxConcurrentTools int
	// OAuthToolFilter filters tools/list and tools/call by the token org_type.
	// A request with no identity lists the full catalog. Any other identity
	// is filtered as an unknown organization.
	OAuthToolFilter bool
	// OmitPaidCreate hides tools that start a new billed purchase, for the
	// ChatGPT directory endpoint. /mcp is unchanged when this is false.
	OmitPaidCreate bool
}

// NewServer builds an mcp-go server with recovery and tool metrics hooks.
func NewServer(opts Options) *server.MCPServer {
	if opts.Name == "" {
		opts.Name = "noderings-mcp"
	}
	if opts.Version == "" {
		opts.Version = "0.1.0"
	}

	var mu sync.Mutex
	toolStart := make(map[string]time.Time)

	hooks := &server.Hooks{}
	hooks.AddBeforeCallTool(func(ctx context.Context, id any, message *mcp.CallToolRequest) {
		if message == nil {
			return
		}
		key := fmt.Sprintf("%v:%s", id, message.Params.Name)
		mu.Lock()
		toolStart[key] = time.Now()
		mu.Unlock()
	})
	hooks.AddAfterCallTool(func(ctx context.Context, id any, message *mcp.CallToolRequest, result any) {
		name := "unknown"
		if message != nil {
			name = message.Params.Name
		}
		status := "ok"
		if res, ok := result.(*mcp.CallToolResult); ok && res != nil && res.IsError {
			status = "error"
		}
		key := fmt.Sprintf("%v:%s", id, name)
		mu.Lock()
		start, ok := toolStart[key]
		if ok {
			delete(toolStart, key)
		}
		mu.Unlock()
		dur := time.Duration(0)
		if ok {
			dur = time.Since(start)
		}
		if opts.Metrics != nil {
			opts.Metrics.IncToolCall(name, status)
			opts.Metrics.ObserveToolDuration(name, status, dur)
		}
		ev := opts.Logger.Info().
			Str("tool", name).
			Str("status", status).
			Dur("took", dur)
		if res, ok := result.(*mcp.CallToolResult); ok {
			if code := toolResultErrorCode(res); code != "" {
				ev = ev.Str("error_class", code)
			}
		}
		meta := observability.RequestMetaFrom(ctx)
		if meta.RequestID != "" {
			ev = ev.Str("request_id", meta.RequestID)
		}
		if sid := observability.HashID(meta.SessionID); sid != "" {
			ev = ev.Str("session_id", sid)
		}
		ev.Msg("tool call")
	})
	hooks.AddOnError(func(ctx context.Context, id any, method mcp.MCPMethod, message any, err error) {
		ev := opts.Logger.Error().Str("method", string(method))
		if err != nil {
			ev = ev.Str("error", observability.Redact(err.Error()))
		}
		ev.Msg("mcp error")
	})

	// mcp-go applies middlewares in reverse append order (first appended is
	// outermost). We need: tracing → concurrency → stdio inject → require identity → handler.
	serverOpts := []server.ServerOption{
		server.WithRecovery(),
		server.WithHooks(hooks),
		server.WithToolCapabilities(true),
		// No prompts or resources are registered. The capabilities are on so
		// prompts/list, resources/list, and resources/templates/list answer
		// with an empty list instead of "method not found". Directory health
		// checks call those methods after initialize.
		server.WithPromptCapabilities(false),
		server.WithResourceCapabilities(false, false),
	}
	if opts.Tracer != nil {
		serverOpts = append(serverOpts, server.WithToolHandlerMiddleware(tracingMiddleware(opts.Tracer)))
	}
	if opts.MaxConcurrentTools > 0 {
		serverOpts = append(serverOpts, server.WithToolHandlerMiddleware(concurrencyLimitMiddleware(opts.MaxConcurrentTools)))
	}
	if opts.StdioIdentity {
		serverOpts = append(serverOpts, server.WithToolHandlerMiddleware(stdioIdentityMiddleware))
	}
	serverOpts = append(serverOpts, server.WithToolHandlerMiddleware(requireIdentityMiddleware))
	if opts.OAuthToolFilter || opts.OmitPaidCreate {
		serverOpts = append(serverOpts, server.WithToolFilter(composeToolFilter(opts)))
	}
	if opts.OAuthToolFilter {
		serverOpts = append(serverOpts, server.WithToolHandlerMiddleware(oauthToolCallGuard))
	}
	if opts.OmitPaidCreate {
		serverOpts = append(serverOpts, server.WithToolHandlerMiddleware(paidCreateCallGuard))
	}

	return server.NewMCPServer(opts.Name, opts.Version, serverOpts...)
}

func oauthOrgFromContext(ctx context.Context) backend.OrgType {
	id, err := auth.FromContext(ctx)
	if err != nil || id.Source != "oauth" {
		return backend.OrgTypeUnknown
	}
	ot, err := backend.ParseOrgType(id.OrgType)
	if err != nil {
		return backend.OrgTypeUnknown
	}
	return ot
}

func composeToolFilter(opts Options) func(context.Context, []mcp.Tool) []mcp.Tool {
	return func(ctx context.Context, toolsList []mcp.Tool) []mcp.Tool {
		if opts.OAuthToolFilter {
			toolsList = oauthToolFilter(ctx, toolsList)
		}
		if opts.OmitPaidCreate {
			toolsList = omitPaidCreate(toolsList)
		}
		return toolsList
	}
}

func omitPaidCreate(toolsList []mcp.Tool) []mcp.Tool {
	out := make([]mcp.Tool, 0, len(toolsList))
	for _, t := range toolsList {
		if tools.IsPaidCreate(t.Name) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func oauthToolFilter(ctx context.Context, toolsList []mcp.Tool) []mcp.Tool {
	id, err := auth.FromContext(ctx)
	if err != nil {
		// Catalog discovery has no verified organization. Advertise every
		// registered tool. tools/call still requires OAuth, and the audience
		// guard below still refuses a call the token's org cannot make.
		return toolsList
	}
	org := backend.OrgTypeUnknown
	if id.Source == "oauth" {
		org = oauthOrgFromContext(ctx)
	}
	out := make([]mcp.Tool, 0, len(toolsList))
	for _, t := range toolsList {
		aud, ok := tools.ToolAudience(t.Name)
		if ok && aud.Allows(org) {
			out = append(out, t)
		}
	}
	return out
}

func oauthToolCallGuard(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		org := oauthOrgFromContext(ctx)
		aud, ok := tools.ToolAudience(req.Params.Name)
		if !ok || !aud.Allows(org) {
			return toolerr.Result(toolerr.New(toolerr.CodeForbidden, "tool not available for this organization", "")), nil
		}
		return next(ctx, req)
	}
}

func paidCreateCallGuard(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if tools.IsPaidCreate(req.Params.Name) {
			return toolerr.Result(toolerr.New(toolerr.CodeForbidden, "tool not available on this endpoint", "")), nil
		}
		return next(ctx, req)
	}
}

func tracingMiddleware(tr trace.Tracer) server.ToolHandlerMiddleware {
	return func(next server.ToolHandlerFunc) server.ToolHandlerFunc {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name := req.Params.Name
			if name == "" {
				name = "unknown"
			}
			ctx, span := tr.Start(ctx, name)
			defer span.End()

			res, err := next(ctx, req)
			status := "ok"
			errCode := ""
			if err != nil {
				status = "error"
				errCode = string(toolerr.Map(err).Code)
			} else if code := toolResultErrorCode(res); code != "" {
				status = "error"
				errCode = code
			}
			span.SetAttributes(observability.ToolSpanAttrs(name, status, errCode, observability.RequestMetaFrom(ctx))...)
			if status == "error" {
				// Status description is the sanitized class only — never the raw error.
				span.SetStatus(codes.Error, errCode)
			}
			return res, err
		}
	}
}

func toolResultErrorCode(res *mcp.CallToolResult) string {
	if res == nil || !res.IsError || len(res.Content) == 0 {
		return ""
	}
	text := mcp.GetTextFromContent(res.Content[0])
	var te toolerr.Error
	if json.Unmarshal([]byte(text), &te) != nil || te.Code == "" {
		return ""
	}
	return string(te.Code)
}

func concurrencyLimitMiddleware(limit int) server.ToolHandlerMiddleware {
	sem := make(chan struct{}, limit)
	return func(next server.ToolHandlerFunc) server.ToolHandlerFunc {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
				return next(ctx, req)
			case <-ctx.Done():
				return toolerr.Result(toolerr.New(toolerr.CodeBackend, "request cancelled", "")), nil
			default:
				return toolerr.Result(toolerr.New(toolerr.CodeBackend, "too many concurrent tools", "retry later")), nil
			}
		}
	}
}

func stdioIdentityMiddleware(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if _, err := auth.FromContext(ctx); err != nil {
			ctx = auth.WithIdentity(ctx, auth.Identity{Subject: "stdio", Source: "stdio"})
		}
		return next(ctx, req)
	}
}

func requireIdentityMiddleware(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if _, err := auth.FromContext(ctx); err != nil {
			return toolerr.Result(toolerr.New(toolerr.CodeUnauthenticated, "authentication required", "")), nil //nolint:nilerr // the failure goes back to the client as a tool result, not as a Go error
		}
		return next(ctx, req)
	}
}
