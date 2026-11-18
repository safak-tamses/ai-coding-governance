package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"time"

	saml "github.com/crewjam/saml"
	samlsp "github.com/crewjam/saml/samlsp"

	aigwidentity "github.com/ai-coding-governance/aigw/crates/aigw-identity"
)

// OIDC/SAML single sign-on (master plan §12.1). OIDC implements the
// authorization-code login flow with JWKS-based id_token verification; SAML
// provides a real Service Provider (metadata + ACS) via crewjam/saml. Both are
// configured from the environment and return 503 when unconfigured, so the
// control plane runs without an IdP but is wired for one.
type OIDC struct {
	// OIDC config
	issuer       string
	clientID     string
	clientSecret string
	redirect     string
	authURL      string
	tokenURL     string
	jwksURL      string
	audience     string

	// SAML
	sp *saml.ServiceProvider
}

func env(k string) string { return os.Getenv(k) }

// LoadOIDC builds SSO config from the environment.
func LoadOIDC() *OIDC {
	o := &OIDC{
		issuer:       env("AIGW_OIDC_ISSUER"),
		clientID:     env("AIGW_OIDC_CLIENT_ID"),
		clientSecret: env("AIGW_OIDC_CLIENT_SECRET"),
		redirect:     env("AIGW_OIDC_REDIRECT"),
		authURL:      env("AIGW_OIDC_AUTH_URL"),
		tokenURL:     env("AIGW_OIDC_TOKEN_URL"),
		jwksURL:      env("AIGW_OIDC_JWKS_URL"),
		audience:     env("AIGW_OIDC_AUDIENCE"),
	}
	if sp, err := buildSAML(); err == nil {
		o.sp = sp
	}
	return o
}

func (o *OIDC) oidcConfigured() bool {
	return o.clientID != "" && o.authURL != "" && o.tokenURL != "" && o.jwksURL != ""
}

// Routes registers the SSO endpoints.
func (o *OIDC) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/login", o.login)
	mux.HandleFunc("GET /auth/callback", o.callback)
	mux.HandleFunc("GET /saml/metadata", o.samlMetadata)
	mux.HandleFunc("POST /saml/acs", o.samlACS)
}

func (o *OIDC) login(w http.ResponseWriter, r *http.Request) {
	if !o.oidcConfigured() {
		http.Error(w, "OIDC not configured", http.StatusServiceUnavailable)
		return
	}
	state := randID("state")
	http.SetCookie(w, &http.Cookie{Name: "aigw_oidc_state", Value: state, Path: "/", HttpOnly: true, MaxAge: 300})
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", o.clientID)
	q.Set("redirect_uri", o.redirect)
	q.Set("scope", "openid profile email")
	q.Set("state", state)
	http.Redirect(w, r, o.authURL+"?"+q.Encode(), http.StatusFound)
}

func (o *OIDC) callback(w http.ResponseWriter, r *http.Request) {
	if !o.oidcConfigured() {
		http.Error(w, "OIDC not configured", http.StatusServiceUnavailable)
		return
	}
	// Validate state against the cookie (CSRF protection).
	c, err := r.Cookie("aigw_oidc_state")
	if err != nil || r.URL.Query().Get("state") != c.Value {
		http.Error(w, "state mismatch", http.StatusBadRequest)
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "missing code", http.StatusBadRequest)
		return
	}
	// Exchange the authorization code for tokens.
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", o.redirect)
	form.Set("client_id", o.clientID)
	form.Set("client_secret", o.clientSecret)
	resp, err := http.PostForm(o.tokenURL, form)
	if err != nil {
		http.Error(w, "token exchange failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	var tok struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
	}
	body, _ := io.ReadAll(resp.Body)
	if err := json.Unmarshal(body, &tok); err != nil || tok.IDToken == "" {
		http.Error(w, "no id_token in response", http.StatusBadGateway)
		return
	}
	// Verify the id_token against the IdP JWKS.
	keys, err := fetchJWKS(o.jwksURL)
	if err != nil {
		http.Error(w, "jwks fetch failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	v := aigwidentity.Verifier{
		Issuer:   o.issuer,
		Audience: o.audience,
		KeyFunc: func(kid string) (*rsa.PublicKey, error) {
			if k, ok := keys[kid]; ok {
				return k, nil
			}
			return nil, fmt.Errorf("unknown kid")
		},
	}
	claims, err := v.Verify(tok.IDToken)
	if err != nil {
		http.Error(w, "id_token verification failed: "+err.Error(), http.StatusUnauthorized)
		return
	}
	writeJSON(w, 200, map[string]any{"authenticated_subject": claims.Sub, "issuer": claims.Iss})
}

// --- JWKS -------------------------------------------------------------------

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// ParseJWKS converts a JWKS document into RSA public keys by kid.
func ParseJWKS(data []byte) (map[string]*rsa.PublicKey, error) {
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	out := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" {
			continue
		}
		nb, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		eb, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			continue
		}
		e := 0
		for _, b := range eb {
			e = e<<8 | int(b)
		}
		out[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}
	}
	return out, nil
}

