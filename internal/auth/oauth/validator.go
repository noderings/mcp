package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	minTokenLen   = 20
	maxTokenLen   = 8 << 10
	clockSkew     = 30 * time.Second
	requiredScope = "mcp:tools"
)

// Config for the JWT validator.
type Config struct {
	Issuer                 string
	Resource               string
	JWKSURL                string
	JWKSInsecureSkipVerify bool
}

type jwtValidator struct {
	issuer   string
	resource string
	jwks     *jwksClient
}

// NewValidator builds an ES256 JWT validator backed by JWKS.
func NewValidator(cfg Config) (Validator, error) {
	issuer := strings.TrimSpace(cfg.Issuer)
	resource := strings.TrimSpace(cfg.Resource)
	if issuer == "" || resource == "" || strings.TrimSpace(cfg.JWKSURL) == "" {
		return nil, fmt.Errorf("oauth issuer, resource, and jwksURL are required")
	}
	jwks, err := newJWKSClient(cfg.JWKSURL, cfg.JWKSInsecureSkipVerify)
	if err != nil {
		return nil, err
	}
	return &jwtValidator{issuer: issuer, resource: resource, jwks: jwks}, nil
}

type mcpClaims struct {
	ClientID string `json:"client_id"`
	Scope    string `json:"scope"`
	OrgID    string `json:"org_id"`
	OrgType  string `json:"org_type"`
	jwt.RegisteredClaims
}

func (v *jwtValidator) Validate(ctx context.Context, raw string) (Principal, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) < minTokenLen || len(raw) > maxTokenLen {
		return Principal{}, fmt.Errorf("invalid token")
	}
	alg, kid, typ, err := peekHeader(raw)
	if err != nil {
		return Principal{}, fmt.Errorf("invalid token")
	}
	if !strings.EqualFold(alg, "ES256") {
		return Principal{}, fmt.Errorf("invalid token")
	}
	if !strings.EqualFold(typ, "at+jwt") {
		return Principal{}, fmt.Errorf("invalid token")
	}

	key, err := v.jwks.key(ctx, kid)
	if err != nil {
		// One refresh already happens inside key(); unknown kid fails closed.
		return Principal{}, fmt.Errorf("invalid token")
	}

	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"ES256"}),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(v.resource),
		jwt.WithLeeway(clockSkew),
		jwt.WithExpirationRequired(),
	)
	var claims mcpClaims
	tok, err := parser.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodECDSA); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return key, nil
	})
	if err != nil || !tok.Valid {
		return Principal{}, fmt.Errorf("invalid token")
	}
	if _, err := uuid.Parse(claims.Subject); err != nil {
		return Principal{}, fmt.Errorf("invalid token")
	}
	if _, err := uuid.Parse(claims.OrgID); err != nil {
		return Principal{}, fmt.Errorf("invalid token")
	}
	orgType := strings.ToLower(strings.TrimSpace(claims.OrgType))
	if orgType != "client" && orgType != "provider" {
		return Principal{}, fmt.Errorf("invalid token")
	}
	if !scopeContains(claims.Scope, requiredScope) {
		return Principal{}, fmt.Errorf("invalid token")
	}

	exp := time.Time{}
	if claims.ExpiresAt != nil {
		exp = claims.ExpiresAt.Time
	}
	return Principal{
		Issuer:    v.issuer,
		Subject:   claims.Subject,
		JTI:       claims.ID,
		ClientID:  claims.ClientID,
		Scope:     claims.Scope,
		OrgID:     claims.OrgID,
		OrgType:   orgType,
		ExpiresAt: exp,
	}, nil
}

func peekHeader(raw string) (alg, kid, typ string, err error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return "", "", "", fmt.Errorf("malformed")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", "", "", err
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(payload, &hdr); err != nil {
		return "", "", "", err
	}
	return hdr.Alg, hdr.Kid, hdr.Typ, nil
}

func scopeContains(scope, want string) bool {
	for _, part := range strings.Fields(scope) {
		if part == want {
			return true
		}
	}
	return false
}

// SessionFingerprint is the session binder subject for an OAuth principal.
func SessionFingerprint(p Principal) string {
	sum := sha256.Sum256([]byte(p.Issuer + "\n" + p.Subject + "\n" + p.OrgID + "\n" + p.ClientID))
	return hex.EncodeToString(sum[:])
}
