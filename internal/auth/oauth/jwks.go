package oauth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	jwksMaxBody     = 64 << 10
	jwksHTTPTimeout = 2 * time.Second
	jwksCacheTTL    = 5 * time.Minute
	jwksStaleMaxAge = 1 * time.Hour
)

type jwksDocument struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type jwksCache struct {
	mu        sync.Mutex
	keys      map[string]*ecdsa.PublicKey
	fetchedAt time.Time
	inflight  *sync.Once
	fetchErr  error
}

type jwksClient struct {
	url    string
	client *http.Client
	cache  jwksCache
}

func newJWKSClient(jwksURL string, insecureSkipVerify bool) (*jwksClient, error) {
	u, err := url.Parse(strings.TrimSpace(jwksURL))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid jwksURL")
	}
	switch u.Scheme {
	case "https":
		// ok
	case "http":
		if !isLoopbackHost(u.Hostname()) {
			return nil, fmt.Errorf("jwksURL must be https unless host is loopback")
		}
		if insecureSkipVerify {
			return nil, fmt.Errorf("jwksInsecureSkipVerify requires an https jwksURL")
		}
	default:
		return nil, fmt.Errorf("jwksURL must be http(s)")
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	if insecureSkipVerify {
		if transport.TLSClientConfig == nil {
			transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		} else {
			transport.TLSClientConfig = transport.TLSClientConfig.Clone()
		}
		transport.TLSClientConfig.InsecureSkipVerify = true
	}

	return &jwksClient{
		url: u.String(),
		client: &http.Client{
			Timeout:   jwksHTTPTimeout,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return fmt.Errorf("redirects not allowed")
			},
		},
	}, nil
}

func (c *jwksClient) key(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	if kid == "" {
		return nil, fmt.Errorf("missing kid")
	}
	if key, ok := c.cached(kid, false); ok {
		return key, nil
	}
	if err := c.refresh(ctx); err != nil {
		if key, ok := c.cached(kid, true); ok {
			return key, nil
		}
		return nil, err
	}
	if key, ok := c.cached(kid, false); ok {
		return key, nil
	}
	return nil, fmt.Errorf("unknown kid")
}

func (c *jwksClient) cached(kid string, allowStale bool) (*ecdsa.PublicKey, bool) {
	c.cache.mu.Lock()
	defer c.cache.mu.Unlock()
	if c.cache.keys == nil {
		return nil, false
	}
	age := time.Since(c.cache.fetchedAt)
	if age > jwksStaleMaxAge || (!allowStale && age > jwksCacheTTL) {
		return nil, false
	}
	key, ok := c.cache.keys[kid]
	return key, ok
}

func (c *jwksClient) refresh(ctx context.Context) error {
	c.cache.mu.Lock()
	if time.Since(c.cache.fetchedAt) < jwksCacheTTL && len(c.cache.keys) > 0 {
		c.cache.mu.Unlock()
		return nil
	}
	if c.cache.inflight == nil {
		c.cache.inflight = &sync.Once{}
	}
	once := c.cache.inflight
	c.cache.mu.Unlock()

	once.Do(func() {
		fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), jwksHTTPTimeout)
		defer cancel()
		err := c.fetch(fetchCtx)
		c.cache.mu.Lock()
		c.cache.fetchErr = err
		c.cache.inflight = nil
		c.cache.mu.Unlock()
	})

	c.cache.mu.Lock()
	defer c.cache.mu.Unlock()
	return c.cache.fetchErr
}

func (c *jwksClient) fetch(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("jwks fetch: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, jwksMaxBody+1))
	if err != nil {
		return fmt.Errorf("jwks read: %w", err)
	}
	if len(body) > jwksMaxBody {
		return fmt.Errorf("jwks body too large")
	}
	var doc jwksDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		return fmt.Errorf("jwks parse: %w", err)
	}
	keys := make(map[string]*ecdsa.PublicKey)
	for _, k := range doc.Keys {
		if k.Kty != "EC" || k.Crv != "P-256" || k.Alg != "ES256" || k.Kid == "" {
			continue
		}
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		pub, err := parseECDSAP256(k.X, k.Y)
		if err != nil {
			continue
		}
		keys[k.Kid] = pub
	}
	if len(keys) == 0 {
		return fmt.Errorf("jwks has no usable ES256 keys")
	}
	c.cache.mu.Lock()
	defer c.cache.mu.Unlock()
	c.cache.keys = keys
	c.cache.fetchedAt = time.Now()
	return nil
}

func parseECDSAP256(xB64, yB64 string) (*ecdsa.PublicKey, error) {
	xb, err := base64.RawURLEncoding.DecodeString(xB64)
	if err != nil {
		return nil, err
	}
	yb, err := base64.RawURLEncoding.DecodeString(yB64)
	if err != nil {
		return nil, err
	}
	x := new(big.Int).SetBytes(xb)
	y := new(big.Int).SetBytes(yb)
	if !elliptic.P256().IsOnCurve(x, y) {
		return nil, fmt.Errorf("point not on P-256")
	}
	return &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, nil
}

func isLoopbackHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
