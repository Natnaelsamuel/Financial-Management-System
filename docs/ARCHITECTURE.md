# Architecture and Operations Guide

This document explains how the Financial Management System works end to end—its Docker Compose stack, configuration and JWT behavior, authentication and security internals, database isolation model, accounting modules, and testing workflow.

---

## 1. Docker Compose Stack

When you run `make up` (or `docker compose --project-directory . -f deploy/docker-compose.yml up --build --wait --wait-timeout 120`), five services defined in [docker-compose.yml](../deploy/docker-compose.yml) work together:

| Service | Image / Build | Default Host Port | Purpose |
| :--- | :--- | :--- | :--- |
| `db` | `postgres:16-alpine` | `127.0.0.1:5433` | PostgreSQL 16 database; runs [10-create-roles.sh](../api/migrations/bootstrap/10-create-roles.sh) on first init |
| `migrate` | `migrate/migrate:v4.20.1` | — | One-shot container running forward-only `.up.sql` migrations as `fin_owner` |
| `api` | `./api` (Go) | `127.0.0.1:8080` | Go REST API (`/api/v1`, `/healthz`, `/readyz`, `/swagger`); connects as `fin_app` |
| `web` | `./web` (Next.js) | `127.0.0.1:3000` | Next.js App Router UI; proxies `/api/v1/*` to `http://api:8080` |
| `mailpit` | `axllent/mailpit:v1.29.2` | `1025` (SMTP), `8025` (Web) | Local SMTP capture and web inbox for signup verification, resets, and invites |

**Startup order:** `db` starts and passes `pg_isready` → `migrate` applies pending migrations and exits → `api` starts and passes `/readyz` → `web` starts.

---

## 2. Configuration & Why There Is No `.env` File

There is no committed `.env` file by design. Instead:

1. **Compose defaults:** [docker-compose.yml](../deploy/docker-compose.yml) supplies fallback values for local development using `${VAR:-default}` syntax (e.g., `POSTGRES_DB=financial_management`, `POSTGRES_PASSWORD=local-postgres`, `FIN_OWNER_PASSWORD=local-owner`, `FIN_APP_PASSWORD=local-app`, `SMTP_ADDR=mailpit:1025`, `WEB_PUBLIC_URL=http://localhost:3000`).
2. **Overrides:** Copy [.env.example](../.env.example) to `.env` at the repo root if you want to override ports, passwords, or secrets; Docker Compose reads `.env` automatically, and `.env` is gitignored.
3. **Go config loader:** [config.go](../api/internal/platform/config/config.go) reads all runtime configuration from process environment variables (`Load()`):
   - `HTTP_ADDR` (default `:8080`)
   - `DATABASE_URL` (required; Compose sets it to connect as `fin_app`)
   - `AUTH_JWT_SECRET` (see JWT section below)
   - `SELF_SIGNUP_ENABLED` (default `true`)
   - `COMPANY_APPROVAL_REQUIRED` (default `true`)
   - `SMTP_ADDR` (default `127.0.0.1:1025`), `SMTP_FROM` (default `no-reply@example.test`)
   - `WEB_PUBLIC_URL` (default `http://localhost:3000`; must be an HTTP/HTTPS origin)

### Where JWT Configuration Lives

