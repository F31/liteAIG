// Package usercontext verifies the signed end-user context a backend sends
// alongside its API key. Only a verified context may drive user/org budgets.
package usercontext

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	HeaderName = "X-LiteAIG-User-Context"
	issuer     = "liteaig"
	audience   = "liteaig-gateway"
)

var (
	ErrMalformed = errors.New("malformed user context")
	ErrSignature = errors.New("user context signature invalid")
	ErrExpired   = errors.New("user context expired")
	ErrIssuer    = errors.New("user context issuer mismatch")
	ErrAudience  = errors.New("user context audience mismatch")
	ErrReplay    = errors.New("user context replay")
)

// Claims are the verified end-user facts used for attribution.
type Claims struct {
	Iss       string `json:"iss"`
	Aud       string `json:"aud"`
	Sub       string `json:"sub"`
	TenantRef string `json:"tenant_ref"`
	ProjectID string `json:"project_id"`
	Exp       int64  `json:"exp"`
	Iat       int64  `json:"iat"`
	Jti       string `json:"jti"`
}

// Verifier validates HMAC-SHA256 user-context tokens.
type Verifier struct {
	secret []byte
	now    func() time.Time
	mu     sync.Mutex
	// shortcut: replay IDs are process-local; use the shared coordinator when
	// multi-replica replay protection is required.
	seen map[string]time.Time
}

// New builds a verifier. The shared secret must be at least 32 bytes.
func New(secret []byte) (*Verifier, error) {
	if len(secret) < 32 {
		return nil, errors.New("user context secret must be at least 32 bytes")
	}
	copied := append([]byte(nil), secret...)
	return &Verifier{secret: copied, now: time.Now, seen: map[string]time.Time{}}, nil
}

// Verify validates the token signature, claims, and replay id.
func (v *Verifier) Verify(token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrMalformed
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, ErrMalformed
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if json.Unmarshal(headerBytes, &header) != nil || header.Alg != "HS256" {
		return nil, ErrMalformed
	}
	mac := hmac.New(sha256.New, v.secret)
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, mac.Sum(nil)) {
		return nil, ErrSignature
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrMalformed
	}
	var claims Claims
	if json.Unmarshal(payload, &claims) != nil {
		return nil, ErrMalformed
	}
	now := v.now()
	if claims.Iss != issuer {
		return nil, ErrIssuer
	}
	if claims.Aud != audience {
		return nil, ErrAudience
	}
	if claims.Exp == 0 || now.After(time.Unix(claims.Exp, 0)) || claims.Iat == 0 || claims.Iat > now.Add(time.Minute).Unix() {
		return nil, ErrExpired
	}
	if claims.Sub == "" || claims.TenantRef == "" || claims.Jti == "" {
		return nil, ErrMalformed
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for jti, exp := range v.seen {
		if now.After(exp) {
			delete(v.seen, jti)
		}
	}
	if _, exists := v.seen[claims.Jti]; exists {
		return nil, ErrReplay
	}
	v.seen[claims.Jti] = time.Unix(claims.Exp, 0)
	return &claims, nil
}
