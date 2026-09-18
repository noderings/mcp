package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSessionBinderExpiresIdle(t *testing.T) {
	b := NewSessionBinder(time.Minute)
	t.Cleanup(b.Close)

	now := time.Unix(1_700_000_000, 0)
	b.now = func() time.Time { return now }

	b.BindIssued("sess-1", "fp-a")
	require.True(t, b.CheckInbound("sess-1", "fp-a"))

	now = now.Add(time.Minute + time.Second)
	require.False(t, b.CheckInbound("sess-1", "fp-a"))
	require.Equal(t, 0, b.len())
}

func TestSessionBinderExpireSweep(t *testing.T) {
	b := NewSessionBinder(time.Minute)
	t.Cleanup(b.Close)

	now := time.Unix(1_700_000_000, 0)
	b.now = func() time.Time { return now }
	b.BindIssued("sess-1", "fp-a")
	b.BindIssued("sess-2", "fp-b")
	require.Equal(t, 2, b.len())

	b.expire(now.Add(time.Minute + time.Second))
	require.Equal(t, 0, b.len())
}

func TestSessionIDFromRequestHeaderAndSSEQuery(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp?sessionId=from-query", nil)
	req.Header.Set(sessionHeader, "from-header")
	require.Equal(t, "from-header", sessionIDFromRequest(req))

	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp?sessionId=from-query", nil)
	require.Empty(t, sessionIDFromRequest(req), "streamable HTTP must ignore query sessionId")

	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp/message?sessionId=sse-sess", nil)
	require.Equal(t, "sse-sess", sessionIDFromRequest(req))

	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/mcp/message?sessionId=a%2Fb", nil)
	require.Equal(t, "a/b", sessionIDFromRequest(req))
}

func TestSessionBinderNoIdleKeepsForever(t *testing.T) {
	b := NewSessionBinder(0)
	t.Cleanup(b.Close)
	b.BindIssued("sess-1", "fp-a")
	require.True(t, b.CheckInbound("sess-1", "fp-a"))
	require.Equal(t, 1, b.len())
}
