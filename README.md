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

### Sign in with a local account

1. In Swagger at `http://localhost:8080/swagger/`, run `POST /api/v1/auth/signup` with a name, an email address, and a password of at least 10 characters. For auth POST requests, set `X-CSRF-Protection` to `1`.
2. Open the verification email in Mailpit at `http://localhost:8025`, then copy its token into `POST /api/v1/auth/verify-email`.
3. Run `POST /api/v1/auth/login` with the same email and password. The browser stores the session cookies. Use the same browser and `localhost` address for `GET /api/v1/auth/me` and `POST /api/v1/auth/refresh`.
4. To test a reset, run `POST /api/v1/auth/forgot-password`. Submit the new Mailpit token and new password to `POST /api/v1/auth/reset-password`.

Set `SELF_SIGNUP_ENABLED=false` to disable public signup. The default signing key is generated on startup, so an API restart invalidates existing access JWTs. Set a stable `AUTH_JWT_SECRET` of at least 32 bytes to keep access JWTs valid across restarts.

Edit `api/internal/auth/queries.sql` and run `sqlc generate` from `api/` with sqlc 1.31.1 to regenerate the auth query bindings.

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
