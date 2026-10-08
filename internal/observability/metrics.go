package observability

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds Prometheus instruments for the MCP server.
type Metrics struct {
	ToolCalls    *prometheus.CounterVec
	ToolDuration *prometheus.HistogramVec
	OrgType      *prometheus.GaugeVec
}

// NewMetrics registers tool-call counters and duration histograms.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}
	factory := promauto.With(reg)
	return &Metrics{
		ToolCalls: factory.NewCounterVec(prometheus.CounterOpts{
			Name: "noderings_mcp_tool_calls_total",
			Help: "Total MCP tool invocations by tool name and status.",
		}, []string{"tool", "status"}),
		ToolDuration: factory.NewHistogramVec(prometheus.HistogramOpts{
			Name: "noderings_mcp_tool_duration_seconds",
			Help: "MCP tool handler duration in seconds by tool name and status.",
		}, []string{"tool", "status"}),
		OrgType: factory.NewGaugeVec(prometheus.GaugeOpts{
			Name: "noderings_mcp_org_type",
			Help: "Organization type the tool set was built for (1 = active). An unknown type means only organization-agnostic tools are registered; restart once the backend is reachable.",
		}, []string{"type"}),
	}
}

// SetOrgType records the organization type the tool set was registered for.
func (m *Metrics) SetOrgType(orgType string) {
	if m == nil || m.OrgType == nil {
		return
	}
	m.OrgType.Reset()
	m.OrgType.WithLabelValues(orgType).Set(1)
}

// IncToolCall increments the tool call counter.
func (m *Metrics) IncToolCall(tool, status string) {
	if m == nil || m.ToolCalls == nil {
		return
	}
	tool, status = metricLabels(tool, status)
	m.ToolCalls.WithLabelValues(tool, status).Inc()
}

// ObserveToolDuration records a tool handler duration.
func (m *Metrics) ObserveToolDuration(tool, status string, d time.Duration) {
	if m == nil || m.ToolDuration == nil {
		return
	}
	tool, status = metricLabels(tool, status)
	m.ToolDuration.WithLabelValues(tool, status).Observe(d.Seconds())
}

func metricLabels(tool, status string) (string, string) {
	if tool == "" {
		tool = "unknown"
	}
	if status == "" {
		status = "unknown"
	}
	return tool, status
}

// Handler exposes Prometheus metrics for the given gatherer (default gatherer if nil).
func Handler(g prometheus.Gatherer) http.Handler {
	if g == nil {
		g = prometheus.DefaultGatherer
	}
	return promhttp.HandlerFor(g, promhttp.HandlerOpts{})
}
