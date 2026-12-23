package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/server"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/auth"
	"github.com/noderings/mcp/internal/auth/oauth"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
	"github.com/noderings/mcp/internal/httpx"
	mcpserver "github.com/noderings/mcp/internal/mcp"
	"github.com/noderings/mcp/internal/service"
	"github.com/noderings/mcp/tools"
)

func TestOAuthCatalogDiscoveryAndToolCallAuth(t *testing.T) {
	const (
		sa         = "service-account-jwt-token-value-32b!!"
		tokenA     = "client-access-token"
		tokenB     = "other-access-token"
		userID     = "user-42"
		mustNotRun = "backend-must-not-run"
	)
	fake := &backend.Fake{
		Identity: &backend.Identity{UserID: userID},
		Err:      errors.New(mustNotRun),
	}
	ts := httptest.NewServer(oauthCatalogHandler(t, fake, sa, map[string]oauth.Principal{
		tokenA: {Issuer: "https://issuer.example", Subject: "user-a", OrgID: "org-a", OrgType: "client", ClientID: "noderings-mcp"},
		tokenB: {Issuer: "https://issuer.example", Subject: "user-b", OrgID: "org-b", OrgType: "client", ClientID: "noderings-mcp"},
	}))
	defer ts.Close()
	client := &http.Client{Timeout: 2 * time.Second}

	initBody, err := json.Marshal(initializeRPC())
	require.NoError(t, err)

	disc := doMCP(t, client, http.MethodGet, ts.URL+httpx.MCPDiscoveryPath, nil, "", "")
	require.Equal(t, http.StatusOK, disc.status)
	require.NotContains(t, disc.header.Get("WWW-Authenticate"), "Bearer")
	require.Contains(t, string(disc.body), `"endpoint":"https://mcp.noderings.com/mcp"`)
	require.NotContains(t, string(disc.body), ts.URL)

	resp := doMCP(t, client, http.MethodPost, ts.URL+"/mcp", initBody, "", "")
	require.Equal(t, http.StatusOK, resp.status)
	require.NotContains(t, resp.body, mustNotRun)
	sid := resp.header.Get(server.HeaderKeySessionID)
	require.NotEmpty(t, sid)
	var initMsg map[string]any
	require.NoError(t, json.Unmarshal(resp.body, &initMsg))
	result, ok := initMsg["result"].(map[string]any)
	require.True(t, ok)
	info, ok := result["serverInfo"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "noderings-mcp", info["name"])

	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", rpcBody(t, "notifications/initialized", -1, nil), "", sid)
	require.Equal(t, http.StatusAccepted, resp.status)

	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", rpcBody(t, "ping", 2, nil), "", sid)
	require.Equal(t, http.StatusOK, resp.status)
	require.NotContains(t, string(resp.body), `"error"`)

	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", rpcBody(t, "tools/list", 3, nil), "", sid)
	require.Equal(t, http.StatusOK, resp.status)
	names := toolNames(t, resp.body)
	require.Contains(t, names, "get_identity")
	require.Contains(t, names, "list_virtual_machines")
	require.Contains(t, names, "list_nodes", "anonymous tools/list is the full catalog")

	for _, method := range []string{"prompts/list", "resources/list", "resources/templates/list"} {
		resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", rpcBody(t, method, 4, nil), "", sid)
		require.Equal(t, http.StatusOK, resp.status, method)
		require.NotContains(t, string(resp.body), `"error"`)
	}

	resp = doMCP(t, client, http.MethodGet, ts.URL+"/mcp", nil, "", sid)
	require.Equal(t, http.StatusMethodNotAllowed, resp.status)
	require.Equal(t, "POST", resp.header.Get("Allow"))
	require.Empty(t, resp.header.Get("WWW-Authenticate"))
	require.NotContains(t, string(resp.body), mustNotRun)

	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", rpcBody(t, "tools/call", 5, map[string]any{
		"name":      "get_identity",
		"arguments": map[string]any{},
	}), "", sid)
	require.Equal(t, http.StatusUnauthorized, resp.status)
	require.Contains(t, resp.header.Get("WWW-Authenticate"), "resource_metadata=")
	require.Contains(t, resp.header.Get("WWW-Authenticate"), `scope="mcp:tools"`)
	require.NotContains(t, string(resp.body), mustNotRun)
	require.NotContains(t, string(resp.body), userID)
	require.NotContains(t, string(resp.body), tokenA)

	fake.Err = nil
	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", rpcBody(t, "tools/call", 6, map[string]any{
		"name":      "get_identity",
		"arguments": map[string]any{},
	}), "Bearer "+tokenA, sid)
	require.Equal(t, http.StatusOK, resp.status)
	require.Contains(t, string(resp.body), userID)
	require.NotContains(t, string(resp.body), tokenA)

	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", rpcBody(t, "tools/list", 7, nil), "Bearer "+tokenA, sid)
	require.Equal(t, http.StatusOK, resp.status)
	names = toolNames(t, resp.body)
	require.Contains(t, names, "list_virtual_machines")
	require.NotContains(t, names, "list_nodes", "a client token still hides provider tools")

	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", rpcBody(t, "tools/list", 8, nil), "", sid)
	require.Equal(t, http.StatusUnauthorized, resp.status)

	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", rpcBody(t, "tools/call", 9, map[string]any{
		"name":      "get_identity",
		"arguments": map[string]any{},
	}), "Bearer "+tokenB, sid)
	require.Equal(t, http.StatusNotFound, resp.status, "another user's session looks unknown")
	require.NotContains(t, string(resp.body), userID)

	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", initBody, "", "")
	require.Equal(t, http.StatusOK, resp.status)
	require.NotEmpty(t, resp.header.Get(server.HeaderKeySessionID))

	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", initBody, "Bearer not-a-token", "")
	require.Equal(t, http.StatusUnauthorized, resp.status)
	require.Contains(t, resp.header.Get("WWW-Authenticate"), "invalid_token")

	resp = doMCP(t, client, http.MethodPost, ts.URL+"/mcp", rpcBody(t, "tools/list", 10, nil), "Bearer "+sa, sid)
	require.Equal(t, http.StatusUnauthorized, resp.status)
	require.NotContains(t, string(resp.body), sa)
}

