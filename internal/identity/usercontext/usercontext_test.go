package usercontext

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func sign(secret []byte, claims Claims) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)
	body := header + "." + base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestVerifyAndReplay(t *testing.T) {
	secret := []byte(strings.Repeat("s", 32))
	verifier, err := New(secret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	claims := Claims{Iss: "liteaig", Aud: "liteaig-gateway", Sub: "user-1", TenantRef: "tenant", Exp: now.Add(time.Minute).Unix(), Iat: now.Unix(), Jti: "jti-1"}
	token := sign(secret, claims)
	got, err := verifier.Verify(token)
	if err != nil || got.Sub != "user-1" {
		t.Fatalf("claims=%+v err=%v", got, err)
	}
	if _, err := verifier.Verify(token); err != ErrReplay {
		t.Fatalf("replay err=%v", err)
	}
}

func TestRejectsBadClaims(t *testing.T) {
	secret := []byte(strings.Repeat("s", 32))
	verifier, err := New(secret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cases := []Claims{
		{Iss: "other", Aud: "liteaig-gateway", Sub: "u", TenantRef: "t", Exp: now.Add(time.Minute).Unix(), Iat: now.Unix(), Jti: "a"},
		{Iss: "liteaig", Aud: "other", Sub: "u", TenantRef: "t", Exp: now.Add(time.Minute).Unix(), Iat: now.Unix(), Jti: "b"},
		{Iss: "liteaig", Aud: "liteaig-gateway", Sub: "u", TenantRef: "t", Exp: now.Add(-time.Minute).Unix(), Iat: now.Unix(), Jti: "c"},
		{Iss: "liteaig", Aud: "liteaig-gateway", Sub: "", TenantRef: "t", Exp: now.Add(time.Minute).Unix(), Iat: now.Unix(), Jti: "d"},
	}
	for _, claims := range cases {
		if _, err := verifier.Verify(sign(secret, claims)); err == nil {
			t.Fatalf("claims accepted: %+v", claims)
		}
	}
}
