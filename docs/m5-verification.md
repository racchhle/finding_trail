# M5 verification

Verified against local Docker services with synthetic temporary project records; fixtures clean up their own project UUIDs. The real-Keycloak smoke test creates two temporary accounts and deletes those accounts afterward. No user passwords/tokens are printed or committed.

- Backend: `go test -tags integration ./...` and `go vet ./...` passed. Coverage includes role-filtered summaries, false-positive counts, metadata-only evidence selector, explicit review, unique/bounded selections, real cross-project finding/evidence rejection, no implicit evidence, scope-only export, text budget, two-export concurrency limit, and internal snapshot membership checks. Existing M1-M4 tests passed.
- Workflow report integration creates scope and a finding, reviews two text evidence items and a screenshot, confirms the finding, records a failed retest then a passing retest, and exports only one text item plus that screenshot. Snapshot assertions exclude the unselected evidence title/text and the unselected finding. Credential redaction is retained.
- Mutation: inverted the explicit-review condition; `TestReportAccessAndSelection` failed because an unreviewed export became accepted. Restored the source and reran the full backend suite successfully.
- Frontend: all five Node tests and `vue-tsc --noEmit && vite build` passed. Selection-policy tests cover explicit evidence ownership, duplicates, and bounds. No new browser package was added.
- Dependencies: npm audit reports zero vulnerabilities. `govulncheck` reports zero affected symbols and zero vulnerable imported packages; one advisory exists in the required module graph but is not called/imported by this application. Added gopdf v0.36.0 (MIT) and x/image v0.48.0 (BSD-3-Clause, embedded Go fonts).
- Docker: API and web rebuilt and restarted successfully. Real Keycloak authorization-code/PKCE, refresh/logout, and report/summary/evidence-route 401/404 guards passed for two temporary accounts.
- PDF: final fictional sample rendered with Poppler and all five pages visually inspected. `scripts/verify-report-demo.py` confirms selected evidence, both retest results, closed/high counts, exactly one screenshot, no omitted marker/credential, headers/footers, and text bounding boxes within the page. No overlaps, clipped text, or broken screenshot layout observed.

Browser interaction/visual QA remains unverified: the computer-use inventory reports the browser access host unavailable. The complete workflow was exercised through HTTP integration, not by clicking through the UI. Local form/import edits present before M5 were preserved and excluded from M5 commits.

## Reproduce the fictional PDF

Run the standard backend verification command from README first. To write the demo fixture PDF, create `output/pdf` and run the integration test with a bind mount and an explicit QA path:

```powershell
New-Item -ItemType Directory -Force output/pdf,tmp/pdfs

docker run --rm --network finding_trail_default --env-file .env --env PGHOST=postgres --env PGDATABASE=findingtrail --env PGUSER=findingtrail_app --env PGSSLMODE=disable --env REPORT_QA_PATH=/qa/findingtrail-demo-report.pdf --mount type=bind,source="${PWD}/api",target=/app --mount type=bind,source="${PWD}/output/pdf",target=/qa -w /app golang:1.26.11 sh -c 'export PGPASSWORD="$FINDINGTRAIL_DB_PASSWORD"; go test -tags integration ./internal/workspace -run TestReportFullWorkflow -count=1'

# On a developer machine with Python and Poppler installed:
python scripts/verify-report-demo.py output/pdf/findingtrail-demo-report.pdf tmp/pdfs
```

Inspect every generated page PNG. QA artifacts are ignored by Git; production PDF export never writes files. This is still a localhost development deployment.
