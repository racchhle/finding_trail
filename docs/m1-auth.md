Historical increment: project/membership/scope work described below has since been implemented; see m2-manual-findings.md and m2-verification.md for the current state.

# M1, increment 1: Authentication

Approved input: product-brief.md. Stack: Vue 3 + TypeScript, Go + Gin, PostgreSQL, Keycloak.

## Scope

Login/logout via Authorization Code + PKCE S256; tokens remain in adapter memory. GET /api/me accepts only signed RS256 Keycloak access tokens with the exact issuer, audience findingtrail-api, future expiry and nonempty subject. Authentication failures return generic 401 responses with no token logging. GET /healthz is public liveness only.

Identity contract: /api/me returns {subject, issuer, username}. Identity is keyed by issuer and subject; username is display only. No email or password is collected by FindingTrail.

Web owns the Keycloak adapter inside useAuth; AuthPanel owns session UI; App composes the page. Requests use Vite's same-origin API proxy. Backend ports bind localhost, trusted proxies are disabled. The internal JWKS URL is trusted deployment config, never token-supplied. Production must use HTTPS with a proper reverse proxy and production Keycloak mode.

## Acceptance and verification

- Valid signed access token returns matching identity.
- Missing/malformed token, expired token, forged signature, wrong issuer/audience, empty subject and ID token return 401.
- Vue TypeScript checks and production build pass.
- Realm import enforces PKCE, exact local redirect/origin, and disables password grant/implicit flow.
- Browser login/logout and two distinct accounts are smoke tested when UI tooling permits.

## Remaining M1 scope

Project CRUD, membership, project-specific pentester/developer roles, PostgreSQL application schema, IP/domain/subdomain/API scope and cross-project authorization tests. PostgreSQL in this increment stores Keycloak data only. No application role is inferred from Keycloak realm roles. No project/finding/evidence endpoint exists yet.

M2-M5 remain as described in the product brief. This increment does not constitute M1 completion.