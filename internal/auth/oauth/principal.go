package oauth

import (
	"context"
	"time"
)

// Principal is the verified MCP access-token subject. Handlers never see the raw JWT.
type Principal struct {
	Issuer    string
	Subject   string
	JTI       string
	ClientID  string
	Scope     string
	OrgID     string
	OrgType   string
	ExpiresAt time.Time
}

// Validator verifies a raw Bearer access token.
type Validator interface {
	Validate(ctx context.Context, raw string) (Principal, error)
}
