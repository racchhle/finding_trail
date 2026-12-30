# FindingTrail

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

FindingTrail is a self-hosted workspace for authorized web and API security assessments. It helps pentesters and developers manage findings from initial discovery through evidence review, remediation, retesting, and reporting in one place.

FindingTrail is currently in early development. The default Docker Compose configuration is for local evaluation, not a hardened production deployment.

## Features

- Project-specific membership, roles, and asset scope.
- Manual findings, reviewed and redacted evidence, and severity validation.
- Scoped Nuclei JSONL import with preview and duplicate detection.
- Developer remediation, pentester retest, and preserved activity history.
- Project summaries and PDF reports with explicitly selected evidence.
- Limited HTTP baseline assessment workflows with job history and scheduling.
- Asset inventory, passive certificate observations, and package vulnerability advisory checks.

FindingTrail is designed for systems you own or have explicit permission to assess. Automated observations require human review; they do not establish that a vulnerability is confirmed or resolved.

## Architecture

```mermaid
flowchart LR
    User["Pentester / Developer"] --> Web["Vue 3 + TypeScript"]
    Web --> IdP["Keycloak / OIDC"]
    Web --> API["Go + Gin API"]
    API --> IdP
    API --> DB[("PostgreSQL")]
    Worker["Assessment worker"] --> DB
    Monitoring["Optional certificate monitoring"] --> DB
```

The application uses project-level authorization in the API; the worker and monitoring services are optional components of the local environment.

| Component | Technology |
| --- | --- |
| Web UI | Vue 3, TypeScript, Vite |
| Backend | Go, Gin |
| Database | PostgreSQL |
| Authentication | Keycloak, OpenID Connect |
| Local environment | Docker Compose |
| Optional monitoring | Cert Spotter, Prometheus |

## Project status

M1–M6 cover access and scope, manual findings, imports, remediation/retest, PDF reports, and limited assessment scheduling. Later work adds asset inventory and advisory checks. See the [product brief](docs/product-brief.md) and [changelog](CHANGELOG.md) for context.

- [Contributing](CONTRIBUTING.md)
- [Security policy](SECURITY.md)
- [Release readiness](docs/release-readiness.md)
- [MIT license](LICENSE)

## Run locally

Requires Docker with Compose v2 and Linux containers (Docker Desktop on Windows or macOS). This Compose stack is for local development; all published ports bind localhost.

Clone the repository first:

```sh
git clone https://github.com/racchhle/finding_trail.git
cd finding_trail
```

On Linux or macOS:

```sh
[ -f .env ] || cp .env.example .env
# Edit .env and replace placeholder passwords before the next command.
docker compose up --build -d
```

