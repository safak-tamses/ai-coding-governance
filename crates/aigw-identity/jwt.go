package aigwidentity

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// OIDC/JWT verification (master plan §12.1). This validates RS256 bearer tokens
// against a resolver-provided RSA public key and checks standard claims. It is
// the trusted-identity source for the authenticated subject — the agent's own
// claimed identity is never used (§15.3).

var (
	ErrMalformedToken = errors.New("malformed JWT")
	ErrUnsupportedAlg = errors.New("unsupported JWT alg (want RS256)")
	ErrBadToken       = errors.New("JWT signature invalid")
	ErrExpiredToken   = errors.New("JWT expired")
	ErrClaimMismatch  = errors.New("JWT issuer/audience mismatch")
	ErrUnknownKey     = errors.New("no key for JWT kid")
)

// Claims is the subset of standard claims we verify.
type Claims struct {
	Sub string `json:"sub"`
	Iss string `json:"iss"`
	Aud any    `json:"aud"` // string or []string
	Exp int64  `json:"exp"`
	Iat int64  `json:"iat"`
}

func (c Claims) hasAudience(want string) bool {
	switch a := c.Aud.(type) {
	case string:
		return a == want
	case []any:
		for _, v := range a {
			if s, ok := v.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Typ string `json:"typ"`
}

// Verifier validates JWTs. KeyFunc resolves a kid to an RSA public key (a JWKS
// cache supplies this in production).
type Verifier struct {
	Issuer   string
	Audience string
	KeyFunc  func(kid string) (*rsa.PublicKey, error)
	Now      func() time.Time
}

func b64(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }

// Verify parses and validates a token, returning its claims.
func (v Verifier) Verify(token string) (Claims, error) {
	now := time.Now
	if v.Now != nil {
		now = v.Now
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, ErrMalformedToken
	}
	hb, err := b64(parts[0])
	if err != nil {
		return Claims{}, ErrMalformedToken
	}
	var h jwtHeader
	if err := json.Unmarshal(hb, &h); err != nil {
		return Claims{}, ErrMalformedToken
	}
	if h.Alg != "RS256" {
		return Claims{}, ErrUnsupportedAlg
	}
	pub, err := v.KeyFunc(h.Kid)
	if err != nil {
		return Claims{}, ErrUnknownKey
	}
	sig, err := b64(parts[2])
	if err != nil {
		return Claims{}, ErrMalformedToken
	}
	signing := parts[0] + "." + parts[1]
	sum := sha256.Sum256([]byte(signing))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig); err != nil {
		return Claims{}, ErrBadToken
	}
	pb, err := b64(parts[1])
	if err != nil {
		return Claims{}, ErrMalformedToken
	}
	var c Claims
	if err := json.Unmarshal(pb, &c); err != nil {
		return Claims{}, ErrMalformedToken
	}
	if c.Exp != 0 && now().Unix() > c.Exp {
		return Claims{}, ErrExpiredToken
	}
	if v.Issuer != "" && c.Iss != v.Issuer {
		return Claims{}, ErrClaimMismatch
	}
	if v.Audience != "" && !c.hasAudience(v.Audience) {
		return Claims{}, ErrClaimMismatch
	}
	return c, nil
}
