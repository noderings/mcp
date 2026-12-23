package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/auth/oauth"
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

// TestOAuthRequiresTokenByDefault: without allowAnonymousDiscovery every MCP
// request, including initialize and tools/list, needs a bearer token. The 401
// carries the RFC 9728 challenge so clients start the OAuth flow.
func TestOAuthRequiresTokenByDefault(t *testing.T) {
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	})
	h := oauthDiscoveryHandler(t, next, tokenValidator{tokens: map[string]oauth.Principal{"good-token": {Subject: "u", OrgID: "o", OrgType: "client"}}}, "", false)

	for _, body := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"prompts/list"}`,
		`{"jsonrpc":"2.0","id":5,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":6,"method":"resources/templates/list"}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"get_identity"}}`,
	} {
		t.Run(body, func(t *testing.T) {
			reached = false
			rr := postOAuth(t, h, body, "", "application/json")
			require.Equal(t, http.StatusUnauthorized, rr.Code)
			require.False(t, reached)
			require.Contains(t, rr.Header().Get("WWW-Authenticate"), "resource_metadata=")
			require.Contains(t, rr.Header().Get("WWW-Authenticate"), `scope="mcp:tools"`)
		})
	}

	t.Run("get without token is 401", func(t *testing.T) {
		reached = false
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8000/mcp", nil)
		req.Host = "127.0.0.1:8000"
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusUnauthorized, rr.Code)
		require.Contains(t, rr.Header().Get("WWW-Authenticate"), "resource_metadata=")
		require.False(t, reached)
	})

	t.Run("metadata stays public", func(t *testing.T) {
		for _, path := range []string{OAuthProtectedResourcePath + "/mcp", MCPDiscoveryPath} {
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8000"+path, nil)
			req.Host = "127.0.0.1:8000"
			h.ServeHTTP(rr, req)
			require.Equal(t, http.StatusOK, rr.Code, path)
		}
	})

	t.Run("valid token initializes", func(t *testing.T) {
		reached = false
		rr := postOAuth(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "Bearer good-token", "application/json")
		require.Equal(t, http.StatusOK, rr.Code)
		require.True(t, reached)
	})
}

func TestOAuthDiscoveryWithoutToken(t *testing.T) {
	const sa = "service-account-jwt-token-value-32b!!"
	reached := false
	var identErr error
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		_, identErr = auth.FromContext(r.Context())
		require.Empty(t, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
	})
	h := oauthDiscoveryHandler(t, next, stubValidator{err: errors.New("unused")}, sa, true)

	public := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"prompts/list"}`,
		`{"jsonrpc":"2.0","id":5,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":6,"method":"resources/templates/list"}`,
	}
	for _, body := range public {
		t.Run(body, func(t *testing.T) {
			reached = false
			rr := postOAuth(t, h, body, "", "application/json")
			require.Equal(t, http.StatusOK, rr.Code)
			require.True(t, reached)
			require.Error(t, identErr)
			require.Empty(t, rr.Header().Get("WWW-Authenticate"))
		})
	}

	t.Run("json charset", func(t *testing.T) {
		reached = false
		rr := postOAuth(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "", "application/json; charset=utf-8")
		require.Equal(t, http.StatusOK, rr.Code)
		require.True(t, reached)
	})

	closed := []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_identity"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"resources/read"}`,
		`{"jsonrpc":"2.0","id":1,"method":"prompts/get"}`,
		`{"jsonrpc":"2.0","id":1,"method":"logging/setLevel"}`,
		`[{"jsonrpc":"2.0","id":1,"method":"tools/list"},{"jsonrpc":"2.0","id":2,"method":"tools/call"}]`,
		`{}`,
		``,
	}
	for _, body := range closed {
		t.Run(body, func(t *testing.T) {
			reached = false
			rr := postOAuth(t, h, body, "", "application/json")
			require.Equal(t, http.StatusUnauthorized, rr.Code)
			require.False(t, reached)
			require.Contains(t, rr.Header().Get("WWW-Authenticate"), "resource_metadata=")
			require.Contains(t, rr.Header().Get("WWW-Authenticate"), "mcp:tools")
			require.NotContains(t, rr.Body.String(), sa)
		})
	}

	t.Run("missing content type", func(t *testing.T) {
		reached = false
		rr := postOAuth(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "", "")
		require.Equal(t, http.StatusUnauthorized, rr.Code)
		require.False(t, reached)
	})

	t.Run("get is 405", func(t *testing.T) {
		reached = false
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8000/mcp", nil)
		req.Host = "127.0.0.1:8000"
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
		require.Equal(t, "POST", rr.Header().Get("Allow"))
		require.Empty(t, rr.Header().Get("WWW-Authenticate"))
		require.False(t, reached)
	})

	t.Run("bad origin still forbidden", func(t *testing.T) {
		reached = false
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8000/mcp", strings.NewReader(`{"method":"initialize"}`))
		req.Host = "127.0.0.1:8000"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://evil.example")
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusForbidden, rr.Code)
		require.False(t, reached)
	})

	t.Run("invalid token is not downgraded", func(t *testing.T) {
		reached = false
		rr := postOAuth(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "Bearer not-a-jwt", "application/json")
		require.Equal(t, http.StatusUnauthorized, rr.Code)
		require.False(t, reached)
		require.Contains(t, rr.Header().Get("WWW-Authenticate"), "invalid_token")
	})

	t.Run("service account rejected on initialize", func(t *testing.T) {
		reached = false
		rr := postOAuth(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "Bearer "+sa, "application/json")
		require.Equal(t, http.StatusUnauthorized, rr.Code)
		require.False(t, reached)
		require.NotContains(t, rr.Body.String(), sa)
	})
}

