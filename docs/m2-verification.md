# M1 completion and M2 verification

Date: 2026-11-11. Local Docker Desktop Linux containers.

Passed:

- Go tests including PostgreSQL integration and go vet.
- Scope validation: separate IP and domain, valid IPv6/API URL, invalid domain/IP mismatches, credential-bearing URLs, query-bearing URLs and invalid ports rejected.
- Project creation grants pentester membership; nonmembers cannot read project/assets/members. Developer cannot mutate members or scope; last pentester cannot be demoted.
- Draft finding access restricted to pentesters. Assigned developer can read after validation; unassigned developer cannot list/read finding/evidence/image. Cross-project direct image URL denied.
- Text credentials absent from stored evidence and endpoint: Authorization, Cookie/Set-Cookie, API key, query token, JSON string/numeric credentials and common camelCase, underscore, and hyphen key aliases. Normal evidence retained; repeated redaction stable.
- Screenshot accepted only as bounded PNG/JPEG with explicit review; invalid SVG rejected. Re-encoded PNG remains decodable and strips synthetic trailing metadata. Assigned developer can fetch image/png.
- High finding cannot confirm without evidence/severity reason. VRT baseline and final rating stored separately; catalogue deviation without reason rejected. False positive without note rejected. Validation history preserved. Validated draft editing and repeated validation rejected.
- Mutation removed the subject check from project membership: isolation test failed immediately (outsider got 200); original source restored and full integration suite passed.
- Vue TypeScript checking and production build passed.
- npm audit: zero vulnerabilities. govulncheck: zero reachable vulnerabilities and zero in imported packages; one advisory remains in required modules without vulnerable code called by the application. Container OS image audit not included.
- Real Keycloak protocol smoke passed for two distinct temporary accounts: PKCE, identity, refresh/logout, authenticated project list/catalog/redaction preview. Temporary accounts removed.
- Compose built/started updated API and Vue; PostgreSQL healthy; Keycloak accounts/database preserved.

Review: authorization exists at project and finding boundaries, screenshot storage is bounded/re-encoded, SQL is parameterized, secrets are excluded from Git, display text is escaped by Vue, catalogue source/license/version are retained. Migration transaction rolls back before its pool can close on an error.

Browser automation host remains unavailable in the connected tools. Actual visual rendering, pointer screenshot masking, keyboard flow and complete click-through have NOT been verified in a real browser. HTTP/API tests and a Vue build do not establish those UI properties. Refresh the local application for manual acceptance. M3-M5 are outside this increment.