package oauth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestValidatorAcceptsES256(t *testing.T) {
	priv, pub := mustKey(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{jwkFromPub(t, pub, "k1")},
		})
	}))
	t.Cleanup(ts.Close)

	v, err := NewValidator(Config{
		Issuer:   "http://issuer.test",
		Resource: "http://127.0.0.1:8000/mcp",
		JWKSURL:  ts.URL,
	})
	require.NoError(t, err)

	const userID = "11111111-1111-1111-1111-111111111111"
	const orgID = "22222222-2222-2222-2222-222222222222"
	tok := mint(t, priv, "k1", jwt.MapClaims{
		"iss":       "http://issuer.test",
		"sub":       userID,
		"aud":       "http://127.0.0.1:8000/mcp",
		"exp":       time.Now().Add(5 * time.Minute).Unix(),
		"nbf":       time.Now().Add(-time.Minute).Unix(),
		"iat":       time.Now().Unix(),
		"jti":       "jti-1",
		"client_id": "noderings-mcp",
		"scope":     "mcp:tools",
		"org_id":    orgID,
		"org_type":  "client",
	})
	p, err := v.Validate(context.Background(), tok)
	require.NoError(t, err)
	require.Equal(t, userID, p.Subject)
	require.Equal(t, orgID, p.OrgID)
	require.Equal(t, "client", p.OrgType)
}

func TestValidatorRejectsWrongAlg(t *testing.T) {
	priv, pub := mustKey(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{jwkFromPub(t, pub, "k1")},
		})
	}))
	t.Cleanup(ts.Close)

	v, err := NewValidator(Config{
		Issuer:   "http://issuer.test",
		Resource: "http://127.0.0.1:8000/mcp",
		JWKSURL:  ts.URL,
	})
	require.NoError(t, err)

	// alg=none style: manually craft header
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"at+jwt"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"http://issuer.test","sub":"u","aud":"http://127.0.0.1:8000/mcp","exp":9999999999,"org_id":"o","org_type":"client","scope":"mcp:tools"}`))
	_, err = v.Validate(context.Background(), header+"."+payload+".")
	require.Error(t, err)

	_ = priv
}

func TestValidatorRejectsWrongAudience(t *testing.T) {
	priv, pub := mustKey(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{jwkFromPub(t, pub, "k1")},
		})
	}))
	t.Cleanup(ts.Close)

	v, err := NewValidator(Config{
		Issuer:   "http://issuer.test",
		Resource: "http://127.0.0.1:8000/mcp",
		JWKSURL:  ts.URL,
	})
	require.NoError(t, err)

	tok := mint(t, priv, "k1", jwt.MapClaims{
		"iss":      "http://issuer.test",
		"sub":      "user-1",
		"aud":      "http://127.0.0.1:20000",
		"exp":      time.Now().Add(5 * time.Minute).Unix(),
		"scope":    "mcp:tools",
		"org_id":   "org-1",
		"org_type": "client",
	})
	_, err = v.Validate(context.Background(), tok)
	require.Error(t, err)
}

func TestValidatorRejectsNonUUIDSubject(t *testing.T) {
	priv, pub := mustKey(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{jwkFromPub(t, pub, "k1")},
		})
	}))
	t.Cleanup(ts.Close)

	v, err := NewValidator(Config{
		Issuer:   "http://issuer.test",
		Resource: "http://127.0.0.1:8000/mcp",
		JWKSURL:  ts.URL,
	})
	require.NoError(t, err)

	tok := mint(t, priv, "k1", jwt.MapClaims{
		"iss":      "http://issuer.test",
		"sub":      "user-1",
		"aud":      "http://127.0.0.1:8000/mcp",
		"exp":      time.Now().Add(5 * time.Minute).Unix(),
		"scope":    "mcp:tools",
		"org_id":   "22222222-2222-2222-2222-222222222222",
		"org_type": "client",
	})
	_, err = v.Validate(context.Background(), tok)
	require.Error(t, err)
}

func mustKey(t *testing.T) (*ecdsa.PrivateKey, *ecdsa.PublicKey) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	return priv, &priv.PublicKey
}

func jwkFromPub(t *testing.T, pub *ecdsa.PublicKey, kid string) map[string]string {
	t.Helper()
	raw, err := pub.Bytes()
	require.NoError(t, err)
	require.Len(t, raw, 1+2*32)
	require.Equal(t, byte(4), raw[0])
	return map[string]string{
		"kty": "EC",
		"crv": "P-256",
		"kid": kid,
		"use": "sig",
		"alg": "ES256",
		"x":   base64.RawURLEncoding.EncodeToString(raw[1 : 1+32]),
		"y":   base64.RawURLEncoding.EncodeToString(raw[1+32:]),
	}
}

func mint(t *testing.T, priv *ecdsa.PrivateKey, kid string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	tok.Header["kid"] = kid
	tok.Header["typ"] = "at+jwt"
	s, err := tok.SignedString(priv)
	require.NoError(t, err)
	return s
}

func TestSessionFingerprintStable(t *testing.T) {
	p := Principal{Issuer: "iss", Subject: "sub", OrgID: "org", ClientID: "client-a"}
	require.Equal(t, SessionFingerprint(p), SessionFingerprint(p))
	require.NotEqual(t, SessionFingerprint(p), SessionFingerprint(Principal{Issuer: "iss", Subject: "sub", OrgID: "other", ClientID: "client-a"}))
	require.NotEqual(t, SessionFingerprint(p), SessionFingerprint(Principal{Issuer: "iss", Subject: "sub", OrgID: "org", ClientID: "client-b"}))
}

func TestNewJWKSClientRejectsInsecureSkipOnHTTP(t *testing.T) {
	_, err := newJWKSClient("http://127.0.0.1:20000/oauth/jwks", true)
	require.Error(t, err)
	require.Contains(t, err.Error(), "https")
}

func TestNewJWKSClientRejectsInsecureSkipOffLoopback(t *testing.T) {
	_, err := newJWKSClient("https://grpc-gateway:20000/oauth/jwks", true)
	require.Error(t, err)
	require.Contains(t, err.Error(), "loopback")
}

func TestNewJWKSClientAllowsInsecureSkipOnLoopbackHTTPS(t *testing.T) {
	_, err := newJWKSClient("https://127.0.0.1:20000/oauth/jwks", true)
	require.NoError(t, err)
}

func TestParseECDSAP256RejectsBadCoordinates(t *testing.T) {
	_, pub := mustKey(t)
	good := jwkFromPub(t, pub, "k1")
	_, err := parseECDSAP256(good["x"], good["y"])
	require.NoError(t, err)

	tooLong := base64.RawURLEncoding.EncodeToString(make([]byte, 33))
	_, err = parseECDSAP256(tooLong, good["y"])
	require.Error(t, err)

	_, err = parseECDSAP256(good["x"], base64.RawURLEncoding.EncodeToString([]byte{0}))
	require.Error(t, err)
}
