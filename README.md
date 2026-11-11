# FindingTrail

Workspace pentest web & API. Repository name: `finding_trail`.

Implemented: M1 project/membership/scope foundation and M2 manual findings, reviewed evidence, VRT baseline severity and pentester validation. Stack: Vue 3 + TypeScript, Go + Gin, PostgreSQL and Keycloak.

## Run locally

Requires Docker Desktop with Linux containers. This Compose stack is for local development; all published ports bind localhost.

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

The provisioning script is idempotent and preserves existing roles/databases/passwords. API startup applies its schema transactionally in the application database. The local workspace has already been upgraded.

- Application: http://localhost:5173
- Keycloak administration: http://localhost:8080/admin/master/console/
- API liveness: http://localhost:8081/healthz
- PostgreSQL: 127.0.0.1:5432

## Accounts and first project

Admin credentials in .env are for the master realm's administration console. Create application users in the **findingtrail** realm, enable them, and set a permanent password in Credentials (Temporary off). A user created in master cannot sign in to FindingTrail.

1. Sign in to FindingTrail and create a project. The creator becomes its pentester.
2. Add an IP/domain/subdomain/API asset in **Scope aset** with environment and optional ports/path.
3. Have a second application user log in and copy their ID from the account menu. In **Anggota**, add that ID with role **developer**. IDs must belong to accounts in the findingtrail realm; do not use usernames or master-realm IDs. Membership editing does not create a Keycloak account.
4. Open **Temuan**, create a manual draft, choose the asset, describe condition/observed impact/recommendation, and assign the developer. Select a VRT category or manual rating and record the final severity and rationale.
5. Open the draft and add evidence. Text must pass **Samarkan dan pratinjau**; inspect/edit personal data and confirm review. For screenshots, mask sensitive rectangles before saving. Text redaction covers common credential headers and JSON/query/form key patterns, not every possible secret encoding. Screenshot redaction is manual.
6. Record a validation decision and observed impact. High/Critical require evidence and severity reason. A catalogue deviation or manual/context-specific rating requires a reason. False positive requires a note.
7. The assigned developer can view validated findings and their reviewed evidence. Other project members do not automatically gain access to these findings. Drafts remain visible to pentesters only.

M3 Nuclei import, M4 remediation/retest and M5 PDF reports remain upcoming. Validated records are read-only in M2; draft findings can be edited and evidence added. Project/member/asset deletion is not provided in this increment.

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

Open `findingtrail > public > Tables`: projects, members, assets, findings, evidence, validations, schema_migrations. Evidence screenshot bytes reside in the application database; download access is checked through the API. The application role is not a PostgreSQL superuser and does not own the Keycloak database.

## Verification commands

```powershell
# Backend unit + PostgreSQL integration tests, using only synthetic temporary projects.
docker run --rm --network finding_trail_default --env-file .env --env PGHOST=postgres --env PGDATABASE=findingtrail --env PGUSER=findingtrail_app --env PGSSLMODE=disable --mount type=bind,source="${PWD}/api",target=/app -w /app golang:1.26.11 sh -c 'export PGPASSWORD="$FINDINGTRAIL_DB_PASSWORD"; go test -tags integration ./... && go vet ./...'

# Frontend build and types.
docker run --rm --mount type=bind,source="${PWD}/web",target=/app -w /app node:22-alpine sh -c 'npm ci --ignore-scripts && npm run build && npm audit --audit-level=high'

# Real Keycloak protocol integration with two temporary accounts, cleaned up afterward.
docker run --rm --network finding_trail_default --env-file .env --mount type=bind,source="${PWD}/scripts",target=/tests,readonly node:22-alpine node /tests/smoke-auth.mjs
```

Tests create/delete only their own synthetic project records and temporary Keycloak users. No test authentication header is accepted by the production API. See [M2 contract](docs/m2-manual-findings.md) and [verification](docs/m2-verification.md).

```powershell
docker compose logs --tail 80 api keycloak
docker compose down
```

`down` keeps data volumes. Keep .env out of Git. This localhost development configuration is not a production deployment. Logout disables session refresh; stateless access tokens remain valid until their five-minute expiry.

## Sources

- [Keycloak adapter / PKCE](https://www.keycloak.org/securing-apps/javascript-adapter)
- [Go OIDC verifier](https://pkg.go.dev/github.com/coreos/go-oidc/v3/oidc)
- [pgx PostgreSQL driver](https://github.com/jackc/pgx)
- [Bugcrowd VRT](https://github.com/bugcrowd/vulnerability-rating-taxonomy), bundled with its Apache 2.0 license. Baseline P1/P2/P3/P4/P5 map to Critical/High/Medium/Low/Info in FindingTrail; context-dependent entries have no automatic baseline.