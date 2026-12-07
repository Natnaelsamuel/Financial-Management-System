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

## Use the web app

Open the web app at `http://localhost:3000`. Create an account, open the verification link in Mailpit, and sign in. The app lets you register a company or select an existing membership from the sidebar. Pending, rejected, and suspended companies display their status on a dedicated page. Use the theme button to switch between light and dark appearances.

The web app sends API requests to `/api/v1` on the same origin. Next.js rewrites them to Go. If you run Next.js directly, set `API_PROXY_TARGET` to the API origin when starting it. Compose configures the target automatically. Set `WEB_PUBLIC_URL` for the Go API if verification and password reset links need a different browser-facing origin. Sign in again after upgrading from a version that set cookies only under `/api/v1`.

The platform workspace opens on the approval queue. Review a registration to approve or reject it, or filter the list by status to suspend or reactivate a company. Once approved, the company admin opens the setup wizard, saves the profile and accounting preferences, and applies a starter template or imports a chart.

Company admins can edit settings, manage members and invitations, and maintain the chart from the workspace. Finance members can browse the chart and see the audit entries they are allowed to view. Use the audit log filters and **View changes** to compare before and after values.

Company admins can apply the **Service business** or **Trading business** draft template to an empty chart. CSV import accepts UTF-8 files up to 2 MiB with `code`, `name`, and `type` headings. Optional headings are `subtype`, `parent_code`, and `is_postable`. Set `is_postable` to `false` on header accounts. A parent can appear anywhere in the file or already exist in the company chart. The preview shows row issues and warns if the resulting chart is missing cash, bank, accounts receivable, accounts payable, or retained earnings. Confirmation validates the file again and saves the entire batch only if every row passes.

Use **Export CSV** on the chart page as a company admin or finance member. The download uses the import columns and includes inactive accounts. Import recreates the chart structure with new IDs, active status, and `is_system` set to `false`. The 2 MiB upload limit applies when reimporting an export.

