// Command jwt-verify verifies an OIDC id_token (read from stdin) against a live
// provider's JWKS using this project's own aigwidentity.Verifier. It works with
// any standards-compliant OP (Keycloak, zitadel, Okta, Azure AD): set OP_ISSUER,
// OP_JWKS and OP_AUDIENCE. Proves the Phase 8 OIDC verification against real IdPs.
package main

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"

	aigwidentity "github.com/ai-coding-governance/aigw/crates/aigw-identity"
)

func main() {
	issuer := os.Getenv("OP_ISSUER")
	jwksURL := os.Getenv("OP_JWKS")
	audience := os.Getenv("OP_AUDIENCE")
	raw, _ := io.ReadAll(os.Stdin)
	idToken := strings.TrimSpace(string(raw))
	if issuer == "" || jwksURL == "" || idToken == "" {
		fmt.Fprintln(os.Stderr, "need OP_ISSUER, OP_JWKS and id_token on stdin")
		os.Exit(2)
	}
	keys := fetchJWKS(jwksURL)
	v := aigwidentity.Verifier{
		Issuer:   issuer,
		Audience: audience,
		KeyFunc: func(kid string) (*rsa.PublicKey, error) {
			if k, ok := keys[kid]; ok {
				return k, nil
			}
			return nil, fmt.Errorf("unknown kid %q", kid)
		},
	}
	claims, err := v.Verify(idToken)
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
	fmt.Printf("VERIFIED id_token from %s: sub=%q iss=%q aud=%v\n", issuer, claims.Sub, claims.Iss, claims.Aud)
}

func fetchJWKS(uri string) map[string]*rsa.PublicKey {
	resp, err := http.Get(uri)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	var doc struct {
		Keys []struct{ Kid, N, E, Kty string } `json:"keys"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&doc)
	out := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" {
			continue
		}
		nb, _ := base64.RawURLEncoding.DecodeString(k.N)
		eb, _ := base64.RawURLEncoding.DecodeString(k.E)
		e := 0
		for _, b := range eb {
			e = e<<8 | int(b)
		}
		out[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}
	}
	return out
}
