# Verification: M1 authentication foundation

Verified locally on 2026-11-11 with Docker Desktop Linux containers.

- Go authentication tests passed: valid signed token accepted; expired token, incorrect issuer/audience, forged signature, missing subject, ID token and missing/malformed Authorization rejected.
- go vet passed.
- Mutation check inverted the Bearer token-type check: valid-token and ID-token tests failed as expected. Original source was restored and the full suite passed.
- Vue TypeScript checks and Vite production build passed.
- npm audit reported zero vulnerabilities.
- govulncheck after updating Go dependencies: zero reachable symbol vulnerabilities and zero vulnerabilities in imported packages. One advisory remains in required modules, with no vulnerable code called by this application. This does not audit container OS images.
- Web HTTP returned the application HTML, and the same-origin Vite API proxy returned 401 without credentials. Checked with the localhost Host header; internal Docker hostname remains blocked by Vite as expected.
- PostgreSQL healthy; Keycloak imported findingtrail realm; Compose built and started all services.
- Real Keycloak HTTP integration passed for two distinct temporary accounts: authorization code + PKCE S256, /api/me identity, refresh and logout. PKCE omission returns invalid_request; application password grant is disabled; unauthenticated API returns 401. Temporary users cleaned up.

Browser visual inspection and actual browser login navigation remain unverified: available Computer Use was stopped because it could not verify the browser URL. HTTP protocol checks do not establish UI behavior. Project authorization and scope are the next M1 increment, not completed by these checks.

Source review covers correctness, boundaries, escaping, secret handling, dependency audit and HTTP limits. No project data is exposed because this increment has no project endpoints. JWKS is fetched only from trusted deployment configuration and cached by the OIDC library. Application JWT issuer/audience/expiry/signature checks remain enabled.