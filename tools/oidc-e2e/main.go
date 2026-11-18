// Command oidc-e2e drives a full OIDC authorization-code login against a real,
// separately-running third-party OIDC provider (the zitadel/oidc reference OP)
// and verifies the issued id_token with this project's own
// aigwidentity.Verifier against the OP's live JWKS. This exercises the Phase 8
// OIDC integration end to end against a real IdP (no mock, no in-process server).
package main

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"

	aigwidentity "github.com/ai-coding-governance/aigw/crates/aigw-identity"
)

func main() {
	issuer := envOr("OP_ISSUER", "http://localhost:9998")
	clientID, clientSecret := "web", "secret"
	redirect := "http://localhost:9999/auth/callback"
	username, password := envOr("OP_USER", "test-user2"), envOr("OP_PASS", "verysecure")

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	// 1) Start the auth-code flow; follow to the OP's login page.
	authURL := issuer + "/auth?" + url.Values{
		"client_id":     {clientID},
		"redirect_uri":  {redirect},
		"response_type": {"code"},
		"scope":         {"openid profile email"},
		"state":         {"e2e-state"},
	}.Encode()
	resp, err := client.Get(authURL)
	must(err)
	authReqID := resp.Request.URL.Query().Get("authRequestID")
	resp.Body.Close()
	if authReqID == "" {
		fatal("could not reach login page / no authRequestID (landed at %s)", resp.Request.URL)
	}
	fmt.Println("1) reached OP login page, authRequestID =", authReqID)

	// 2) Submit the login form; capture the redirect carrying the code.
	var code string
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Host == "localhost:9999" {
			code = req.URL.Query().Get("code")
			return http.ErrUseLastResponse
		}
		return nil
	}
	form := url.Values{"username": {username}, "password": {password}, "id": {authReqID}}
	resp, err = client.PostForm(issuer+"/login/username", form)
	must(err)
	resp.Body.Close()
	if code == "" {
		fatal("login did not yield an authorization code")
	}
	fmt.Println("2) logged in as", username, "- got authorization code")

	// 3) Exchange the code for tokens (real OP token endpoint).
	client.CheckRedirect = nil
	tokenReq := url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirect},
	}
	req, _ := http.NewRequest("POST", issuer+"/oauth/token", strings.NewReader(tokenReq.Encode()))
	req.SetBasicAuth(clientID, clientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = client.Do(req)
	must(err)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var tok struct {
		IDToken string `json:"id_token"`
	}
	must(json.Unmarshal(body, &tok))
	if tok.IDToken == "" {
		fatal("no id_token in token response: %s", body)
	}
	fmt.Println("3) token endpoint returned a real id_token")

	// 4) Verify the id_token with OUR verifier against the OP's LIVE JWKS.
	keys := fetchJWKS(issuer + "/keys")
	v := aigwidentity.Verifier{
		Issuer:   issuer + "/",
		Audience: clientID,
		KeyFunc: func(kid string) (*rsa.PublicKey, error) {
			if k, ok := keys[kid]; ok {
				return k, nil
			}
			return nil, fmt.Errorf("unknown kid %q", kid)
		},
	}
	claims, err := v.Verify(tok.IDToken)
	must(err)
	fmt.Printf("4) aigwidentity.Verifier VERIFIED id_token from real OP: sub=%q iss=%q\n", claims.Sub, claims.Iss)
	fmt.Println("RESULT: OIDC login against real third-party IdP VERIFIED ✓")
}

func fetchJWKS(uri string) map[string]*rsa.PublicKey {
	resp, err := http.Get(uri)
	must(err)
	defer resp.Body.Close()
	var doc struct {
		Keys []struct {
			Kid, N, E string
		} `json:"keys"`
	}
	must(json.NewDecoder(resp.Body).Decode(&doc))
	out := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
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

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func must(err error) {
	if err != nil {
		fatal("%v", err)
	}
}
func fatal(f string, a ...any) {
	fmt.Fprintf(os.Stderr, "FAIL: "+f+"\n", a...)
	os.Exit(1)
}
