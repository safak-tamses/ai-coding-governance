package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Stands up an in-process OIDC IdP (JWKS + token endpoint) and drives the full
// authorization-code callback, proving the OIDC login flow end-to-end without
// an external IdP.
func TestOIDCCallbackEndToEnd(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	enc := base64.RawURLEncoding.EncodeToString

	// Build a signed id_token.
	idToken := func(sub, iss, aud string) string {
		hdr, _ := json.Marshal(map[string]any{"alg": "RS256", "kid": "k1", "typ": "JWT"})
		cl, _ := json.Marshal(map[string]any{"sub": sub, "iss": iss, "aud": aud, "exp": time.Now().Add(time.Hour).Unix()})
		signing := enc(hdr) + "." + enc(cl)
		sum := sha256.Sum256([]byte(signing))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
		return signing + "." + enc(sig)
	}

	var issuer string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jwks":
			n := enc(key.N.Bytes())
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{
				{"kty": "RSA", "kid": "k1", "n": n, "e": "AQAB"},
			}})
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"id_token": idToken("alice@corp", issuer, "aigw")})
		}
	}))
	defer idp.Close()
	issuer = idp.URL

	o := &OIDC{
		issuer:   issuer,
		clientID: "aigw", redirect: "http://cp/auth/callback", audience: "aigw",
		authURL:  issuer + "/authorize",
		tokenURL: idp.URL + "/token",
		jwksURL:  idp.URL + "/jwks",
	}

	req := httptest.NewRequest("GET", "/auth/callback?code=abc123&state=xyz", nil)
	req.AddCookie(&http.Cookie{Name: "aigw_oidc_state", Value: "xyz"})
	rec := httptest.NewRecorder()
	o.callback(rec, req)

	if rec.Code != 200 {
		t.Fatalf("callback failed: %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "alice@corp") {
		t.Fatalf("expected authenticated subject alice@corp, got %s", rec.Body.String())
	}
}
