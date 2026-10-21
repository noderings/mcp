package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
)

// MinCallerTokenLen is required for every HTTP caller secret.
const MinCallerTokenLen = 32

type ctxKey int

const identityKey ctxKey = 1

// Identity is the authenticated MCP caller (HTTP) or process-local (stdio).
// HTTP Subject is the SHA-256 fingerprint of the matching caller secret
// (never the secret itself) so sessions and logs distinguish clients.
// OAuth mode sets Source "oauth" and fills UserID/OrgID/OrgType/ClientID.
type Identity struct {
	Subject  string
	Source   string // "http-bearer" | "stdio" | "oauth"
	UserID   string
	OrgID    string
	OrgType  string // "client" | "provider"
	ClientID string
}

// FromContext returns the caller identity or an error (fail closed).
func FromContext(ctx context.Context) (Identity, error) {
	v, ok := ctx.Value(identityKey).(Identity)
	if !ok || v.Subject == "" {
		return Identity{}, fmt.Errorf("unauthenticated")
	}
	return v, nil
}

// WithIdentity attaches identity to context.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey, id)
}

// TokenSource loads a secret from inline value or file (reread each call).
type TokenSource struct {
	mu    sync.Mutex
	value string
	file  string
}

func NewTokenSource(value, file string) *TokenSource {
	return &TokenSource{value: value, file: file}
}

func (t *TokenSource) Get() (string, error) {
	secrets, err := t.List()
	if err != nil {
		return "", err
	}
	switch len(secrets) {
	case 0:
		return "", fmt.Errorf("token source is empty")
	case 1:
		return secrets[0], nil
	default:
		return "", fmt.Errorf("token source must contain a single secret")
	}
}

func (t *TokenSource) raw() (string, error) {
	if t == nil {
		return "", fmt.Errorf("token source is nil")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.file != "" {
		b, err := os.ReadFile(t.file)
		if err != nil {
			return "", fmt.Errorf("read token file: %w", err)
		}
		return string(b), nil
	}
	return t.value, nil
}

// List returns secrets from the inline value or file (one per line; # comments skipped).
// The file is reread each call so rotation does not require a restart.
func (t *TokenSource) List() ([]string, error) {
	raw, err := t.raw()
	if err != nil {
		return nil, err
	}
	return ParseSecrets(raw), nil
}

// Match reports whether got equals one listed secret. Every secret is compared so
// timing does not reveal which entry matched. Returns the fingerprint of got.
func (t *TokenSource) Match(got string, minLen int) (string, bool, error) {
	wants, err := t.List()
	if err != nil {
		return "", false, err
	}
	ok := MatchSecret(got, wants, minLen)
	if !ok {
		return "", false, nil
	}
	return TokenFingerprint(got), true, nil
}

// ParseSecrets splits a token document into unique non-empty secrets.
func ParseSecrets(raw string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if _, dup := seen[line]; dup {
			continue
		}
		seen[line] = struct{}{}
		out = append(out, line)
	}
	return out
}

// MatchSecret is true if got equals one of wants (minLen, when > 0, is required
// for a want entry to be eligible). All eligible entries are compared.
func MatchSecret(got string, wants []string, minLen int) bool {
	if got == "" || len(wants) == 0 {
		return false
	}
	matched := false
	for _, want := range wants {
		if minLen > 0 && len(want) < minLen {
			continue
		}
		if EqualConstantTime(got, want) {
			matched = true
		}
	}
	return matched
}

// EqualConstantTime compares bearer token to expected secret.
// Both sides are hashed first so ConstantTimeCompare always sees equal-length
// digests (raw compare returns immediately on length mismatch).
func EqualConstantTime(got, want string) bool {
	if want == "" {
		return false
	}
	gotSum := sha256.Sum256([]byte(got))
	wantSum := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(gotSum[:], wantSum[:]) == 1
}

// ParseBearer extracts the token from an Authorization header value.
func ParseBearer(header string) (string, bool) {
	header = strings.TrimSpace(header)
	if header == "" {
		return "", false
	}
	const prefix = "Bearer "
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	tok := strings.TrimSpace(header[len(prefix):])
	if tok == "" {
		return "", false
	}
	return tok, true
}

// TokenFingerprint is a hex SHA-256 of the caller secret (never log the secret).
func TokenFingerprint(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CallerTokenLongEnough reports whether a caller secret meets MinCallerTokenLen.
func CallerTokenLongEnough(token string) bool {
	return len(token) >= MinCallerTokenLen
}
