package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"net/url"
	"strings"
	"testing"

	saml "github.com/crewjam/saml"
)

func TestParseJWKS(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	n := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
	jwks := map[string]any{"keys": []map[string]any{
		{"kty": "RSA", "kid": "k1", "n": n, "e": "AQAB"},
	}}
	data, _ := json.Marshal(jwks)
	keys, err := ParseJWKS(data)
	if err != nil {
		t.Fatal(err)
	}
	pk, ok := keys["k1"]
	if !ok {
		t.Fatal("kid k1 not parsed")
	}
	if pk.N.Cmp(key.N) != 0 || pk.E != 65537 {
		t.Fatalf("parsed key mismatch: E=%d", pk.E)
	}
}

func TestSAMLServiceProviderMetadata(t *testing.T) {
	key, cert, err := selfSignedSP("aigw-sp-test")
	if err != nil {
		t.Fatal(err)
	}
	acs, _ := url.Parse("https://cp.example/saml/acs")
	meta, _ := url.Parse("https://cp.example/saml/metadata")
	sp := &saml.ServiceProvider{
		EntityID:    meta.String(),
		Key:         key,
		Certificate: cert,
		MetadataURL: *meta,
		AcsURL:      *acs,
	}
	md := sp.Metadata()
	out, err := xml.Marshal(md)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "https://cp.example/saml/acs") {
		t.Fatalf("SP metadata missing ACS URL:\n%s", out)
	}
}
