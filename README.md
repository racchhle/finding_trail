# FindingTrail

Workspace pentest web & API. Repo name: `finding_trail`.

Current increment: **M1 authentication foundation**. Vue 3 + TypeScript, Go + Gin, PostgreSQL and Keycloak. See [product brief](docs/product-brief.md) and [scope / acceptance](docs/m1-auth.md).

## Run locally

Requires Docker Desktop with Linux containers. All ports bind localhost. This Compose stack is for local development.

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
# Edit .env and replace both placeholder passwords.
docker compose up --build -d
```

Wait for Keycloak to finish importing the realm. Open http://localhost:8080, sign in to the admin console using .env, select realm `findingtrail`, and create two local test users (for example `pentester.demo` and `developer.demo`). Set their passwords using Credentials. No test passwords are stored in source. Account names do not assign application roles.

Open http://localhost:5173 and select **Masuk dengan Keycloak**. A successful login calls GET /api/me and shows the identity verified by the API. Test each account and logout. If Keycloak was still starting, reload the page.

- Web: http://localhost:5173
- Keycloak: http://localhost:8080
- API liveness: http://localhost:8081/healthz
- Protected endpoint without a token: http://localhost:8081/api/me (401 expected)

```powershell
docker compose logs --tail 80 api keycloak
docker compose down
```

`down` keeps the PostgreSQL volume. Realm import runs only for a realm that does not already exist; config changes require an intentional Keycloak update.

## Checks with Docker (no local Go/Node required)

```powershell
docker run --rm --mount type=bind,source="${PWD}/api",target=/app -w /app golang:1.26.11 go test ./...
docker run --rm --mount type=bind,source="${PWD}/api",target=/app -w /app golang:1.26.11 go vet ./...
docker run --rm --mount type=bind,source="${PWD}/web",target=/app -w /app node:22-alpine sh -c 'npm ci --ignore-scripts && npm run build'
```

The checked-in go.sum and package-lock.json pin dependency resolution. No authentication bypass or fake login is provided. Project membership and scope management are the next increment; project access isolation is not implemented yet.

## Official references

- [Keycloak JavaScript adapter / PKCE / in-memory tokens](https://www.keycloak.org/securing-apps/javascript-adapter)
- [Go OIDC verifier](https://pkg.go.dev/github.com/coreos/go-oidc/v3/oidc)
- [Vue Composition API](https://vuejs.org/guide/introduction.html)
## Local authentication integration check

After Compose is running and the realm is imported:

```powershell
docker run --rm --network finding_trail_default --env-file .env --mount type=bind,source="${PWD}/scripts",target=/tests,readonly node:22-alpine node /tests/smoke-auth.mjs
```

This check creates two synthetic temporary users, exercises real authorization code + PKCE, refresh and logout, verifies API identity and rejects disabled password grants, then deletes only its own temporary users. It does not replace browser UI verification. Local admin credentials are read from .env and never printed.

Logout prevents refresh of the session. Existing stateless access tokens remain valid until expiry (five minutes by default); immediate token revocation is not implemented in this increment.
## Navicat (PostgreSQL)

Create a PostgreSQL connection named `FindingTrail Local`:

- Host: `127.0.0.1`
- Port: `5432`
- Initial database: `keycloak`
- User: `findingtrail`
- Password: `POSTGRES_PASSWORD` from the local `.env` file

Select Test Connection, then open `keycloak` > `public` > Tables. PostgreSQL is published only on localhost. This database currently contains Keycloak tables; FindingTrail project/finding tables are not implemented yet. Change account data through Keycloak, not by editing its tables directly.