package httpx

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/observability"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func TestWrapWellKnownOAuthProtectedResourceIs404(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("MCP handler must not run for well-known probes")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource("caller-secret-token-32-bytes-min!!", ""),
		RequireAuth:  true,
		Logger:       zerolog.Nop(),
	})

	t.Run("unauthenticated_get", func(t *testing.T) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+OAuthProtectedResourcePath, nil)
		req.Host = "localhost:8000"
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusNotFound, rr.Code)
		body := rr.Body.String()
		require.NotContains(t, body, "Bearer")
		require.NotContains(t, body, "authorization_servers")
		require.NotContains(t, rr.Header().Get("WWW-Authenticate"), "Bearer")
	})

	t.Run("authenticated_get_still_404", func(t *testing.T) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+OAuthProtectedResourcePath, nil)
		req.Host = "localhost:8000"
		req.Header.Set("Authorization", "Bearer caller-secret-token-32-bytes-min!!")
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusNotFound, rr.Code)
		require.NotContains(t, rr.Body.String(), "caller-secret-token-32-bytes-min!!")
	})

	t.Run("bad_host_403", func(t *testing.T) {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://evil.example"+OAuthProtectedResourcePath, nil)
		req.Host = "evil.example"
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusForbidden, rr.Code)
	})
}

func TestWrapRateLimited429(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts:      []string{"localhost:8000"},
		RequireAuth:       false,
		RequestsPerSecond: 1,
		Burst:             1,
		Logger:            zerolog.Nop(),
	})

	req := httptest.NewRequest(http.MethodGet, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusTooManyRequests, rr.Code)
	require.Equal(t, "1", rr.Header().Get("Retry-After"))
	require.NotContains(t, rr.Body.String(), "Bearer")
}

func TestWrapRejectsMissingAuth(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource("secret", ""),
		RequireAuth:  true,
		Logger:       zerolog.Nop(),
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestWrapAcceptsValidAuthAndStripsHeader(t *testing.T) {
	var sawAuth string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		id, err := auth.FromContext(r.Context())
		require.NoError(t, err)
		require.Equal(t, auth.TokenFingerprint("secret"), id.Subject)
		require.Equal(t, "http-bearer", id.Source)
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource("secret", ""),
		RequireAuth:  true,
		Logger:       zerolog.Nop(),
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer secret")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Empty(t, sawAuth)
	require.NotContains(t, rr.Body.String(), "secret")
	require.NotContains(t, rr.Body.String(), "Bearer")
}

func TestWrapPropagatesRequestID(t *testing.T) {
	var got observability.RequestMeta
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = observability.RequestMetaFrom(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource("secret", ""),
		RequireAuth:  true,
		Logger:       zerolog.Nop(),
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("X-Request-ID", "req-from-client")
	req.Header.Set("Mcp-Session-Id", "sess-1")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "req-from-client", rr.Header().Get("X-Request-ID"))
	require.Equal(t, "req-from-client", got.RequestID)
	require.Equal(t, "sess-1", got.SessionID)
}

func TestWrapIgnoresForwardedHost(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler must not run when Host is not allowlisted")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		RequireAuth:  false,
		Logger:       zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://evil.example/mcp", nil)
	req.Host = "evil.example"
	req.Header.Set("X-Forwarded-Host", "localhost:8000")
	req.Header.Set("X-Forwarded-For", "127.0.0.1")
	req.Header.Set("Forwarded", "host=localhost:8000")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)
}

func TestWrapRejectsBadHostAndOrigin(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts:   []string{"localhost:8000"},
		AllowedOrigins: nil,
		RequireAuth:    false,
		Logger:         zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://evil/mcp", nil)
	req.Host = "evil.example"
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Origin", "https://evil.example")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://localhost:8000/mcp", nil)
	req.Host = ""
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)
}

