package httpx

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func altEndpointHandler(t *testing.T) http.Handler {
	t.Helper()
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("must not reach handler")
	})
	return Wrap(next, SecurityOptions{
		AllowedHosts:   []string{"mcp.example.com"},
		OAuthValidator: stubValidator{err: context.Canceled},
		OAuthIssuer:    "https://api.example.com",
		OAuthResource:  "https://mcp.example.com/mcp",
		RequireAuth:    true,
		Sessions:       NewSessionBinder(0),
		Logger:         zerolog.Nop(),
	})
}

func prmResource(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://mcp.example.com"+path, nil)
	req.Host = "mcp.example.com"
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	return body["resource"].(string)
}

func TestProtectedResourceForAlternateEndpointIsOrigin(t *testing.T) {
	h := altEndpointHandler(t)
	require.Equal(t, "https://mcp.example.com/mcp", prmResource(t, h, OAuthProtectedResourcePath))
	require.Equal(t, "https://mcp.example.com/mcp", prmResource(t, h, OAuthProtectedResourcePath+"/mcp"))
	require.Equal(t, "https://mcp.example.com", prmResource(t, h, OAuthProtectedResourcePath+"/chatgpt"))
}

func TestUnauthorizedOnAlternateEndpointPointsAtItsMetadata(t *testing.T) {
	h := altEndpointHandler(t)
	for path, want := range map[string]string{
		"/mcp":     "https://mcp.example.com" + OAuthProtectedResourcePath + "/mcp",
		"/chatgpt": "https://mcp.example.com" + OAuthProtectedResourcePath + "/chatgpt",
	} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "https://mcp.example.com"+path, strings.NewReader(`{}`))
		req.Host = "mcp.example.com"
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusUnauthorized, rr.Code)
		require.Contains(t, rr.Header().Get("WWW-Authenticate"), `resource_metadata="`+want+`"`, path)
	}
}
