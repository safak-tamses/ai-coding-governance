package aigwidentity

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func TestWorkspaceResolveTrusted(t *testing.T) {
	r := NewResolver(Device{DeviceID: "d1", OrganizationID: "o1", Subject: "u1"})
	if _, err := r.Resolve("/tmp/unregistered-xyz"); err != ErrWorkspaceNotRegistered {
		t.Fatalf("unregistered workspace must fail, got %v", err)
	}
	ws, err := r.RegisterWorkspace(t.TempDir(), "repo-1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := r.Resolve(ws.Root)
	if err != nil {
		t.Fatal(err)
	}
	if ctx.Subject != "u1" || ctx.RepositoryID != "repo-1" {
		t.Fatalf("unexpected context: %+v", ctx)
	}
}

func signJWT(t *testing.T, key *rsa.PrivateKey, claims Claims) string {
	t.Helper()
	enc := base64.RawURLEncoding.EncodeToString
	hdr, _ := json.Marshal(jwtHeader{Alg: "RS256", Kid: "k1", Typ: "JWT"})
	pl, _ := json.Marshal(claims)
	signing := enc(hdr) + "." + enc(pl)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signing + "." + enc(sig)
}

func TestJWTVerify(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	v := Verifier{
		Issuer:   "https://idp.example",
		Audience: "aigw",
		KeyFunc:  func(string) (*rsa.PublicKey, error) { return &key.PublicKey, nil },
	}
	tok := signJWT(t, key, Claims{Sub: "alice", Iss: "https://idp.example", Aud: "aigw", Exp: time.Now().Add(time.Hour).Unix()})
	c, err := v.Verify(tok)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	if c.Sub != "alice" {
		t.Fatalf("expected sub alice, got %q", c.Sub)
	}

	// Expired token rejected.
	exp := signJWT(t, key, Claims{Sub: "alice", Iss: "https://idp.example", Aud: "aigw", Exp: time.Now().Add(-time.Hour).Unix()})
	if _, err := v.Verify(exp); err != ErrExpiredToken {
		t.Fatalf("expected ErrExpiredToken, got %v", err)
	}

	// Wrong audience rejected.
	bad := signJWT(t, key, Claims{Sub: "alice", Iss: "https://idp.example", Aud: "other", Exp: time.Now().Add(time.Hour).Unix()})
	if _, err := v.Verify(bad); err != ErrClaimMismatch {
		t.Fatalf("expected ErrClaimMismatch, got %v", err)
	}
}

func TestCAIssueAndVerify(t *testing.T) {
	ca, err := NewCA("AIGW Test CA", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := ca.IssueDeviceCert("device-1", "org-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := ca.VerifyClientCert(cert.CertPEM); err != nil {
		t.Fatalf("issued cert must verify against CA: %v", err)
	}
	// A cert from a different CA must not verify.
	other, _ := NewCA("Rogue CA", time.Hour)
	rogue, _ := other.IssueDeviceCert("device-x", "org-x", time.Hour)
	if err := ca.VerifyClientCert(rogue.CertPEM); err == nil {
		t.Fatal("rogue cert must not verify against our CA")
	}
}
