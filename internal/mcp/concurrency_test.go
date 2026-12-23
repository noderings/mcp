package mcpserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"

	"github.com/noderings/mcp/internal/mcp/toolerr"
)

func TestConcurrencyLimitMiddlewareCancelled(t *testing.T) {
	mw := concurrencyLimitMiddleware(1)
	started := make(chan struct{})
	release := make(chan struct{})
	hold := mw(func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		close(started)
		<-release
		return mcp.NewToolResultText(`{"ok":true}`), nil
	})
	go func() {
		_, _ = hold(context.Background(), mcp.CallToolRequest{})
	}()
	<-started
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := mw(func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		t.Fatal("cancelled request must not run")
		return nil, nil
	})(ctx, mcp.CallToolRequest{})
	require.NoError(t, err)
	require.True(t, res.IsError)
	require.NotEmpty(t, res.Content)
	text, ok := res.Content[0].(mcp.TextContent)
	require.True(t, ok)
	var te toolerr.Error
	require.NoError(t, json.Unmarshal([]byte(text.Text), &te))
	require.Equal(t, toolerr.CodeBackend, te.Code)
	require.Contains(t, te.Message, "cancelled")
	require.NotContains(t, te.Message, "concurrent")
}
