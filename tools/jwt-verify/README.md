# jwt-verify

Verifies an OIDC `id_token` (stdin) against a live provider's JWKS using this
project's own `aigwidentity.Verifier`. Works with any real IdP.

Verified 2026-11-18 against **Keycloak 26** (the enterprise IdP companies run)
via the resource-owner password grant, and against the **zitadel/oidc** OP via
the authorization-code flow — both real id_tokens verified against the live
`/certs` (JWKS) endpoints.

```bash
OP_ISSUER=http://localhost:8080/realms/aigw \
OP_JWKS=http://localhost:8080/realms/aigw/protocol/openid-connect/certs \
OP_AUDIENCE=aigw-client  go run ./tools/jwt-verify <<< "$ID_TOKEN"
# -> VERIFIED id_token from ... sub=... iss=... aud=...
```
