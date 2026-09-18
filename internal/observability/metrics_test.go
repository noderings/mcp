package observability

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
)

func TestMetricsHandlerExposesHistogram(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)
	m.IncToolCall("get_identity", "ok")
	m.ObserveToolDuration("get_identity", "ok", 15*time.Millisecond)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	Handler(reg).ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	body, err := io.ReadAll(rr.Body)
	require.NoError(t, err)
	text := string(body)
	require.Contains(t, text, "noderings_mcp_tool_duration_seconds")
	require.Contains(t, text, "noderings_mcp_tool_calls_total")
	require.Contains(t, text, `tool="get_identity"`)
	require.Contains(t, text, `status="ok"`)
	require.NotContains(t, text, "Bearer")
	require.NotContains(t, strings.ToLower(text), "authorization")
}