func TestWrapIgnoresWildcardAllowlist(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts:   []string{"*"},
		AllowedOrigins: []string{"*"},
		RequireAuth:    false,
		Logger:         zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://evil/mcp", nil)
	req.Host = "evil.example"
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Origin", "https://evil.example")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)
}

func TestWrapOversizedBody413(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler must not run for oversized body")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource("secret", ""),
		RequireAuth:  true,
		MaxBodyBytes: 1024,
		Logger:       zerolog.Nop(),
	})
	body := bytes.Repeat([]byte("a"), 2048)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", bytes.NewReader(body))
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer secret")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusRequestEntityTooLarge, rr.Code)
	require.NotContains(t, rr.Body.String(), "secret")
	require.NotContains(t, rr.Body.String(), "Bearer")
}

func TestWrapLogsOmitSecrets(t *testing.T) {
	const token = "super-secret-caller-token"
	var buf bytes.Buffer
	log := zerolog.New(&buf)

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource(token, ""),
		RequireAuth:  true,
		Logger:       log,
	})

	// Host reject (logs host, must not log Authorization).
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://evil/mcp", strings.NewReader(`{"jsonrpc":"2.0"}`))
	req.Host = "evil.example"
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)

	// Origin reject.
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", strings.NewReader(`{"jsonrpc":"2.0"}`))
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Origin", "https://evil.example")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)

	// Accepted request (no secret in logs or response).
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", strings.NewReader(`{"jsonrpc":"2.0"}`))
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)

	logs := buf.String()
	require.NotContains(t, logs, token)
	require.NotContains(t, logs, "Bearer")
	require.NotContains(t, logs, "Authorization")
	require.NotContains(t, rr.Body.String(), token)
	require.NotContains(t, rr.Body.String(), "Bearer")
}

func TestWrapSSEMessageQuerySessionIsBound(t *testing.T) {
	const token = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	binder := NewSessionBinder(0)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource(token, ""),
		RequireAuth:  true,
		Sessions:     binder,
		Logger:       zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp/message?sessionId=forged-session", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestWrapIgnoresQuerySessionIDOnStreamablePath(t *testing.T) {
	const token = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	binder := NewSessionBinder(0)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource(token, ""),
		RequireAuth:  true,
		Sessions:     binder,
		Logger:       zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp?sessionId=forged-session", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code, "query sessionId on /mcp must not be treated as a presented session")
}

func TestWrapRejectsUnknownSessionID(t *testing.T) {
	const token = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	binder := NewSessionBinder(0)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(sessionHeader, "issued-session")
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource(token, ""),
		RequireAuth:  true,
		Sessions:     binder,
		Logger:       zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(sessionHeader, "forged-session")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(sessionHeader, "issued-session")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestWrapSessionDoesNotSurviveTokenRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "caller")
	require.NoError(t, os.WriteFile(path, []byte("token-aaaaaaaaaaaaaaaaaaaaaaaaaaaa"), 0o600))

	binder := NewSessionBinder(0)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(sessionHeader, "sess-rotate")
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource("", path),
		RequireAuth:  true,
		Sessions:     binder,
		Logger:       zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer token-aaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)

	require.NoError(t, os.WriteFile(path, []byte("token-bbbbbbbbbbbbbbbbbbbbbbbbbbbb"), 0o600))
	// Single-token replace: new credential must not inherit the old session.
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer token-bbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	req.Header.Set(sessionHeader, "sess-rotate")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestWrapDistinctCallerTokensDoNotShareSessions(t *testing.T) {
	const tokenA = "token-aaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const tokenB = "token-bbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	dir := t.TempDir()
	path := filepath.Join(dir, "callers")
	require.NoError(t, os.WriteFile(path, []byte(tokenA+"\n"+tokenB+"\n"), 0o600))

	binder := NewSessionBinder(0)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if w.Header().Get(sessionHeader) == "" {
			w.Header().Set(sessionHeader, "sess-a")
		}
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource("", path),
		RequireAuth:  true,
		MinTokenLen:  auth.MinCallerTokenLen,
		Sessions:     binder,
		Logger:       zerolog.Nop(),
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+tokenA)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+tokenB)
	req.Header.Set(sessionHeader, "sess-a")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)

	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+tokenA)
	req.Header.Set(sessionHeader, "sess-a")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}

