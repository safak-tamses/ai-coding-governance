# oidc-e2e

Full OIDC authorization-code login against a **real, separately-running
third-party OIDC provider** (the zitadel/oidc reference OP), verifying the
issued id_token with this project's own `aigwidentity.Verifier` against the OP's
live JWKS. No mock, no in-process server. (master plan §8, §12.1)

```bash
# 1) install + run a real third-party OIDC provider (zitadel reference OP)
GOBIN=$PWD/bin go install github.com/zitadel/oidc/v3/example/server@v3.30.0
PORT=9998 ISSUER=http://localhost:9998/ ./bin/server &

# 2) drive the full login + verify with our own verifier
go run ./tools/oidc-e2e
# -> RESULT: OIDC login against real third-party IdP VERIFIED ✓
```

Verified 2026-11-18: login as test-user2, real id_token issued by the OP,
verified by aigwidentity.Verifier against the OP's live /keys JWKS (sub=id2).
A commercial IdP (Okta/Azure AD/Keycloak) plugs in by pointing `AIGW_OIDC_*` at
its endpoints — the protocol integration is identical.