- **Signing & validation:** [credentials.go](../api/internal/auth/credentials.go) signs access tokens with **HS256** (`jwt.SigningMethodHS256`) using `Config.AuthJWTKey`.
- **What happens when `AUTH_JWT_SECRET` is empty:** In [config.go](../api/internal/platform/config/config.go#L55-L60), if `AUTH_JWT_SECRET` is unset or empty, the API generates a **random 32-byte ephemeral key** at startup (`crypto/rand`).
  - *Implication:* In local Docker dev, every time the `api` container restarts, existing access tokens become invalid and users must refresh/sign in again.
  - *Production rule:* Set `AUTH_JWT_SECRET` to a stable secret of **at least 32 bytes** (the API refuses to start if a non-empty secret is shorter than 32 bytes).

---

## 3. Authentication, Sessions, Hashing & Rate Limiting

All auth logic lives in `api/internal/auth/`.

### Password Hashing
- **Algorithm:** **Argon2id** (`golang.org/x/crypto/argon2`) in [credentials.go](../api/internal/auth/credentials.go).
- **Parameters:** `time = 2`, `memory = 64 MiB (65536 KiB)`, `threads = 1`, `keyLen = 32`, `16-byte` random salt, encoded as `$argon2id$v=19$m=65536,t=2,p=1$...`.
- **Verification:** Constant-time comparison (`subtle.ConstantTimeCompare`). On unknown emails or inactive users, [sessions.go](../api/internal/auth/sessions.go) still runs Argon2id against a dummy hash to prevent user-enumeration timing leaks.

### Token Hashing
- Refresh tokens, email verification tokens, and password-reset tokens are generated randomly and **only their SHA-256 hashes** are stored in PostgreSQL (`auth.refresh_tokens`, `auth.email_tokens`). Raw tokens are never stored in the database or audit logs.

### Sessions, Cookies & CSRF
- **Access token (`access_token` cookie):** Signed HS256 JWT, **15-minute TTL** (`accessTTL = 15 * time.Minute`), carrying user ID, active `company_id`, and `is_platform_admin`.
- **Refresh token (`refresh_token` cookie):** Opaque token, **30-day TTL** (`refreshTTL = 30 * 24 * time.Hour`), rotated on `/api/v1/auth/refresh` and `/api/v1/me/active-company`.
- **Cookie flags:** Set in [handler.go](../api/internal/auth/handler.go#L280-L290) with `HttpOnly: true`, `Secure: true`, `SameSite: Lax`, `Path: "/"`.
- **CSRF protection:** All authenticated state-changing endpoints (`POST`, `PUT`, `PATCH`, `DELETE`) require the `X-CSRF-Protection` header (`auth.RequireCSRF`).
- **Email & reset TTLs:** Email verification links expire in **24 hours**; password reset links expire in **1 hour** ([email_flows.go](../api/internal/auth/email_flows.go)).

### Account Lockout & IP Rate Limiting
- **Account lockout ([sessions.go](../api/internal/auth/sessions.go#L17-L20)):** **5 consecutive failed logins** lock the user account for **15 minutes** (`account_locked`).
- **IP rate limiter ([ratelimit.go](../api/internal/auth/ratelimit.go), [handler.go](../api/internal/auth/handler.go#L46-L48)):** In-memory 1-minute fixed window per client IP:
  - `POST /api/v1/auth/signup`: **5 requests/min**
  - `POST /api/v1/auth/login`: **20 requests/min**
  - `POST /api/v1/auth/forgot-password`: **5 requests/min**
  - Exceeding the limit returns `429 Too Many Requests` (`code: "rate_limited"`) with a `Retry-After` header.
  - *Note for multi-instance deployments:* Because the limiter is in-memory per API process, place a shared/edge rate limiter in front if running multiple API replicas behind a load balancer.

---

## 4. Database Roles, Migrations & Multi-Tenant Isolation

### Two Least-Privilege Roles
Initialized by [10-create-roles.sh](../api/migrations/bootstrap/10-create-roles.sh):
- **`fin_owner`:** Owns the database, schemas, and tables. Used **only** by `migrate` and the `cmd/create-platform-admin` CLI. Has `NOBYPASSRLS` and `NOSUPERUSER`.
- **`fin_app`:** Used by the running API (`DATABASE_URL`). Has **no table ownership** and **`NOBYPASSRLS`**, with explicit `SELECT`/`INSERT`/`UPDATE`/`DELETE` column grants per migration.

### Row-Level Security (RLS) & Transaction Scoping
1. Every company-owned table has `company_id UUID NOT NULL` and **forced PostgreSQL RLS** (`public.enable_company_rls`).
2. Tenant tables reference each other with **composite foreign keys on `(company_id, id)`**, making cross-tenant references impossible even at the schema level.
3. The API never reads `company_id` from request bodies or query strings for authorization; it derives `company_id` solely from the verified `access_token` JWT.
4. Every tenant database call runs inside `db.Pool.WithTx`, which sets `app.company_id` and `app.user_id` transaction-locally (`set_config(..., true)`).

---

## 5. Authorization & Roles

- **`admin` (Company Admin):** Full company access—settings, tax rates, account mappings, team/invitations, chart of accounts, fiscal year creation/closing/reopening, journal reversals, voiding invoices/receipts/credit notes, customer deactivation, opening balances, and full company audit log.
- **`finance` (Finance Member):** View accounts, customers, and reports (trial balance, ledger, aging, statements, reconciliation); create/edit/delete/post drafts and batches; download PDFs; allocate receipts/credit notes. Cannot reverse journals, void documents, close periods, change settings, or manage team.
- **`is_platform_admin` (Platform Staff):** Separate flag created via `cmd/create-platform-admin`. Reviews, approves, rejects, or suspends companies and views platform audit logs; **blocked (`403`) from all tenant accounting and partner endpoints**.

---

## 6. Modules & Key Design Rules

- **`platform`:** Config, structured `slog` logging, `X-Request-ID`, centralized HTTP error mapping (`validation_failed`, `forbidden`, `not_found`, `conflict`, `version_conflict`, `period_closed`, `batch_mode_requires_batch`), `db.Pool.WithTx`, SMTP mail, Swagger UI (`/swagger/`).
- **`auth`:** Users, Argon2id, SHA-256 token hashes, JWT cookies, CSRF, rate limiting, lockout.
- **`company`:** Companies, memberships, invitations, posting mode settings (`realtime` vs `batch`, `batch_requires_second_poster`), platform review.
- **`audit`:** Append-only `audit.audit_logs` enforced by DB trigger; every state change writes an audit row in the **same transaction** as the business write.
- **`accounting`:** Chart of accounts, templates, fiscal years/periods, journal entries (`JE-`), batches (`B-` with `BatchItemProvider` registry), `Poster` (single entry point for posting/reversing), tax rates, account mappings, ledger, and trial balance. Posted entries/lines are immutable via DB triggers; money is `NUMERIC(18,2)` serialized as JSON strings.
- **`partners`:** Customers (`C-`), sales invoices (`INV-`), receipts (`RCT-`), credit notes (`CN-`), allocations (`allocations_balance_guard` deferred trigger), CSV customer opening balances, receivables aging/statements/reconciliation (`RepeatableRead` snapshots), and pure-Go PDF generation (`github.com/go-pdf/fpdf`, generic Latin templates).

---

## 7. Frontend & Testing

- **Frontend (`web/`):** Next.js App Router, TypeScript, Tailwind CSS, shadcn/ui, TanStack Query, React Hook Form + Zod. Proxies `/api/v1` calls through Next.js so auth cookies stay same-origin (`http://localhost:3000`).
- **Go integration tests:** Use `testcontainers-go` with `postgres:16-alpine` to run full migrations and test HTTP handlers, RLS isolation, concurrency, and DB triggers. On Windows Docker Desktop, run with `-p 1`:
  ```powershell
  cd api; go test -p 1 -count=1 ./...
  ```
- **Playwright E2E tests (`web/tests/`):** Spin up a disposable Docker Compose stack (`db`, `migrate`, `api`, `mailpit`) on isolated ports (`15433`, `18180`, `11125`, `18125`) plus a Next.js dev server on `3100`, testing auth, workspace setup, accounting, period-end, sales, and receivables end to end via `npm --prefix web test` (or `make test`).
