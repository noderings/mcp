package observability

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestSetupTracingDisabled(t *testing.T) {
	tp, err := SetupTracing(context.Background(), TracerConfig{})
	require.NoError(t, err)
	require.Nil(t, tp)
}

func TestOTLPHTTPOptionsRejectUserinfo(t *testing.T) {
	_, err := otlpHTTPOptions("https://user:secret@collector:4318")
	require.Error(t, err)
	require.Contains(t, err.Error(), "userinfo")
}

func TestHashID(t *testing.T) {
	require.Empty(t, HashID(""))
	require.Len(t, HashID("sess-raw"), 64)
	require.NotContains(t, HashID("sess-raw"), "sess-raw")
	require.Equal(t, HashID("sess-raw"), HashID("sess-raw"))
	require.NotEqual(t, HashID("sess-a"), HashID("sess-b"))
}

func TestToolSpanAttrsHashSessionID(t *testing.T) {
	const raw = "raw-mcp-session-id"
	attrs := ToolSpanAttrs("get_identity", "ok", "", RequestMeta{SessionID: raw, RequestID: "req-1"})
	joined := ""
	for _, a := range attrs {
		joined += string(a.Key) + "=" + a.Value.AsString() + ";"
	}
	require.NotContains(t, joined, raw)
	require.Contains(t, joined, "mcp.session_id="+HashID(raw))
	require.Contains(t, joined, "mcp.request_id=req-1")
}

func TestToolSpanAttrsOmitSecrets(t *testing.T) {
	const secret = "super-secret-caller-token"
	attrs := ToolSpanAttrs("get_identity", "error", "forbidden", RequestMeta{})
	joined := ""
	for _, a := range attrs {
		joined += string(a.Key) + "=" + a.Value.AsString() + ";"
	}
	require.Contains(t, joined, "mcp.tool=get_identity")
	require.Contains(t, joined, "mcp.tool.status=error")
	require.Contains(t, joined, "mcp.tool.error_code=forbidden")
	require.NotContains(t, joined, secret)
	require.NotContains(t, joined, "Bearer")
	require.NotContains(t, joined, "Authorization")
	require.NotContains(t, joined, "cookie")
}

func TestInMemoryToolSpanHasNoSecretAttributes(t *testing.T) {
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })

	tr := ToolTracer(tp)
	ctx, span := tr.Start(context.Background(), "get_identity", trace.WithAttributes(
		ToolSpanAttrs("get_identity", "ok", "", RequestMeta{})...,
	))
	_ = ctx
	span.End()

	ended := sr.Ended()
	require.Len(t, ended, 1)
	for _, a := range ended[0].Attributes() {
		v := a.Value.AsString()
		require.NotContains(t, v, "Bearer")
		require.NotContains(t, string(a.Key), "authorization")
		require.NotContains(t, string(a.Key), "cookie")
		require.NotContains(t, string(a.Key), "token")
	}
}
