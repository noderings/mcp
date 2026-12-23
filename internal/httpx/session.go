package httpx

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const sessionHeader = "Mcp-Session-Id"

// anonymousSessionFingerprint marks a session created by OAuth catalog
// discovery, which has no bearer token. It is not a digest, so it cannot
// collide with a caller-token or OAuth session fingerprint (both hex SHA-256).
// The session is not a credential: tool calls still require an access token,
// and the first valid token adopts the session.
const anonymousSessionFingerprint = "anonymous"

type sessionBinding struct {
	fingerprint string
	seen        time.Time
}

// SessionBinder binds issued MCP session IDs to a caller-token fingerprint.
// The map is process-local. Multi-replica HTTP requires session affinity (Q6).
// Idle entries are reaped when idleTimeout > 0 (should match session.idleTimeout).
type SessionBinder struct {
	mu          sync.Mutex
	sessions    map[string]sessionBinding
	idleTimeout time.Duration
	now         func() time.Time
	cancel      context.CancelFunc
}

func NewSessionBinder(idleTimeout time.Duration) *SessionBinder {
	ctx, cancel := context.WithCancel(context.Background())
	b := &SessionBinder{
		sessions:    make(map[string]sessionBinding),
		idleTimeout: idleTimeout,
		now:         time.Now,
		cancel:      cancel,
	}
	if idleTimeout > 0 {
		go b.reapLoop(ctx)
	}
	return b
}

// Close stops the reaper goroutine.
func (b *SessionBinder) Close() {
	if b == nil || b.cancel == nil {
		return
	}
	b.cancel()
}

// CheckInbound rejects a presented session that was never issued for this fingerprint.
// An empty session ID is allowed (initialize). Idle sessions are treated as unknown.
func (b *SessionBinder) CheckInbound(sessionID, fingerprint string) bool {
	return b.check(sessionID, fingerprint, false)
}

// ClaimAnonymous accepts a session already bound to fingerprint, and adopts a
// discovery session (anonymousSessionFingerprint) for that fingerprint.
// It does not move a session from one caller to another.
func (b *SessionBinder) ClaimAnonymous(sessionID, fingerprint string) bool {
	return b.check(sessionID, fingerprint, true)
}

func (b *SessionBinder) check(sessionID, fingerprint string, claimAnonymous bool) bool {
	if b == nil || sessionID == "" {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	bound, ok := b.sessions[sessionID]
	if !ok {
		return false
	}
	now := b.now()
	if b.idleTimeout > 0 && now.Sub(bound.seen) > b.idleTimeout {
		delete(b.sessions, sessionID)
		return false
	}
	if bound.fingerprint != fingerprint {
		canAdopt := claimAnonymous &&
			fingerprint != "" &&
			fingerprint != anonymousSessionFingerprint &&
			bound.fingerprint == anonymousSessionFingerprint
		if !canAdopt {
			return false
		}
		bound.fingerprint = fingerprint
	}
	bound.seen = now
	b.sessions[sessionID] = bound
	return true
}

// BindIssued records a session ID returned by the MCP transport for this fingerprint.
// An anonymous discovery response must not replace an authenticated binding, and
// one caller must not replace another's. Adoption of a discovery session happens
// in ClaimAnonymous, under the same lock, before the handler runs.
func (b *SessionBinder) BindIssued(sessionID, fingerprint string) {
	if b == nil || sessionID == "" || fingerprint == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sessions == nil {
		b.sessions = make(map[string]sessionBinding)
	}
	if prev, ok := b.sessions[sessionID]; ok && prev.fingerprint != fingerprint {
		if prev.fingerprint != anonymousSessionFingerprint || fingerprint == anonymousSessionFingerprint {
			return
		}
	}
	b.sessions[sessionID] = sessionBinding{fingerprint: fingerprint, seen: b.now()}
}

func (b *SessionBinder) reapLoop(ctx context.Context) {
	interval := b.idleTimeout / 4
	if interval < time.Second {
		interval = time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			b.expire(b.now())
		}
	}
}

func (b *SessionBinder) expire(now time.Time) {
	if b.idleTimeout <= 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, bound := range b.sessions {
		if now.Sub(bound.seen) > b.idleTimeout {
			delete(b.sessions, id)
		}
	}
}

func (b *SessionBinder) len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.sessions)
}

var sessionIDInBody = regexp.MustCompile(`sessionId=([^&\s\r\n]+)`)

type sessionCapture struct {
	http.ResponseWriter
	binder *SessionBinder
	fp     string
	id     string
}

func (w *sessionCapture) bind(id string) {
	if id == "" || w.fp == "" {
		return
	}
	w.id = id
	w.binder.BindIssued(id, w.fp)
}

func (w *sessionCapture) WriteHeader(code int) {
	if s := strings.TrimSpace(w.Header().Get(sessionHeader)); s != "" {
		w.bind(s)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *sessionCapture) Write(p []byte) (int, error) {
	if w.id == "" {
		if s := strings.TrimSpace(w.Header().Get(sessionHeader)); s != "" {
			w.bind(s)
		} else if strings.Contains(w.Header().Get("Content-Type"), "text/event-stream") {
			if s := extractSessionID(string(p)); s != "" {
				w.bind(s)
			}
		}
	}
	return w.ResponseWriter.Write(p)
}

func (w *sessionCapture) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func extractSessionID(s string) string {
	m := sessionIDInBody.FindStringSubmatch(s)
	if len(m) != 2 {
		return ""
	}
	raw := m[1]
	decoded, err := url.QueryUnescape(raw)
	if err != nil {
		return strings.TrimSpace(raw)
	}
	return strings.TrimSpace(decoded)
}

func issuedSessionID(w http.ResponseWriter, cap *sessionCapture) string { //nolint:revive // redefines-builtin-id: cap is short for capture; the builtin is not used here
	if cap != nil && cap.id != "" {
		return cap.id
	}
	if w != nil {
		if s := strings.TrimSpace(w.Header().Get(sessionHeader)); s != "" {
			return s
		}
	}
	return ""
}

func sessionIDFromRequest(r *http.Request) string {
	if r == nil {
		return ""
	}
	if s := strings.TrimSpace(r.Header.Get(sessionHeader)); s != "" {
		return s
	}
	// mcp-go SSE message POSTs put the session id in the query string.
	// Streamable HTTP uses Mcp-Session-Id only — ignore query sessionId there
	// so proxies/access logs of /mcp are not a session oracle.
	if !isSSEMessagePath(r.URL.Path) {
		return ""
	}
	raw := r.URL.Query().Get("sessionId")
	if raw == "" {
		return ""
	}
	decoded, err := url.QueryUnescape(raw)
	if err != nil {
		return strings.TrimSpace(raw)
	}
	return strings.TrimSpace(decoded)
}

func isSSEMessagePath(path string) bool {
	return strings.HasSuffix(path, "/message")
}
