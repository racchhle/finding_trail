# M6 verification — 2026-11-12

Implemented and running locally: API, Vue tab Scan, PostgreSQL queue/schedules and separate nonroot Nuclei worker. Default private-network allowlist is empty; no schedule was enabled for a real project and no external website was scanned during implementation.

## Passed

- Backend `go test -tags integration,scanreal ./... -count=1` and `go vet ./...`. Tests use disposable projects and real PostgreSQL. Fresh schema and repeated opening reach version 5; migration 004 adds scan data, 005 fixes deletion cascade.
- Target policy and gateway: host/port/path bounds, encoded traversal/controls, default protected IP denial, explicit lab allowlist, IPv4/IPv6 metadata and tunnel denial, outbound credential stripping, redirect non-following, response-size limits, caller cancellation and per-request authorization.
- API: pentester/developer/outsider isolation, nonexistent scan lookup, queue capacity, idempotent queued cancellation, stale schedule version rejection.
- Scheduler: Jakarta daily/weekly calculation, one catch-up after downtime, concurrent due processing without duplicate jobs, permission revocation, changed scope rejection, and an eligible project behind 100 capacity-blocked schedules.
- Worker: advisory ownership gates claims and outbound traffic; terminated former owners cannot claim or recover new work. Interrupted jobs recover to incomplete. Recovery uses the dedicated ownership connection. Takeover drains recent work before dispatch.
- Real Nuclei v3.11.1: synthetic HTTP fixture results are persisted while the scan is still running; scan repeat preserves reviewed title/severity; running cancellation and timeout work; explicit trailing-slash URLs retain semantics; private fixture is rejected without allowlist.
- Actual hardened worker container smoke: manual scan and an overdue daily scheduled repeat both completed. Ten synthetic targets, four bundled templates, 40 requests/run, 20 observations/run. Only 20 finding drafts existed after both runs; the scheduled run created no duplicates. Fixture project and containers cleaned successfully, verified zero synthetic projects remaining.
- Frontend: eight node:test tests passed, including polling no-overlap/disposal/error retry; vue-tsc + Vite build passed. npm audit reported zero vulnerabilities. Scan SFC served successfully through localhost.
- Real Keycloak smoke passed for two temporary accounts: PKCE, API identity, refresh/logout and protected route guards including scans/settings/schedules. Temporary accounts removed.
- Final Compose services are up: PostgreSQL, Keycloak, API, Vue web and scan-worker. Worker startup log confirms database readiness. Existing accounts, database volume and custom login theme preserved.

## Resource samples

Saved raw snapshots: [scan-measurements.json](../output/scan-measurements.json). These are Docker Desktop samples on the current machine; not a production sizing guarantee, true peak measurement, or a broad CVE scan.

| Item | Observed |
|---|---|
| Fixture | 10 HTTP targets, four repository templates, 5 requests/second, concurrency 2 |
| Manual duration | 8.135 seconds |
| Scheduled-repeat duration | 8.118 seconds |
| Worker idle RAM sample | 6.434 MiB |
| Highest worker RAM sample | 51.69 MiB |
| Highest worker CPU sample | 13.41% in docker stats |
| API idle RAM sample | 5.965 MiB |
| Keycloak idle RAM sample | 748.2 MiB |
| PostgreSQL idle RAM sample | 66.51 MiB |
| Web development server idle RAM sample | 90.11 MiB |
| Configured worker hard cap | 1 GiB RAM / 1 CPU, not measured consumption |

The web container still uses Vite development mode as before. OS, Docker, proxy/TLS, backups, production traffic, evidence/PDF workload and future template expansion are outside these samples. Use this baseline when discussing server sizing later.

## Review and limits

Independent adversarial review found actionable issues in cloud IPv6 metadata denial, encoded-newline target injection, trailing-slash handling, detached request cancellation, queue starvation, and worker ownership/recovery. Fixes were applied with regression tests. The user declined an additional cross-model review.

Visual desktop/mobile, keyboard and browser-console checks remain unverified. Browser control ended because the tool could not confidently determine the current Chrome URL for policy enforcement; no further browser interaction was attempted. HTTP delivery, frontend tests/build and the real scanner/API checks above do not substitute for visual QA.

This release scans a deliberately limited baseline. It does not claim comprehensive vulnerability coverage or automatic confirmation/closure of findings.