func TestOAuthDiscoverySessionAdoptedByToken(t *testing.T) {
	const tokenA = "token-a"
	const tokenB = "token-b"
	validator := tokenValidator{tokens: map[string]oauth.Principal{
		tokenA: {Issuer: "iss", Subject: "user-a", OrgID: "org-a", OrgType: "client", ClientID: "noderings-mcp"},
		tokenB: {Issuer: "iss", Subject: "user-b", OrgID: "org-b", OrgType: "client", ClientID: "noderings-mcp"},
	}}
	var saw auth.Identity
	issued := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !issued {
			w.Header().Set(sessionHeader, "sess-disc")
			issued = true
		}
		if id, err := auth.FromContext(r.Context()); err == nil {
			saw = id
		} else {
			saw = auth.Identity{}
		}
		w.WriteHeader(http.StatusOK)
	})
	h := oauthDiscoveryHandler(t, next, validator, "", true)

	rr := postOAuth(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "", "application/json")
	require.Equal(t, http.StatusOK, rr.Code)
	require.Empty(t, saw.Source)
	require.Equal(t, "sess-disc", rr.Header().Get(sessionHeader))

	rr = postOAuthSession(t, h, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, "", "sess-disc")
	require.Equal(t, http.StatusOK, rr.Code)
	require.Empty(t, saw.Source)

	rr = postOAuthSession(t, h, `{"jsonrpc":"2.0","id":3,"method":"tools/call"}`, "", "sess-disc")
	require.Equal(t, http.StatusUnauthorized, rr.Code)
	require.Contains(t, rr.Header().Get("WWW-Authenticate"), "resource_metadata=")

	rr = postOAuthSession(t, h, `{"jsonrpc":"2.0","id":3,"method":"tools/call"}`, "Bearer "+tokenA, "sess-disc")
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "oauth", saw.Source)
	require.Equal(t, "user-a", saw.UserID)
	require.Equal(t, "org-a", saw.OrgID)

	rr = postOAuthSession(t, h, `{"jsonrpc":"2.0","id":4,"method":"tools/list"}`, "", "sess-disc")
	require.Equal(t, http.StatusUnauthorized, rr.Code)

	rr = postOAuthSession(t, h, `{"jsonrpc":"2.0","id":5,"method":"tools/call"}`, "Bearer "+tokenB, "sess-disc")
	require.Equal(t, http.StatusNotFound, rr.Code, "another user's session looks unknown")
	require.Empty(t, rr.Header().Get("WWW-Authenticate"))

	rr = postOAuthSession(t, h, `{"jsonrpc":"2.0","id":6,"method":"tools/list"}`, "Bearer "+tokenA, "sess-disc")
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "user-a", saw.UserID)

	rr = postOAuth(t, h, `{"jsonrpc":"2.0","id":7,"method":"tools/list"}`, "", "application/json")
	require.Equal(t, http.StatusOK, rr.Code, "a new discovery request with no session still lists tools")

	rr = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8000/mcp", nil)
	req.Host = "127.0.0.1:8000"
	req.Header.Set("Authorization", "Bearer "+tokenA)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code, "a bearer token still opens the SSE stream")
	require.Equal(t, "user-a", saw.UserID)
}

