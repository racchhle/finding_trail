# M1 completion and M2 manual findings

Source of scope: approved product-brief.md. Keep existing working Keycloak login.

Build order: projects/membership -> assets -> manual findings -> evidence/review -> validation. Imports, remediation/retest and PDF remain M3-M5.

- Separate PostgreSQL database findingtrail, dedicated nonsuperuser findingtrail_app; existing Keycloak database/accounts untouched.
- Creator becomes project pentester. Membership is checked by the verified token subject on every project/finding/evidence request. Pentesters manage members and scope. Developers read only assigned non-draft findings. A project always retains a pentester.
- Assets: separate IP/domain/subdomain/API URL records, environment, optional ports/path. No network scanning or fetching user-provided target URLs. Reject URL credentials/query strings/fragments in scope entries.
- Manual findings: asset, endpoint, description, impact, recommendation, assignee, source severity (null for manual), VRT catalogue snapshot/rating, final severity, deviation reason. Draft can be edited. Confirmation requires complete content and an assignee; High/Critical require evidence plus severity reason. False positives require a reason. Validation history is preserved.
- Evidence: request/response, sqlmap summary, note, PNG/JPEG screenshot. Text credentials are redacted by the server before storage; explicit preview and manual edits allow personal-data review. Screenshots require manual redaction and reviewer confirmation, are bounded and re-encoded to remove metadata. Evidence access follows the finding's authorization.
- API list responses use {items,hasMore}, bounded pagination; mutations do not auto retry. Errors use {error:string}; 404 hides inaccessible resources, 403 denies member actions, 409 covers state conflicts.
- Vue auth owns one in-memory Keycloak instance; authenticated API function is passed to workspace components. Forms own their local state; project/finding selection coordinates data refresh. Escape text, avoid raw HTML rendering.

Verification: Go rules tests; PostgreSQL integration tests for cross-project IDOR, developer restrictions, asset validation, redaction at rest, validation rules and history; existing real-Keycloak protocol smoke; Vue typecheck/build; dependency audit. Browser verification where available, otherwise clearly report the limitation. Do not claim full M2 until these paths pass.
## Catalogue provenance

Official source: https://github.com/bugcrowd/vulnerability-rating-taxonomy (raw master/vulnerability-rating-taxonomy.json), downloaded 2026-11-11. The bundled snapshot's metadata release date is 2026-07-08. Original JSON is retained unmodified, with the upstream Apache 2.0 license in VRT-LICENSE. API flattens leaf IDs into category paths, retains upstream priority and uses explicit application mapping P1=Critical through P5=Info. Null/contextual priorities remain unrated until reviewed. Findings preserve source severity separately (null for manual), the snapshot version/baseline and the pentester's final severity/reason.

Snapshot SHA-256: de0ef852121210635be0f1571160d78253e51136fedd0cc92d5635804682a821

## API surface

All routes except healthz require a verified Keycloak access token. New routes:

- GET/POST /api/projects; GET /api/projects/:projectID
- GET/POST /api/projects/:projectID/members (POST upserts role, retaining at least one pentester)
- GET/POST /api/projects/:projectID/assets
- GET /api/catalog; POST /api/redactions {text} (preview only; no persistence)
- GET/POST /api/projects/:projectID/findings
- GET/PUT /api/projects/:projectID/findings/:findingID (PUT is full draft replacement)
- GET/POST .../findings/:findingID/evidence
- GET .../findings/:findingID/evidence/:evidenceID/file
- GET/POST .../findings/:findingID/validations

Persistent list routes accept limit 1..100 (default 50), offset 0..100000 and return {items,hasMore}. Catalogue is a finite bundled reference. POST mutations are not safe to retry blindly. Requests are bounded to 3 MiB; evidence text to 64 KiB; PNG/JPEG input to 2 MiB / four million pixels. Images are re-encoded as PNG, removing source metadata; re-encoded output is capped at 8 MiB. Image bytes are returned only after project + finding authorization. All authenticated responses are no-store.