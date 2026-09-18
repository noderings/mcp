package observability

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

const defaultServiceName = "noderings-mcp"

// TracerConfig is the tracing subset of observability config.
type TracerConfig struct {
	Enabled     bool
	Endpoint    string
	ServiceName string
}

// SetupTracing builds an OTLP HTTP TracerProvider when enabled.
// Prometheus metrics are unchanged. Disabled returns (nil, nil).
func SetupTracing(ctx context.Context, cfg TracerConfig) (*sdktrace.TracerProvider, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	opts, err := otlpHTTPOptions(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	exp, err := otlptracehttp.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("otel otlp http exporter: %w", err)
	}
	name := strings.TrimSpace(cfg.ServiceName)
	if name == "" {
		name = defaultServiceName
	}
	res, err := resource.New(ctx,
		resource.WithAttributes(attribute.String("service.name", name)),
	)
	if err != nil {
		return nil, fmt.Errorf("otel resource: %w", err)
	}
	return sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
	), nil
}

func otlpHTTPOptions(endpoint string) ([]otlptracehttp.Option, error) {
	raw := strings.TrimSpace(endpoint)
	if raw == "" {
		return nil, fmt.Errorf("otel endpoint is required")
	}
	host := raw
	insecure := true
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("otel endpoint: %w", err)
		}
		if u.User != nil {
			return nil, fmt.Errorf("otel endpoint must not contain userinfo")
		}
		host = u.Host
		insecure = u.Scheme != "https"
	}
	opts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(host)}
	if insecure {
		opts = append(opts, otlptracehttp.WithInsecure())
	}
	return opts, nil
}

// ToolTracer returns a tracer for tool spans, or a no-op tracer when tp is nil.
func ToolTracer(tp trace.TracerProvider) trace.Tracer {
	if tp == nil {
		return noop.NewTracerProvider().Tracer("github.com/noderings/mcp")
	}
	return tp.Tracer("github.com/noderings/mcp")
}

// ToolSpanAttrs is the allowlist of attributes recorded on tool spans.
// Do not add arguments, Authorization, tokens, or cookies.
func ToolSpanAttrs(tool, status, errCode string, meta RequestMeta) []attribute.KeyValue {
	tool, status = metricLabels(tool, status)
	attrs := []attribute.KeyValue{
		attribute.String("mcp.tool", tool),
		attribute.String("mcp.tool.status", status),
	}
	if errCode != "" {
		attrs = append(attrs, attribute.String("mcp.tool.error_code", errCode))
	}
	if meta.RequestID != "" {
		attrs = append(attrs, attribute.String("mcp.request_id", meta.RequestID))
	}
	if sid := HashID(meta.SessionID); sid != "" {
		attrs = append(attrs, attribute.String("mcp.session_id", sid))
	}
	return attrs
}
