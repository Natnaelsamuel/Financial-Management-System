# Financial Management System

Multi-tenant financial accounting for small companies. See the [Phase 1 plan](docs/PLAN.md).

## Start the local stack

Install Docker with the Compose v2 plugin and GNU Make. From the repository root, run `make up`. Copy `.env.example` to `.env` if you need to override the development defaults. Run `make down` to stop the stack and retain the local database volume.

- Web app at http://localhost:3000
- API health at http://localhost:8080/healthz and database readiness at http://localhost:8080/readyz
- Swagger UI at http://localhost:8080/swagger/
- Mailpit at http://localhost:8025 with SMTP on port `1025`
- PostgreSQL on port `5433`

`make up` applies pending migrations before starting the API. `make migrate` applies pending migrations separately. Run `make migrate-version` to check the current version while PostgreSQL is running. PostgreSQL initializes its role credentials only when it creates the data volume.

## Test the API in Swagger

Open Swagger UI while the API is running. Expand `GET /healthz` or `GET /readyz`, click **Try it out**, then click **Execute** to see the response status, body, and headers. Swagger UI reads the [OpenAPI specification](api/openapi.yaml) from the running API at `/openapi.yaml`.

## Run checks

Install Go 1.27.1, Node.js 24 with npm, and golangci-lint 2.15.0. Install the frontend dependencies and Playwright Chromium once per checkout.

```sh
npm --prefix web ci
cd web
npx playwright install --only-shell chromium
cd ..
make lint
make test
make build
```

`make test` runs the Go tests and the web smoke test. Keep Docker running so Testcontainers can start and clean up a disposable PostgreSQL 16 database. Playwright starts its own Next.js server on port `3100`. Set `PLAYWRIGHT_CHROMIUM_CHANNEL=chrome` in your environment to use an installed Google Chrome. `make seed` is available for future development fixtures.

For Go unit tests when Docker is stopped, run `(cd api && go test -short ./...)` from Bash.
