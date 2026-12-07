# Phase 1 plan

A company can sign up, set itself up, invite its team, and use a chart of accounts. Phase 1 is done when two companies can use the app side by side with strict tenant isolation, every change is audited, and the cross-tenant tests pass for all endpoints that access tenant data.

## Step 0. Repository and tooling

- Lay out the Go API, Next.js app, deployment files, and project docs.
- Run PostgreSQL 16, Mailpit, the API, and the web app through Docker Compose. Document environment variables and provide the Make targets.
- Configure golangci-lint, ESLint, Prettier, and a GitHub Actions workflow that lints, tests, and builds both apps.
- Expose `GET /healthz` for process liveness and `GET /readyz` for database readiness. Generate request IDs and write structured API request logs.

Step 0 is done when `make up` starts the stack, `make test` runs the suite, and GitHub Actions is green.

## Step 1. Database foundation

- Bootstrap the PostgreSQL roles and run the module schema and extension migrations as `fin_owner`.
- Use `platform/db.WithTx` to scope the company and user IDs to a transaction and commit or roll back the callback's work.
- Verify the role grants, rollback behavior, and connection isolation against PostgreSQL 16 with Testcontainers.

## Step 2. Authentication

- Store global users, hashed refresh tokens, and hashed email tokens in the `auth` schema.
- Provide signup, email verification, login, logout, refresh, current user, and password reset routes under `/api/v1/auth`.
- Use secure session cookies, CSRF headers, IP limits, and account lockout. Deliver development mail through Mailpit and connect audit events when the audit module is implemented in Step 5.

## Step 3. Companies, memberships, and request context

- Register companies with an initial admin membership, and let users list and switch between their memberships.
- Scope company requests to the active company in the access JWT. Check live membership, company status, and role before protected operations.
- Allow status reads for pending, rejected, and suspended companies. Start registrations in trial when approval is disabled.

## Step 5. Audit log

- Append audit entries in the same transaction as auth and company changes. Store snapshots using an entity-specific field allowlist.
- Apply forced RLS to company audit rows and reject updates and deletes. Record account-level auth actions with a null company ID.
- Expose filtered, paginated company history to admins and finance members according to company settings.

## Step 6. Company setup and invitations

- Collect review information at registration. After approval, let company admins save company details and accounting settings and check setup progress.
- Email seven-day invitations. Require the existing verified account to match the invited email, or create and verify the invited account even when public signup is disabled.
- Let admins list users, revoke invitations, change membership roles, and disable memberships. Keep at least one active admin in each company.
- Audit invitation and membership changes in their transactions and verify setup gating, tenant isolation, and invitation expiry and revocation against PostgreSQL.

## Step 7. Chart of accounts

- Store accounts under forced company RLS with unique codes, derived normal balances, and same-company parent references.
- Expose flat and tree reads to company admins and finance members. Restrict account writes to company admins.
- Enforce header, type, cycle, and depth rules when adding or moving accounts. Protect system accounts and check for postings before changing a code or type or deleting an account.
- Audit account changes in their transactions and verify hierarchy, roles, tenant isolation, deletion, and deactivation against PostgreSQL.

## Step 8. Templates, import, and export

- Seed the global `service` and `trading` templates as drafts for finance review. Let company admins apply them to an empty chart.
- Accept UTF-8 CSV uploads up to 2 MiB. Preview row errors and warnings without writes. Confirm and audit valid imports in one transaction. Warn if the resulting chart lacks a required subtype.
- Let company admins and finance members download the selected company's chart in the import format. Test round trips, roles, and tenant isolation against PostgreSQL.

## Step 9. Platform admin and company review

- Create or promote platform admins through the operator CLI. Check the live platform flag on platform routes.
- List registrations with a status filter and show company metadata and membership counts.
- Approve pending registrations into trial or active, or reject them with a reason. Email the original applicant and keep rejected registrations in history.
- Suspend and reactivate companies. Enforce the new status on the next protected company request.
- Audit platform reads and writes and expose cross-company audit history to platform admins.

## Step 10. Frontend foundation

- Use Next.js App Router, TypeScript, Tailwind, shadcn/ui components, and a persistent light and dark theme.
- Rewrite same-origin API requests to Go. Verify protected page sessions through Next.js Proxy and keep server-side Go authorization on API requests.
- Provide sign-up, sign-in, verification, password recovery, company registration, and company status pages.
- Add a role-aware workspace shell and company switcher. Centralize English UI text and Gregorian date formatting.
- Exercise authentication, session renewal, workspace protection, and email links in Playwright against the local API and Mailpit.

## Step 11. Frontend features

- Guide approved company admins through profile, accounting preferences, and chart setup.
- Add account hierarchy editing and lifecycle controls, starter templates, and a CSV preview with row-level errors and warnings.
- Expose member and invitation management, company settings, and audit filters with before and after values.
- Use the platform queue to review registrations and change company status. Test the workflow from signup through setup and audit in Playwright.
