package httpx

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/auth/oauth"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

type stubValidator struct {
	principal oauth.Principal
	err       error
}

func (s stubValidator) Validate(context.Context, string) (oauth.Principal, error) {
	return s.principal, s.err
}

func TestWrapOAuthProtectedResource200(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("MCP handler must not run for well-known")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts:   []string{"127.0.0.1:8000"},
		OAuthValidator: stubValidator{},
		OAuthIssuer:    "http://127.0.0.1:20000",
		OAuthResource:  "http://127.0.0.1:8000/mcp",
		RequireAuth:    true,
		Sessions:       NewSessionBinder(0),
		Logger:         zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8000"+OAuthProtectedResourcePath+"/mcp", nil)
	req.Host = "127.0.0.1:8000"
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "no-store", rr.Header().Get("Cache-Control"))
	var body map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	require.Equal(t, "http://127.0.0.1:8000/mcp", body["resource"])
	servers, ok := body["authorization_servers"].([]any)
	require.True(t, ok)
	require.Equal(t, "http://127.0.0.1:20000", servers[0])
}

func TestWrapOAuthUnauthorizedChallenge(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("must not reach handler")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts:   []string{"127.0.0.1:8000"},
		OAuthValidator: stubValidator{err: context.Canceled},
		OAuthIssuer:    "http://127.0.0.1:20000",
		OAuthResource:  "http://127.0.0.1:8000/mcp",
		RequireAuth:    true,
		Sessions:       NewSessionBinder(0),
		Logger:         zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8000/mcp", strings.NewReader(`{}`))
	req.Host = "127.0.0.1:8000"
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
	require.Equal(t, "unauthorized\n", rr.Body.String())
	wa := rr.Header().Get("WWW-Authenticate")
	require.Contains(t, wa, "resource_metadata=")
	require.Contains(t, wa, "invalid_token")
	require.Contains(t, wa, "mcp:tools")
}

func TestWrapOAuthRejectsSAToken(t *testing.T) {
	sa := "service-account-jwt-token-value-32b!!"
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("must not reach handler")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts:   []string{"127.0.0.1:8000"},
		OAuthValidator: stubValidator{principal: oauth.Principal{Subject: "u", OrgID: "o", OrgType: "client", Issuer: "iss"}},
		RejectTokens:   auth.NewTokenSource(sa, ""),
		OAuthIssuer:    "http://127.0.0.1:20000",
		OAuthResource:  "http://127.0.0.1:8000/mcp",
		RequireAuth:    true,
		Sessions:       NewSessionBinder(0),
		Logger:         zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8000/mcp", strings.NewReader(`{}`))
	req.Host = "127.0.0.1:8000"
	req.Header.Set("Authorization", "Bearer "+sa)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestWrapOAuthSetsIdentity(t *testing.T) {
	var got auth.Identity
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := auth.FromContext(r.Context())
		require.NoError(t, err)
		got = id
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"127.0.0.1:8000"},
		OAuthValidator: stubValidator{principal: oauth.Principal{
			Issuer:    "http://127.0.0.1:20000",
			Subject:   "user-1",
			OrgID:     "org-1",
			OrgType:   "provider",
			ClientID:  "noderings-mcp",
			ExpiresAt: time.Now().Add(time.Minute),
		}},
		OAuthIssuer:   "http://127.0.0.1:20000",
		OAuthResource: "http://127.0.0.1:8000/mcp",
		RequireAuth:   true,
		Sessions:      NewSessionBinder(0),
		Logger:        zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8000/mcp", strings.NewReader(`{}`))
	req.Host = "127.0.0.1:8000"
	req.Header.Set("Authorization", "Bearer unused-by-stub")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "oauth", got.Source)
	require.Equal(t, "user-1", got.UserID)
	require.Equal(t, "org-1", got.OrgID)
	require.Equal(t, "provider", got.OrgType)
	require.NotEmpty(t, got.Subject)
}