The sign-in screen uses an [architectural photograph from Unsplash](https://images.unsplash.com/photo-1487958449943-2429e8be8625).

## Test the API in Swagger

Open Swagger UI while the API is running. Expand `GET /healthz` or `GET /readyz`, click **Try it out**, then click **Execute** to see the response status, body, and headers. Swagger UI reads the [OpenAPI specification](api/openapi.yaml) from the running API at `/openapi.yaml`.

### Sign in with a local account

1. In Swagger at `http://localhost:8080/swagger/`, run `POST /api/v1/auth/signup` with a name, an email address, and a password of at least 10 characters. For auth POST requests, set `X-CSRF-Protection` to `1`.
2. Open the verification email in Mailpit at `http://localhost:8025`, then copy its token into `POST /api/v1/auth/verify-email`.
3. Run `POST /api/v1/auth/login` with the same email and password. The browser stores the session cookies. Use the same browser and `localhost` address for `GET /api/v1/auth/me` and `POST /api/v1/auth/refresh`.
4. To test a reset, run `POST /api/v1/auth/forgot-password`. Submit the new Mailpit token and new password to `POST /api/v1/auth/reset-password`.

Set `SELF_SIGNUP_ENABLED=false` to disable public signup. The default signing key is generated on startup, so an API restart invalidates existing access JWTs. Set a stable `AUTH_JWT_SECRET` of at least 32 bytes to keep access JWTs valid across restarts.

Edit `api/internal/auth/queries.sql` and run `sqlc generate` from `api/` with sqlc 1.31.1 to regenerate the auth query bindings.

### Register and select a company

1. Verify an account and log in through Swagger. Use `X-CSRF-Protection: 1` on POST and PATCH requests.
2. Call `POST /api/v1/companies` with a company name. This gives your user an admin membership.
3. Call `GET /api/v1/me/companies` to find the company ID. Submit it as `company_id` to `POST /api/v1/me/active-company`.
4. Call `GET /api/v1/company` to view the selected company and its status. Its admin can update settings with `PATCH /api/v1/company` when the status is `trial` or `active`.

New companies start as `pending_approval` by default. For a local trial workflow, set `COMPANY_APPROVAL_REQUIRED=false` before running `make up`. This applies to new registrations.

### Complete setup and invite a teammate

1. Select a trial or active company as its admin, then call `GET /api/v1/company/setup-status`. The company details step requires a name, TIN, and address. To complete the accounting settings step, use `PATCH /api/v1/company` to save the fiscal year start month, calendar type, accounting method, and base currency. Include the values you want even if they match the defaults.
2. Call `POST /api/v1/company/invitations` with the teammate's email and role (`admin` or `finance`). Copy the invitation ID from the response. Open Mailpit at `http://localhost:8025` and copy the token from the email. It is valid for seven days.
3. Open Swagger in an incognito window to keep the admin session separate. If the teammate already has an account, sign in with the invited email and call `POST /api/v1/invitations/{token}/accept` with an empty body. For a new account, make the same call while signed out and supply `name` and a `password` of at least 10 characters. Then sign in and select the company. This works with `SELF_SIGNUP_ENABLED=false`.
4. Back in the admin session, call `GET /api/v1/company/users`. Use the membership `id` from that list in `PATCH /api/v1/company/users/{id}` with `role` or `status: disabled`. Trying to demote or disable the only active admin returns `409` with `last_active_admin`.
5. To test revocation, send another invitation, then call `DELETE /api/v1/company/invitations/{id}` using its invitation ID. Acceptance with that token returns `410` with `invitation_unavailable`. Reusing an accepted token returns the same error.

Set `X-CSRF-Protection` to `1` for the POST, PATCH, and DELETE calls. The company audit log records `invitation_created`, `invitation_accepted`, `invitation_revoked`, and `membership_updated`.

### Read the company audit log

Select an approved or trial company in Swagger, then call `GET /api/v1/audit-logs`. Company admins see all entries for that company. Finance members see their own entries unless the company enables `finance_can_view_all_activity`.

Try `action=company_updated` to see settings changes. Use `user_id`, `entity_type`, `entity_id`, `from`, and `to` to narrow the results. Date filters accept UTC dates and RFC3339 timestamps. Results are newest first and support `page` and `page_size`.

### Test the chart of accounts

Select a trial or active company as an admin in Swagger. Set `X-CSRF-Protection` to `1` on writes.

1. Call `POST /api/v1/accounts` with `{"code":"1000","name":"Assets","type":"asset","is_postable":false}`. The response should have `normal_balance` set to `debit`.
2. Create another account with `code` set to `1010`, `name` set to `Cash on hand`, `type` set to `asset`, and `parent_id` set to the first account's ID. Leave `is_postable` out to use its default of `true`.
3. Call `GET /api/v1/accounts?tree=true` and check that Cash on hand appears under Assets. Pagination in tree mode counts root accounts and includes each root's full branch. The flat and tree views both include inactive accounts.
4. Deactivate and reactivate the child using `POST /api/v1/accounts/{id}/deactivate` and `POST /api/v1/accounts/{id}/reactivate`. `DELETE /api/v1/accounts/{id}` removes an unused leaf account. An account with children or postings is deactivated, and system accounts are protected.
5. Call `GET /api/v1/audit-logs?entity_type=account` to check the account changes. Finance members can read accounts. The API restricts writes to company admins.

### Review company registrations as a platform admin

Run `COMPANY_APPROVAL_REQUIRED=true make up` from the project root to put new registrations in the approval queue. To create a local platform admin, run the following from Git Bash with the default Compose database settings.

```bash
cd api
read -rsp 'Platform admin password: ' platform_password
printf '\n'
printf '%s\n' "$platform_password" | \
  PLATFORM_ADMIN_DATABASE_URL='postgres://fin_owner:local-owner@127.0.0.1:5433/financial_management?sslmode=disable' \
  go run ./cmd/create-platform-admin -email staff@example.test -name 'Platform Admin' -password-stdin
unset platform_password
cd ..
```

Use a password of 10 to 128 characters. The CLI creates an email-verified account. To promote an existing active, email-verified user, run the command with the same database environment variable and `-email` only. The user keeps their current credentials. Set `PLATFORM_ADMIN_DATABASE_URL` to match your database if you override the Compose defaults.

1. Register a company as a regular user. Select it and check that `GET /api/v1/company/setup-status` returns `403` with `company_pending_approval`.
2. Sign in as the platform admin in a separate browser session. Call `GET /api/v1/platform/companies?status=pending_approval` and open a company with `GET /api/v1/platform/companies/{id}` to see its registration details and member counts.
3. Set `X-CSRF-Protection` to `1` on platform POST requests. Send `{"status":"trial"}` or `{"status":"active"}` to `POST /api/v1/platform/companies/{id}/approve`. To reject another registration, send `{"reason":"Provide a current TIN certificate"}` to `POST /api/v1/platform/companies/{id}/reject`. Check Mailpit for the review emails. A failed email delivery returns `503` and leaves the status pending. Rejected applicants can submit a fresh registration.
4. Use the `/suspend` and `/reactivate` POST routes on an approved company. Members get `company_suspended` on protected company requests until reactivation restores the prior `trial` or `active` status. Platform admins can still open the company’s details.
5. Call `GET /api/v1/platform/audit-logs` to see cross-company and global audit history. Use `company_id` to filter by company. Review and status events have `actor_is_platform` set to `true`.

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

`make test` runs the Go suite and the browser smoke tests. Keep Docker running so Testcontainers and Playwright can start and clean up their disposable databases. Playwright runs Next.js on port `3100` and starts an isolated Go API and Mailpit on ports `18180` and `18125`. Set `PLAYWRIGHT_CHROMIUM_CHANNEL=chrome` in your environment to use an installed Google Chrome. `make seed` is available for future development fixtures.

For Go unit tests when Docker is stopped, run `(cd api && go test -short ./...)` from Bash.