On Windows PowerShell:

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
# Replace placeholder passwords in .env before first use.
docker compose up --build -d
```

When upgrading an existing PostgreSQL volume from the authentication-only increment, set `FINDINGTRAIL_DB_PASSWORD` in .env, then provision the separate app database once:

```powershell
docker compose up -d postgres
docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U findingtrail -d postgres -f /docker-entrypoint-initdb.d/10-app.sql
docker compose up --build -d api web
```

The provisioning script is idempotent and preserves existing roles/databases/passwords. API startup applies its schema transactionally in the application database.

- Application: http://localhost:5173
- Keycloak administration: http://localhost:8080/admin/master/console/
- API liveness: http://localhost:8081/healthz
- PostgreSQL: 127.0.0.1:5432

Custom login appearance and activation for existing realms: [FindingTrail login theme](docs/login-theme.md).

## Automatic scans

M6 adds manual HTTP baseline scans, live result updates, daily/weekly WIB schedules, cancellation and history. See [scan operation and limits](docs/scanning.md) and [M6 verification](docs/m6-verification.md). Start the worker with `docker compose up --build -d api web scan-worker`.

## Garak report import

Check the local Garak installation with `docker compose run --rm garak --version`. The Compose service runs on demand with networking disabled.

In FindingTrail, open a project as a pentester and go to **Imports**. Choose **Garak report JSONL**, enter the HTTP(S) endpoint that was evaluated, and upload the `*.report.jsonl` file. Use the endpoint URL without credentials, query parameters, or a fragment, and make sure it matches an asset in the project scope. Preview the report, select the matching asset and final severity, review the results, and save them as drafts.

FindingTrail uses evaluation summaries with flagged outputs. It discards raw prompts and model responses from the import and leaves severity for the pentester to set. See the [Garak report format](https://reference.garak.ai/en/latest/reporting.html).

## Accounts and first project

Admin credentials in .env are for the master realm's administration console. Create application users in the **findingtrail** realm, enable them, and set a permanent password in Credentials (Temporary off). A user created in master cannot sign in to FindingTrail.

1. Sign in to FindingTrail and create a project. The creator becomes its pentester.
2. Add an IP/domain/subdomain/API asset in **Scope aset** with environment and optional ports/path.
3. Have a second application user log in and copy their ID from the account menu. In **Anggota**, add that ID with role **developer**. IDs must belong to accounts in the findingtrail realm; do not use usernames or master-realm IDs. Membership editing does not create a Keycloak account.
4. Open **Temuan**, create a manual draft, choose the asset, describe condition/observed impact/recommendation, and assign the developer. Select a VRT category or manual rating and record the final severity and rationale.
5. Open the draft and add evidence. Text must pass **Samarkan dan pratinjau**; inspect/edit personal data and confirm review. For screenshots, mask sensitive rectangles before saving. Text redaction covers common credential headers and JSON/query/form key patterns, not every possible secret encoding. Screenshot redaction is manual.
6. Record a validation decision and observed impact. High/Critical require evidence and severity reason. A catalogue deviation or manual/context-specific rating requires a reason. False positive requires a note.
7. The assigned developer can view validated findings and their reviewed evidence. Other project members do not automatically gain access to these findings. Drafts remain visible to pentesters only.

M5 PDF reporting is described below. Validated core fields and reviewed evidence remain read-only; M4 appends separate remediation/retest activity. Draft findings can be edited and evidence added. Project/member/asset deletion is not provided in this increment.

## Navicat

The existing `keycloak` database remains for Keycloak. Create a second PostgreSQL connection for application data:

| Setting | Value |
|---|---|
| Connection name | FindingTrail App |
| Host | 127.0.0.1 |
| Port | 5432 |
| Initial database | findingtrail |
| User | findingtrail_app |
| Password | FINDINGTRAIL_DB_PASSWORD from .env |

Open `findingtrail > public > Tables`: projects, members, assets, findings, evidence, validations, nuclei_results, finding_events, schema_migrations. Evidence screenshot bytes reside in the application database; download access is checked through the API. The application role is not a PostgreSQL superuser and does not own the Keycloak database.

## Nuclei JSONL import (M3)

1. Open a project as a pentester, then select **Imports**.
2. Choose a `.jsonl` report and select **Buat pratinjau**. Each nonempty line must be a Nuclei result object.
3. Inspect matched, unmatched, duplicate and malformed rows. Hostnames match exactly; register subdomains separately. IP matching does not resolve domain names. Ports, API scheme and path boundaries are enforced locally without contacting targets.
4. If multiple assets/environments match, select the correct one. Unknown source severity requires an explicit final draft rating. Unmatched rows cannot be selected: complete scope and preview again, or record a finding manually.
5. Choose up to 100 rows, acknowledge review, then **Simpan ... hasil sebagai draf**. Use **Buka temuan** to continue M2 evidence review and validation. Re-importing the same results does not duplicate or overwrite an existing draft/review.

Limits: UTF-8, 2 MiB per report, 1000 nonempty records, 128 KiB per line; 100 selections per commit, 10000 project assets and at most 20 matching candidates per result. Nested path encodings and overly ambiguous scope are flagged for manual review. Supported protocol types: http, headless, dns, tcp/network, ssl. Reports containing unsupported result types or negative matcher/error events show row-level errors.

The original file, request/response, extracted values and embedded templates are not stored. Imported metadata is redacted and source template/severity/endpoint preserved separately from editable finding fields. No source severity is presented as an observed impact or an automatic VRT rating. Raw evidence still needs the M2 review flow.

Try the synthetic [nuclei-demo.jsonl](examples/nuclei-demo.jsonl): first add an API asset `https://shop.example.test/api` with environment `staging` and blank additional ports/path. The sample includes a matched row, an out-of-scope row, an unknown severity and a duplicate. It contains fictional data and does not require running a scan.

The new `nuclei_results` table records project-specific fingerprints, source file hashes/line numbers and imported finding IDs. Migration 002 adds source provenance fields without resetting existing data. See [M3 contract](docs/m3-nuclei-import.md) and [verification](docs/m3-verification.md).

## Remediation and retest (M4)

Use two application accounts with project-specific roles: **pentester** and the assigned **developer**. Keycloak master-realm admin credentials are not application roles.

1. Complete the draft and validate it as **Terkonfirmasi**, with a developer assigned.
2. As pentester, open the finding and set concrete **Kriteria retest**. Assignment can be changed while Terkonfirmasi/Dalam Perbaikan; earlier activity remains.
3. As assigned developer, open the finding and save **Catat perbaikan**, optionally referencing a PR/commit/build. The first note starts **Dalam Perbaikan**.
4. The developer reads the criteria, confirms agreement, and sends **Minta retest** with readiness notes. Status becomes **Siap Retest**; the request stores that criteria snapshot and its remediation reference.
5. As pentester, record observed retest results. **Gagal** returns the finding to **Dalam Perbaikan**. **Lulus** closes it as **Ditutup** and records closure time.
6. After failure or reassignment, the assigned developer must save a new remediation note before requesting retest again. A later pass does not overwrite earlier failures, requests, criteria or notes.

Use **Riwayat perbaikan dan retest** to read the complete timeline; load older pages if needed. Pending retests and closed findings block conflicting changes. False positive remains a terminal validation decision, separate from closure after a passed retest. Reopening/cancelling a pending request is not included in this increment.

