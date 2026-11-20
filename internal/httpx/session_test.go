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

func TestSessionBinderClaimAnonymous(t *testing.T) {
	b := NewSessionBinder(0)
	t.Cleanup(b.Close)
	b.BindIssued("sess-1", anonymousSessionFingerprint)

	require.True(t, b.ClaimAnonymous("sess-1", "fp-a"))
	require.True(t, b.CheckInbound("sess-1", "fp-a"))
	require.False(t, b.CheckInbound("sess-1", anonymousSessionFingerprint))
	require.False(t, b.ClaimAnonymous("sess-1", "fp-b"))
	require.False(t, b.ClaimAnonymous("missing", "fp-a"))
	require.True(t, b.ClaimAnonymous("", "fp-a"))
}

func TestSessionBinderDoesNotDowngradeAuthenticatedSession(t *testing.T) {
	b := NewSessionBinder(0)
	t.Cleanup(b.Close)
	b.BindIssued("sess-user", "fp-a")
	b.BindIssued("sess-user", anonymousSessionFingerprint)
	require.True(t, b.CheckInbound("sess-user", "fp-a"))
	require.False(t, b.CheckInbound("sess-user", anonymousSessionFingerprint))

	b.BindIssued("sess-user", "fp-b")
	require.True(t, b.CheckInbound("sess-user", "fp-a"))
	require.False(t, b.CheckInbound("sess-user", "fp-b"))

	b.BindIssued("sess-anon", anonymousSessionFingerprint)
	b.BindIssued("sess-anon", "fp-a")
	require.True(t, b.CheckInbound("sess-anon", "fp-a"))
}

func TestSessionBinderNoIdleKeepsForever(t *testing.T) {
	b := NewSessionBinder(0)
	t.Cleanup(b.Close)
	b.BindIssued("sess-1", "fp-a")
	require.True(t, b.CheckInbound("sess-1", "fp-a"))
	require.Equal(t, 1, b.len())
}
