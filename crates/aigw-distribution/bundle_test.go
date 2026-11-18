package aigwdistribution

import (
	"encoding/json"
	"testing"
	"time"
)

func TestSignVerifyRoundTrip(t *testing.T) {
	pub, priv, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	policies := []json.RawMessage{json.RawMessage(`{"id":"p1"}`)}
	b := NewBundle(BundleMeta{
		BundleVersion: "1.0.0",
		TenantID:      "t1",
		IssuedAt:      time.Now(),
		ExpiresAt:     time.Now().Add(time.Hour),
		MinRuntime:    "0.1.0",
	}, policies)
	if err := b.Sign(priv); err != nil {
		t.Fatal(err)
	}
	if err := b.Verify(pub, time.Now()); err != nil {
		t.Fatalf("verify failed: %v", err)
	}
}

func TestTamperedBundleRejected(t *testing.T) {
	pub, priv, _ := GenerateKey()
	b := NewBundle(BundleMeta{BundleVersion: "1.0.0"}, []json.RawMessage{json.RawMessage(`{"id":"p1"}`)})
	_ = b.Sign(priv)
	// Tamper with policy content after signing.
	b.Policies[0] = json.RawMessage(`{"id":"evil"}`)
	if err := b.Verify(pub, time.Now()); err != ErrBadSignature {
		t.Fatalf("expected ErrBadSignature, got %v", err)
	}
}

func TestExpiredBundleRejected(t *testing.T) {
	pub, priv, _ := GenerateKey()
	b := NewBundle(BundleMeta{
		BundleVersion: "1.0.0",
		ExpiresAt:     time.Now().Add(-time.Minute),
	}, []json.RawMessage{json.RawMessage(`{"id":"p1"}`)})
	_ = b.Sign(priv)
	if err := b.Verify(pub, time.Now()); err != ErrExpired {
		t.Fatalf("expected ErrExpired, got %v", err)
	}
}
