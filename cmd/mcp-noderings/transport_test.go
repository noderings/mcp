package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/noderings/mcp/internal/backend"
	"github.com/noderings/mcp/internal/config"
	"github.com/noderings/mcp/internal/httpx"
	mcpserver "github.com/noderings/mcp/internal/mcp"
	"github.com/noderings/mcp/internal/service"
	"github.com/noderings/mcp/tools"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func TestLogOutputStdioIsStderr(t *testing.T) {
	require.Equal(t, os.Stderr, logOutput("stdio"))
	require.Equal(t, os.Stdout, logOutput("streamable-http"))
	require.Equal(t, os.Stdout, logOutput("sse"))
}

func TestLogWriterHTTPIsJSON(t *testing.T) {
	var buf bytes.Buffer
	log := zerolog.New(logWriter("streamable-http", config.LogConfig{Level: "info"}, &buf))
	log.Info().Str("tool", "get_identity").Msg("tool call")
	require.True(t, json.Valid(bytes.TrimSpace(buf.Bytes())))
	require.Contains(t, buf.String(), `"tool":"get_identity"`)
}

func TestStdioInitializeStdoutIsJSONRPC(t *testing.T) {
	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	defer func() {
		_ = stdinW.Close()
		_ = stdoutW.Close()
	}()

	var logBuf bytes.Buffer
	log := zerolog.New(&logBuf).Level(zerolog.InfoLevel)
	log.Info().Msg("stdio boot")

	mcpSrv := mcpserver.NewServer(mcpserver.Options{
		Name:          "noderings-mcp",
		Version:       "0.1.0",
		Logger:        log,
		StdioIdentity: true,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		errCh <- serveStdioIO(ctx, mcpSrv, stdinR, stdoutW)
	}()

	req, err := json.Marshal(initializeRPC())
	require.NoError(t, err)
	_, err = stdinW.Write(append(req, '\n'))
	require.NoError(t, err)

	line := readLineTimeout(t, stdoutR, 5*time.Second)
	require.NotContains(t, line, "stdio boot")
	require.NotContains(t, line, "Bearer")

	var msg map[string]any
	require.NoError(t, json.Unmarshal([]byte(line), &msg), "stdout must be JSON-RPC")
	require.Equal(t, "2.0", msg["jsonrpc"])
	require.EqualValues(t, 1, msg["id"])
	require.NotNil(t, msg["result"])
	require.Nil(t, msg["error"])

	require.Contains(t, logBuf.String(), "stdio boot")

	require.NoError(t, stdinW.Close())
	select {
	case err := <-errCh:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("stdio server did not exit after stdin close")
	}
}

func TestStreamableHTTPInitializeAuth(t *testing.T) {
	const caller = "caller-secret-token-32-bytes-min!!"
	cfg := httpTestConfig("0.0.0.0:8000", caller)
	ts := httptest.NewServer(mustMCPHTTPHandler(t, cfg, true))
	defer ts.Close()

	body, err := json.Marshal(initializeRPC())
	require.NoError(t, err)

	t.Run("missing_token_401", func(t *testing.T) {
		resp := postMCP(t, ts.URL+"/mcp", body, "")
		defer closeHTTPBody(resp)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("wrong_token_401", func(t *testing.T) {
		resp := postMCP(t, ts.URL+"/mcp", body, "Bearer wrong")
		defer closeHTTPBody(resp)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("initialize_ok", func(t *testing.T) {
		resp := postMCP(t, ts.URL+"/mcp", body, "Bearer "+caller)
		defer closeHTTPBody(resp)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.NotContains(t, string(raw), caller)
		require.NotContains(t, string(raw), "Bearer")

		var msg map[string]any
		require.NoError(t, json.Unmarshal(raw, &msg))
		require.Equal(t, "2.0", msg["jsonrpc"])
		result, ok := msg["result"].(map[string]any)
		require.True(t, ok)
		info, ok := result["serverInfo"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "noderings-mcp", info["name"])
	})
}

func TestLoopbackHTTPRequiresCallerToken(t *testing.T) {
	const caller = "caller-secret-token-32-bytes-min!!"
	cfg := httpTestConfig("127.0.0.1:8000", caller)
	ts := httptest.NewServer(mustMCPHTTPHandler(t, cfg, true))
	defer ts.Close()

	body, err := json.Marshal(initializeRPC())
	require.NoError(t, err)
	resp := postMCP(t, ts.URL+"/mcp", body, "")
	defer closeHTTPBody(resp)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestStreamableHTTPSessionRequiresCallerToken(t *testing.T) {
	const caller = "caller-secret-token-32-bytes-min!!"
	cfg := httpTestConfig("0.0.0.0:8000", caller)
	ts := httptest.NewServer(mustMCPHTTPHandler(t, cfg, true))
	defer ts.Close()

	body, err := json.Marshal(initializeRPC())
	require.NoError(t, err)
	resp := postMCP(t, ts.URL+"/mcp", body, "Bearer "+caller)
	defer closeHTTPBody(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	sid := resp.Header.Get(server.HeaderKeySessionID)
	require.NotEmpty(t, sid)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(server.HeaderKeySessionID, sid)
	stolen, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer closeHTTPBody(stolen)
	require.Equal(t, http.StatusUnauthorized, stolen.StatusCode)
	raw, err := io.ReadAll(stolen.Body)
	require.NoError(t, err)
	require.NotContains(t, string(raw), caller)
	require.NotContains(t, string(raw), "Bearer")
}

func TestStreamableHTTPUnknownSessionRejected(t *testing.T) {
	const caller = "caller-secret-token-32-bytes-min!!"
	cfg := httpTestConfig("0.0.0.0:8000", caller)
	ts := httptest.NewServer(mustMCPHTTPHandler(t, cfg, true))
	defer ts.Close()

	body, err := json.Marshal(initializeRPC())
	require.NoError(t, err)
	resp := postMCP(t, ts.URL+"/mcp", body, "Bearer "+caller)
	defer closeHTTPBody(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+caller)
	req.Header.Set(server.HeaderKeySessionID, "00000000-0000-0000-0000-000000000000")
	forged, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer closeHTTPBody(forged)
	require.Equal(t, http.StatusNotFound, forged.StatusCode, "unknown sessions are 404 so clients re-initialize")
}

func TestSSESmoke(t *testing.T) {
	const caller = "caller-secret-token-32-bytes-min!!"
	cfg := httpTestConfig("0.0.0.0:8000", caller)
	ts := httptest.NewServer(mustMCPHTTPHandler(t, cfg, false))
	defer ts.Close()

	t.Run("missing_token_401", func(t *testing.T) {
		resp, err := http.Get(ts.URL + "/mcp")
		require.NoError(t, err)
		defer closeHTTPBody(resp)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/mcp", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+caller)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer closeHTTPBody(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Content-Type"), "text/event-stream")

	event := readSSEEventTimeout(t, resp.Body, 5*time.Second)
	require.Contains(t, event, "event: endpoint")
	require.Contains(t, event, "/mcp/message")
	require.Contains(t, event, "sessionId=")

	messageURL := sseDataURL(t, event, ts.URL)
	body, err := json.Marshal(initializeRPC())
	require.NoError(t, err)
	msgResp := postMCP(t, messageURL, body, "Bearer "+caller)
	defer closeHTTPBody(msgResp)
	require.Equal(t, http.StatusAccepted, msgResp.StatusCode)

	cancel()
}

func TestWellKnownOAuthProtectedResourceUnauthenticated404(t *testing.T) {
	const caller = "caller-secret-token-32-bytes-min!!"
	cfg := httpTestConfig("0.0.0.0:8000", caller)
	ts := httptest.NewServer(mustMCPHTTPHandler(t, cfg, true))
	defer ts.Close()

	resp, err := http.Get(ts.URL + httpx.OAuthProtectedResourcePath)
	require.NoError(t, err)
	defer closeHTTPBody(resp)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NotContains(t, string(raw), caller)
	require.NotContains(t, string(raw), "Bearer")
	require.NotContains(t, string(raw), "authorization_servers")
	require.Empty(t, resp.Header.Get("WWW-Authenticate"))
}

func TestChatGPTHTTPOmitsPaidCreate(t *testing.T) {
	const caller = "caller-secret-token-32-bytes-min!!"
	cfg := httpTestConfig("0.0.0.0:8000", caller)
	cfg.Tools.Enabled = []string{"all"}
	cfg.Tools.DisableWrite = false

	svc := service.New(&backend.Fake{})
	mcpSrv := mcpserver.NewServer(mcpserver.Options{Name: "noderings-mcp", Version: "0.1.0", Logger: zerolog.Nop()})
	tools.RegisterAll(mcpSrv, svc, cfg)
	chatSrv := mcpserver.NewServer(mcpserver.Options{Name: "noderings-mcp", Version: "0.1.0", Logger: zerolog.Nop(), OmitPaidCreate: true})
	tools.RegisterAll(chatSrv, svc, cfg)

	h, err := newMCPHTTPHandlerWithSessions(cfg, mcpSrv, chatSrv, zerolog.Nop(), true, nil)
	require.NoError(t, err)
	ts := httptest.NewServer(h)
	defer ts.Close()

	mcpNames := listToolsOnPath(t, ts.URL+"/mcp", caller)
	chatNames := listToolsOnPath(t, ts.URL+config.ChatGPTEndpointPath, caller)
	require.Contains(t, mcpNames, "create_virtual_machine")
	require.Contains(t, mcpNames, "list_virtual_machines")
	require.NotContains(t, chatNames, "create_virtual_machine")
	require.Contains(t, chatNames, "list_virtual_machines")
	require.Contains(t, chatNames, "get_identity")
}

func listToolsOnPath(t *testing.T, url, caller string) []string {
	t.Helper()
	initBody, err := json.Marshal(initializeRPC())
	require.NoError(t, err)
	resp := postMCP(t, url, initBody, "Bearer "+caller)
	defer closeHTTPBody(resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	sid := resp.Header.Get(server.HeaderKeySessionID)
	require.NotEmpty(t, sid)

	listBody, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
	})
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(listBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+caller)
	req.Header.Set(server.HeaderKeySessionID, sid)
	listed, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer closeHTTPBody(listed)
	require.Equal(t, http.StatusOK, listed.StatusCode)
	raw, err := io.ReadAll(listed.Body)
	require.NoError(t, err)
	var msg map[string]any
	require.NoError(t, json.Unmarshal(raw, &msg), string(raw))
	result, ok := msg["result"].(map[string]any)
	require.True(t, ok, string(raw))
	toolsAny, ok := result["tools"].([]any)
	require.True(t, ok, string(raw))
	names := make([]string, 0, len(toolsAny))
	for _, item := range toolsAny {
		obj, ok := item.(map[string]any)
		require.True(t, ok)
		name, _ := obj["name"].(string)
		names = append(names, name)
	}
	return names
}

func mustMCPHTTPHandler(t *testing.T, cfg *config.Config, streamable bool) http.Handler {

	t.Helper()
	h, err := newMCPHTTPHandler(cfg, testMCPServer(), zerolog.Nop(), streamable)
	require.NoError(t, err)
	return h
}

func testMCPServer() *server.MCPServer {
	return mcpserver.NewServer(mcpserver.Options{
		Name:    "noderings-mcp",
		Version: "0.1.0",
		Logger:  zerolog.Nop(),
	})
}

func httpTestConfig(addr, callerToken string) *config.Config {
	cfg := config.Default()
	cfg.Transport = "streamable-http"
	cfg.HTTP.Address = addr
	cfg.HTTP.EndpointPath = "/mcp"
	cfg.HTTP.ServerAuthToken = callerToken
	cfg.Backend.GRPCAddress = "127.0.0.1:1"
	cfg.Backend.Token = "sa"
	cfg.Backend.OrganizationID = "11111111-1111-4111-8111-111111111111"
	return &cfg
}

func initializeRPC() map[string]any {
	return map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": mcp.LATEST_PROTOCOL_VERSION,
			"clientInfo": map[string]any{
				"name":    "test-client",
				"version": "0.0.1",
			},
			"capabilities": map[string]any{
				"tools": map[string]any{},
			},
		},
	}
}

func postMCP(t *testing.T, url string, body []byte, authHeader string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func closeHTTPBody(resp *http.Response) {
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
}

func readLineTimeout(t *testing.T, r io.Reader, d time.Duration) string {
	t.Helper()
	ch := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(r)
		if !sc.Scan() {
			if err := sc.Err(); err != nil {
				errCh <- err
				return
			}
			errCh <- io.EOF
			return
		}
		ch <- sc.Text()
	}()
	select {
	case line := <-ch:
		return line
	case err := <-errCh:
		require.NoError(t, err)
		return ""
	case <-time.After(d):
		t.Fatal("timeout reading stdio stdout")
		return ""
	}
}

func readSSEEventTimeout(t *testing.T, r io.Reader, d time.Duration) string {
	t.Helper()
	ch := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		var b strings.Builder
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			line := sc.Text()
			b.WriteString(line)
			b.WriteByte('\n')
			if strings.HasPrefix(line, "data:") {
				ch <- b.String()
				return
			}
		}
		if err := sc.Err(); err != nil {
			errCh <- err
			return
		}
		errCh <- io.EOF
	}()
	select {
	case event := <-ch:
		return event
	case err := <-errCh:
		require.NoError(t, err)
		return ""
	case <-time.After(d):
		t.Fatal("timeout reading SSE endpoint event")
		return ""
	}
}

func sseDataURL(t *testing.T, event, base string) string {
	t.Helper()
	for _, line := range strings.Split(event, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		path := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
			return path
		}
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		return strings.TrimRight(base, "/") + path
	}
	t.Fatalf("no data URL in SSE event: %q", event)
	return ""
}

func TestBackendReadyCheckDisabledIsNil(t *testing.T) {
	cfg := config.Default()
	require.Nil(t, backendReadyCheck(&cfg, &backend.Fake{}, zerolog.Nop()))
}

func TestBackendReadyCheckLogsOmitSecrets(t *testing.T) {
	const secret = "sa-jwt-value"
	var buf bytes.Buffer
	log := zerolog.New(&buf)
	cfg := config.Default()
	cfg.Health.BackendCheck = true
	check := backendReadyCheck(&cfg, &backend.Fake{
		HealthErr: fmt.Errorf("Authorization: Bearer %s", secret),
	}, log)
	require.NotNil(t, check)
	err := check(context.Background())
	require.Error(t, err)
	logs := buf.String()
	require.NotContains(t, logs, secret)
	require.NotContains(t, logs, "Bearer "+secret)
	require.Contains(t, logs, "REDACTED")
}