func oauthCatalogHandler(t *testing.T, fake *backend.Fake, sa string, tokens map[string]oauth.Principal) http.Handler {
	t.Helper()
	cfg := config.Default()
	cfg.Tools.Enabled = []string{"identity", "vms", "provider"}
	mcpSrv := mcpserver.NewServer(mcpserver.Options{
		Name:            "noderings-mcp",
		Version:         "0.1.0",
		Logger:          zerolog.Nop(),
		OAuthToolFilter: true,
	})
	tools.RegisterAll(mcpSrv, service.New(fake), &cfg)
	inner := server.NewStreamableHTTPServer(mcpSrv, server.WithEndpointPath("/mcp"))
	return httpx.Wrap(inner, httpx.SecurityOptions{
		AllowedHosts:   []string{"127.0.0.1", "localhost"},
		OAuthValidator: tokenMapValidator{tokens: tokens},
		RejectTokens:   auth.NewTokenSource(sa, ""),
		OAuthIssuer:    "https://issuer.example",
		OAuthResource:  "https://mcp.noderings.com/mcp",
		// This test covers the opt-in catalog mode. The default is covered in
		// internal/httpx (TestOAuthRequiresTokenByDefault).
		AllowAnonymousDiscovery: true,
		RequireAuth:             true,
		Sessions:                httpx.NewSessionBinder(0),
		Logger:                  zerolog.Nop(),
	})
}

type tokenMapValidator struct {
	tokens map[string]oauth.Principal
}

func (v tokenMapValidator) Validate(_ context.Context, raw string) (oauth.Principal, error) {
	p, ok := v.tokens[raw]
	if !ok {
		return oauth.Principal{}, errors.New("rejected")
	}
	return p, nil
}

func rpcBody(t *testing.T, method string, id int, params any) []byte {
	t.Helper()
	msg := map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
	}
	if id >= 0 {
		msg["id"] = id
	}
	if params != nil {
		msg["params"] = params
	}
	body, err := json.Marshal(msg)
	require.NoError(t, err)
	return body
}

type mcpHTTPResult struct {
	status int
	header http.Header
	body   []byte
}

func doMCP(t *testing.T, client *http.Client, method, url string, body []byte, authHeader, sessionID string) mcpHTTPResult {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	if sessionID != "" {
		req.Header.Set(server.HeaderKeySessionID, sessionID)
	}
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return mcpHTTPResult{status: resp.StatusCode, header: resp.Header, body: raw}
}

func toolNames(t *testing.T, raw []byte) []string {
	t.Helper()
	var msg struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(raw, &msg))
	require.Nil(t, msg.Error)
	names := make([]string, 0, len(msg.Result.Tools))
	for _, tool := range msg.Result.Tools {
		names = append(names, tool.Name)
	}
	return names
}