func TestSharedBearerToolsListStillRequiresToken(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("shared-bearer must not serve tools/list without a token")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"127.0.0.1:8000"},
		CallerToken:  auth.NewTokenSource("caller-secret-token-32-bytes-min!!", ""),
		RequireAuth:  true,
		MinTokenLen:  auth.MinCallerTokenLen,
		Sessions:     NewSessionBinder(0),
		Logger:       zerolog.Nop(),
	})
	rr := postOAuth(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "", "application/json")
	require.Equal(t, http.StatusUnauthorized, rr.Code)
	require.Empty(t, rr.Header().Get("WWW-Authenticate"))
}

type tokenValidator struct {
	tokens map[string]oauth.Principal
}

func (v tokenValidator) Validate(_ context.Context, raw string) (oauth.Principal, error) {
	p, ok := v.tokens[raw]
	if !ok {
		return oauth.Principal{}, errors.New("rejected")
	}
	return p, nil
}

func oauthDiscoveryHandler(t *testing.T, next http.Handler, v oauth.Validator, sa string, anonymous bool) http.Handler {
	t.Helper()
	opts := SecurityOptions{
		AllowedHosts:            []string{"127.0.0.1:8000"},
		OAuthValidator:          v,
		OAuthIssuer:             "http://127.0.0.1:20000",
		OAuthResource:           "http://127.0.0.1:8000/mcp",
		AllowAnonymousDiscovery: anonymous,
		RequireAuth:             true,
		Sessions:                NewSessionBinder(0),
		Logger:                  zerolog.Nop(),
	}
	if sa != "" {
		opts.RejectTokens = auth.NewTokenSource(sa, "")
	}
	return Wrap(next, opts)
}

func postOAuth(t *testing.T, h http.Handler, body, authHeader, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8000/mcp", strings.NewReader(body))
	req.Host = "127.0.0.1:8000"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	h.ServeHTTP(rr, req)
	return rr
}

func postOAuthSession(t *testing.T, h http.Handler, body, authHeader, sessionID string) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8000/mcp", strings.NewReader(body))
	req.Host = "127.0.0.1:8000"
	req.Header.Set("Content-Type", "application/json")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	if sessionID != "" {
		req.Header.Set(sessionHeader, sessionID)
	}
	h.ServeHTTP(rr, req)
	return rr
}

// An OAuth client whose session expired or was lost in a restart must get 404,
// so it starts a new session instead of treating its token as invalid.
func TestOAuthExpiredSessionIsNotFound(t *testing.T) {
	const token = "token-a"
	validator := tokenValidator{tokens: map[string]oauth.Principal{
		token: {Issuer: "iss", Subject: "user-a", OrgID: "org-a", OrgType: "client", ClientID: "noderings-mcp"},
	}}
	now := time.Unix(1_700_000_000, 0)
	binder := NewSessionBinder(0)
	binder.idleTimeout = 30 * time.Minute
	binder.now = func() time.Time { return now }
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(sessionHeader) == "" {
			w.Header().Set(sessionHeader, "sess-a")
		}
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts:   []string{"127.0.0.1:8000"},
		OAuthValidator: validator,
		OAuthIssuer:    "http://127.0.0.1:20000",
		OAuthResource:  "http://127.0.0.1:8000/mcp",
		RequireAuth:    true,
		Sessions:       binder,
		Logger:         zerolog.Nop(),
	})

	rr := postOAuth(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "Bearer "+token, "application/json")
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "sess-a", rr.Header().Get(sessionHeader))

	rr = postOAuthSession(t, h, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, "Bearer "+token, "sess-a")
	require.Equal(t, http.StatusOK, rr.Code)

	rr = postOAuthSession(t, h, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`, "Bearer bad-token", "sess-a")
	require.Equal(t, http.StatusUnauthorized, rr.Code, "a bad token is still 401")
	require.Contains(t, rr.Header().Get("WWW-Authenticate"), `error="invalid_token"`)

	now = now.Add(31 * time.Minute)
	rr = postOAuthSession(t, h, `{"jsonrpc":"2.0","id":4,"method":"tools/list"}`, "Bearer "+token, "sess-a")
	require.Equal(t, http.StatusNotFound, rr.Code, "an idle-expired session is 404, not 401")
	require.Empty(t, rr.Header().Get("WWW-Authenticate"))

	rr = postOAuthSession(t, h, `{"jsonrpc":"2.0","id":5,"method":"tools/list"}`, "Bearer "+token, "sess-from-old-pod")
	require.Equal(t, http.StatusNotFound, rr.Code, "a session from before a restart is 404")

	rr = postOAuth(t, h, `{"jsonrpc":"2.0","id":6,"method":"initialize"}`, "Bearer "+token, "application/json")
	require.Equal(t, http.StatusOK, rr.Code, "the client can start a new session with the same token")
}