func TestWrapRejectsServiceAccountFromCommentedFile(t *testing.T) {
	const sa = "sa-jwt-must-not-be-a-caller-token-32"
	dir := t.TempDir()
	path := filepath.Join(dir, "sa")
	require.NoError(t, os.WriteFile(path, []byte("# vault\n"+sa+"\n"), 0o600))

	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler must not run when caller token is the SA")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource(sa, ""),
		RejectTokens: auth.NewTokenSource("", path),
		RequireAuth:  true,
		MinTokenLen:  auth.MinCallerTokenLen,
		Logger:       zerolog.Nop(),
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+sa)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestWrapRejectsWhenRejectTokenFileUnreadable(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler must not run when SA token file cannot be read")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource("caller-secret-token-32-bytes-min!!", ""),
		RejectTokens: auth.NewTokenSource("", filepath.Join(t.TempDir(), "missing")),
		RequireAuth:  true,
		MinTokenLen:  auth.MinCallerTokenLen,
		Logger:       zerolog.Nop(),
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer caller-secret-token-32-bytes-min!!")
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestWrapRejectsServiceAccountAsCaller(t *testing.T) {
	const sa = "sa-jwt-must-not-be-a-caller-token-32"
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler must not run when caller token is the SA")
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		CallerToken:  auth.NewTokenSource(sa, ""),
		RejectTokens: auth.NewTokenSource(sa, ""),
		RequireAuth:  true,
		MinTokenLen:  auth.MinCallerTokenLen,
		Logger:       zerolog.Nop(),
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", nil)
	req.Host = "localhost:8000"
	req.Header.Set("Authorization", "Bearer "+sa)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestNoOSExecImport(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "gen", "vendor":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(b)
		execPkg := "os" + "/exec"
		require.NotContainsf(t, src, `"`+execPkg+`"`, "command execution surface in %s", path)
		require.NotContainsf(t, src, "exec."+"Command", "command execution surface in %s", path)
		return nil
	})
	require.NoError(t, err)
}

func TestWrapAllowsExactLimitBody(t *testing.T) {
	var got int
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		got = len(b)
		w.WriteHeader(http.StatusOK)
	})
	h := Wrap(next, SecurityOptions{
		AllowedHosts: []string{"localhost:8000"},
		MaxBodyBytes: 64,
		Logger:       zerolog.Nop(),
	})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp", bytes.NewReader(bytes.Repeat([]byte("x"), 64)))
	req.Host = "localhost:8000"
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, 64, got)
}

func TestHealthzAndReadyz(t *testing.T) {
	var ready atomic.Bool
	ready.Store(true)

	rr := httptest.NewRecorder()
	Healthz(&ready).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "ok", rr.Body.String())

	ready.Store(false)
	rr = httptest.NewRecorder()
	Healthz(&ready).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	require.Equal(t, http.StatusOK, rr.Code, "liveness must stay up while draining")

	rr = httptest.NewRecorder()
	Readyz(&ready, nil).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	require.Equal(t, http.StatusServiceUnavailable, rr.Code)

	ready.Store(true)
	const secret = "super-secret-sa"
	h := Readyz(&ready, func(context.Context) error {
		return fmt.Errorf("backend down Authorization: Bearer %s", secret)
	})
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	require.Equal(t, http.StatusServiceUnavailable, rr.Code)
	require.Equal(t, "not ready\n", rr.Body.String())
	require.NotContains(t, rr.Body.String(), secret)
	require.NotContains(t, rr.Body.String(), "Bearer")

	h = Readyz(&ready, func(context.Context) error { return nil })
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "ok", rr.Body.String())
}