func fetchJWKS(uri string) (map[string]*rsa.PublicKey, error) {
	resp, err := http.Get(uri)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return ParseJWKS(data)
}

// --- SAML -------------------------------------------------------------------

// buildSAML constructs a Service Provider from env, or returns an error when
// unconfigured. AIGW_SAML_IDP_METADATA_FILE points to the IdP metadata XML;
// AIGW_SAML_ENTITY_ID / AIGW_SAML_ACS_URL / AIGW_SAML_METADATA_URL set the SP.
func buildSAML() (*saml.ServiceProvider, error) {
	idpFile := env("AIGW_SAML_IDP_METADATA_FILE")
	if idpFile == "" {
		return nil, fmt.Errorf("saml not configured")
	}
	idpXML, err := os.ReadFile(idpFile)
	if err != nil {
		return nil, err
	}
	idp, err := samlsp.ParseMetadata(idpXML)
	if err != nil {
		return nil, err
	}
	key, cert, err := selfSignedSP("aigw-sp")
	if err != nil {
		return nil, err
	}
	acs, _ := url.Parse(envOr("AIGW_SAML_ACS_URL", "http://localhost:8080/saml/acs"))
	meta, _ := url.Parse(envOr("AIGW_SAML_METADATA_URL", "http://localhost:8080/saml/metadata"))
	sp := &saml.ServiceProvider{
		EntityID:    envOr("AIGW_SAML_ENTITY_ID", meta.String()),
		Key:         key,
		Certificate: cert,
		MetadataURL: *meta,
		AcsURL:      *acs,
		IDPMetadata: idp,
	}
	return sp, nil
}

func (o *OIDC) samlMetadata(w http.ResponseWriter, _ *http.Request) {
	if o.sp == nil {
		http.Error(w, "SAML not configured", http.StatusServiceUnavailable)
		return
	}
	md := o.sp.Metadata()
	out, err := xml.MarshalIndent(md, "", "  ")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/samlmetadata+xml")
	_, _ = w.Write(out)
}

func (o *OIDC) samlACS(w http.ResponseWriter, r *http.Request) {
	if o.sp == nil {
		http.Error(w, "SAML not configured", http.StatusServiceUnavailable)
		return
	}
	// ParseResponse verifies the assertion signature against the IdP cert.
	assertion, err := o.sp.ParseResponse(r, []string{})
	if err != nil {
		http.Error(w, "invalid SAML response: "+err.Error(), http.StatusUnauthorized)
		return
	}
	subject := ""
	if assertion.Subject != nil && assertion.Subject.NameID != nil {
		subject = assertion.Subject.NameID.Value
	}
	writeJSON(w, 200, map[string]any{"authenticated_subject": subject})
}

// --- helpers ----------------------------------------------------------------

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// selfSignedSP generates an ephemeral SP signing key + certificate.
func selfSignedSP(cn string) (*rsa.PrivateKey, *x509.Certificate, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, err
	}
	return key, cert, nil
}
