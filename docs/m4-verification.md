# M4 verification

Date: 2026-11-11. Local Docker Desktop Linux containers.

Passed:

- Full synthetic API lifecycle: confirmed finding, agreed criteria, fix 1, request 1, failed retest, changed criteria, fix 2, request 2, passed retest, closed. Both verdicts, remediation notes, requests and distinct criteria snapshots remain readable by the assigned developer. Existing reviewed evidence is unchanged.
- Failed retest clears the pending request and returns In progress. A new fix by the current assignee is required after failure/reassignment. Criteria acknowledgement and readiness/observation notes required.
- Developer cannot set criteria, assign users or self-approve a retest. Former assignee loses access after reassignment. Unassigned developer cannot read activity. Cross-project finding/activity/mutation paths return 404 even to a pentester of the other project.
- Pending retests block criteria, assignment and new remediation edits. Draft/false-positive/closed states reject M4 actions. No retest can close a finding without a matching current pending request.
- Missing/stale workflow versions and arbitrary status fields rejected. Two simultaneous verdicts yield one success and one conflict; only one result row references the request.
- Workflow text retains ordinary observations, strips credential patterns, rejects blank required text, NUL, oversized input and redaction expansion beyond bounds. Invalid actions create no activity.
- Mutation disabled the optimistic version guard; stale-request test failed immediately (201 instead of 409). Original code restored; all Go unit/integration tests passed, including M1-M3 regressions. go vet passed.
- Migration 003 tested on existing M3 schema and an isolated empty schema using 001+002+003. Reopening preserves synthetic data; self-referencing event/finding foreign keys allow cleanup of owned test projects. Isolated fixtures/schema removed.
- Frontend role/status policy tests, existing import selection tests, Vue TypeScript and production build passed. History is paginated newest first; actions refresh detail and use current version.
- npm audit: zero vulnerabilities. govulncheck: zero reachable or imported-package vulnerabilities; one required-module advisory without an affected symbol called. No new runtime dependencies. Container OS images not audited.
- Updated API/web containers built and started. Real Keycloak two-account smoke covers login, refresh/logout, workspace access plus protected workflow-history and retest routes.

Review: action-specific role guards, live membership/assignee checks under project-then-finding locks, version checks, server-owned status transitions, database transition/unique/same-finding foreign-key constraints, transactional event+state writes, bounded/redacted text and escaped UI output. Source/import provenance and M2 reviewed evidence are not mutated by workflow actions.

Browser host remains unavailable in connected tooling (checked in this turn). Actual browser layout, account switching and complete click-through have NOT been verified visually. API tests and Vue builds do not establish those UI properties. Manual acceptance steps are in README. M5 reporting remains separate.