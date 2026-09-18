package observability

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
)

// HashID is a hex SHA-256 of a correlation id (session ids in logs/traces).
func HashID(s string) string {
	if s == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

type requestMetaKey struct{}

// RequestMeta is correlation IDs for logs and spans. Never put tokens here.
type RequestMeta struct {
	RequestID string
	SessionID string
}

// WithRequestMeta stores request/session IDs on ctx.
func WithRequestMeta(ctx context.Context, meta RequestMeta) context.Context {
	return context.WithValue(ctx, requestMetaKey{}, meta)
}

// RequestMetaFrom returns correlation IDs previously stored on ctx.
func RequestMetaFrom(ctx context.Context) RequestMeta {
	meta, _ := ctx.Value(requestMetaKey{}).(RequestMeta)
	return meta
}
