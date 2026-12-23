package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/auth"
)

func TestWrapMCPDiscoveryUnauthenticated(t *testing.T) {
	const secret = "caller-secret-token-32-bytes-min!!"
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("MCP handler must not run for discovery")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts:       []string{"mcp.noderings.com", "localhost:8000"},
		CallerToken:        auth.NewTokenSource(secret, ""),
		OAuthResource:      "https://mcp.noderings.com/mcp",
		DiscoveryTransport: "streamable-http",
		ServerVersion:      "1.2.3",
		RequireAuth:        true,
		Logger:             zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+MCPDiscoveryPath, nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+secret)
	h.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Header().Get("Content-Type"), "application/json")
	require.Empty(t, rr.Header().Get("WWW-Authenticate"))
	require.NotContains(t, rr.Body.String(), secret)
	require.NotContains(t, rr.Body.String(), "Bearer")

	var doc map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &doc))
	require.Equal(t, "NodeRings", doc["name"])
	require.Equal(t, "https://mcp.noderings.com/mcp", doc["endpoint"])
	require.Equal(t, "streamable-http", doc["transport"])
	require.Equal(t, "https://noderings.com/favicon.png", doc["icon"])
	require.Equal(t, "1.2.3", doc["version"])
	server, ok := doc["server"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "noderings-mcp", server["name"])
	endpoints, ok := server["endpoints"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "https://mcp.noderings.com/mcp", endpoints["streamable-http"])
	require.NotContains(t, rr.Body.String(), "localhost:8000")
}

func TestWrapMCPDiscoveryUsesRequestHostWithoutResource(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("MCP handler must not run for discovery")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		RequireAuth:  true,
		EndpointPath: "/mcp",
		Logger:       zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+MCPDiscoveryPath, nil)
	req.Host = "localhost:8000"
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &doc))
	require.Equal(t, "http://localhost:8000/mcp", doc["endpoint"])
}

func TestWrapMCPDiscoveryRejectsOtherMethodsAndHosts(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("MCP handler must not run for discovery")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		RequireAuth:  true,
		Logger:       zerolog.Nop(),
	})

	t.Run("post", func(t *testing.T) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8000"+MCPDiscoveryPath, nil)
		req.Host = "localhost:8000"
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
		require.Equal(t, "GET, HEAD", rr.Header().Get("Allow"))
		require.NotContains(t, rr.Body.String(), "endpoint")
	})

	t.Run("bad host", func(t *testing.T) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://evil.example"+MCPDiscoveryPath, nil)
		req.Host = "evil.example"
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusForbidden, rr.Code)
	})

	t.Run("bad origin", func(t *testing.T) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+MCPDiscoveryPath, nil)
		req.Host = "localhost:8000"
		req.Header.Set("Origin", "https://evil.example")
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusForbidden, rr.Code)
	})

	t.Run("nearby path still needs auth", func(t *testing.T) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+MCPDiscoveryPath+"/extra", nil)
		req.Host = "localhost:8000"
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusUnauthorized, rr.Code)
	})
}