Changes use the current finding version. If another person/tab changes it, the API rejects a stale mutation; select **Muat ulang detail** before continuing. Credentials in notes, criteria and plain-text references are redacted with existing rules; review personal data before saving. References are displayed as text, without fetching external URLs.

Migration 003 preserves existing records and adds `finding_events` plus workflow fields. Activity is append-only through the application; retest results reference their original requests and only one result can exist per request. See [M4 contract](docs/m4-remediation-retest.md) and [verification](docs/m4-verification.md).

## Project summary and PDF reports (M5)

Open **Ringkasan** to view scope, severity, and status counts. Pentesters see the whole project; developers see only assigned non-draft findings.

As a project pentester, open **Laporan PDF**, select findings, then choose evidence individually. Nothing is selected by default. Review the included scope, finding details, and complete validation/remediation/retest history, acknowledge review, and select **Unduh laporan PDF**. Deselecting a finding also removes its selected evidence. You can export scope alone. The PDF includes only explicitly selected evidence, with a snapshot timestamp in WIB.

Limits: 50 findings, 50 evidence items, 500 scope assets, 400 KB serialized snapshot text/metadata, 1,000 history entries, 10 MiB images / 12 million decoded pixels, 150 pages, 25 MiB output. Two concurrent exports per API process. Reduce selections when a limit is exceeded; scope over 500 assets needs a future filtered export workflow. Export is authenticated, generated in memory, and not stored as a public file. See [M5 contract](docs/m5-reports.md) and [verification](docs/m5-verification.md).

## Verification commands

```powershell
# Backend unit + PostgreSQL integration tests, using only synthetic temporary projects.
docker run --rm --network finding_trail_default --env-file .env --env PGHOST=postgres --env PGDATABASE=findingtrail --env PGUSER=findingtrail_app --env PGSSLMODE=disable --mount type=bind,source="${PWD}/api",target=/app -w /app golang:1.26.11 sh -c 'export PGPASSWORD="$FINDINGTRAIL_DB_PASSWORD"; go test -tags integration ./... && go vet ./...'

# Frontend build and types.
docker run --rm --mount type=bind,source="${PWD}/web",target=/app -w /app node:22-alpine sh -c 'npm ci --ignore-scripts && npm test && npm run build && npm audit --audit-level=high'

# Real Keycloak protocol integration with two temporary accounts, cleaned up afterward.
docker run --rm --network finding_trail_default --env-file .env --mount type=bind,source="${PWD}/scripts",target=/tests,readonly node:22-alpine node /tests/smoke-auth.mjs
```

Tests create/delete only their own synthetic project records and temporary Keycloak users. No test authentication header is accepted by the production API. See [M2 contract](docs/m2-manual-findings.md) and [verification](docs/m2-verification.md).

```powershell
docker compose logs --tail 80 api keycloak
docker compose down
```

`down` keeps data volumes. Keep .env out of Git. This localhost development configuration is not a production deployment. Logout disables session refresh; stateless access tokens remain valid until their five-minute expiry.

## Cert Spotter monitoring

Start the optional local monitor with `docker compose --profile monitoring up -d --build certspotter certspotter-metrics certspotter-exporter certspotter-inventory prometheus`. New logs start at their current end. The monitor continues downloading new entries until stopped.

Edit `infra/certspotter/watchlist` to choose domains. The initial entry is SSLMate's public test domain. Use one name per line and prefix it with a dot to include its subdomains. Apply changes with `docker compose restart certspotter`. View certificate notifications with `docker compose logs certspotter`.

The inventory service reads saved certificate records every minute, including discoveries made while the service was offline. Concrete DNS names appear with source **Cert Spotter** in projects and environments with a matching scope domain. A wildcard alone does not identify a concrete host. During a domain scan, the worker queries crt.sh first. If that lookup fails, it uses Subfinder with crt.sh excluded. A successful empty response completes the lookup. The scan detail records the outcome and discovered hosts appear in the inventory.

Open [Prometheus](http://localhost:9090) and query `certspotter_log_max_sth_size - certspotter_log_download_position` for the download backlog per log. Metrics refresh every minute. To pause the monitor and retain its progress, run `docker compose stop certspotter certspotter-metrics certspotter-exporter certspotter-inventory prometheus`.

## License and third-party materials

Original FindingTrail code is licensed under the [MIT License](LICENSE). Third-party dependencies and bundled materials retain their respective licenses. In particular, the bundled Bugcrowd VRT catalogue remains under its [Apache 2.0 license](api/internal/workspace/VRT-LICENSE).

## Sources

- [Keycloak adapter / PKCE](https://www.keycloak.org/securing-apps/javascript-adapter)
- [Go OIDC verifier](https://pkg.go.dev/github.com/coreos/go-oidc/v3/oidc)
- [pgx PostgreSQL driver](https://github.com/jackc/pgx)
- [Bugcrowd VRT](https://github.com/bugcrowd/vulnerability-rating-taxonomy), bundled with its Apache 2.0 license. Baseline P1/P2/P3/P4/P5 map to Critical/High/Medium/Low/Info in FindingTrail; context-dependent entries have no automatic baseline.
