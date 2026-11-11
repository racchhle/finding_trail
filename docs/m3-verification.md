# M3 verification

Date: 2026-11-11. Local Docker Desktop Linux containers.

Passed checks:

- Go parser tests: UTF-8 BOM, CRLF/blank lines and physical line numbers; malformed rows, failed matcher/error events, unknown severity, file/line/record limits and sanitized-field limits. Fingerprints exclude timestamps and distinguish target endpoints. Raw request/response fields are ignored.
- Scope tests: exact domain/subdomain/IP, normalized IPv6, known port constraints, API scheme/effective port, path-prefix boundary, traversal cleanup, nested encoding review and visible multi-environment ambiguity. Candidate lists are bounded.
- PostgreSQL integration: stateless preview; only selected rows create drafts; unmatched/invalid/forged asset/unknown-unrated selection rejects without partial findings; pentester role required; cross-project access denied.
- Same report/same logical result returns the existing finding ID. Later partial selections import remaining rows. Re-import does not overwrite pentester changes. Concurrent imports create one draft and skip one duplicate. Different projects retain separate deduplication state.
- Source template ID, source severity and redacted reported endpoint are distinct from editable title/endpoint/severity. No impact, assignee, VRT baseline or reviewed evidence is fabricated.
- Migration 002 applied to existing M2 schema. An isolated empty-schema test applied 001+002, then reopened the database without losing a synthetic existing record; isolated schema cleaned up afterward.
- Mutation broadened path matching from a slash boundary to a plain prefix. Tests rejected /api-evil and /api/v10 immediately. Original code restored; all backend unit/integration tests and go vet passed.
- Frontend node:test checks for eligible selection and commit payload passed; Vue TypeScript check and production build passed.
- npm audit: zero vulnerabilities. govulncheck: zero reachable/imported-package vulnerabilities; one required-module advisory with no affected symbol called. No new runtime dependencies. Container OS images not audited.
- Updated API and web containers built and started. Existing Keycloak protocol smoke verifies two accounts, refresh/logout and authenticated workspace routes, plus token/project denial on import preview.

Review covered parameterized SQL, project/role checks before parsing, bounded UTF-8 input and metadata, no network/template execution, escaped Vue text, omitted raw evidence, server-side scope revalidation, unique result key and serialized project transaction. Production authorization does not accept test identity headers.

Browser host is still unavailable in connected tooling (checked again in this turn). Visual rendering and complete file-picker/click-through have not been verified in a real browser. API/selection tests and a build do not establish those UI properties. Manual acceptance steps and fictional report are provided in README.