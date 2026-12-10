package accounting_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

func TestJournalPosting(t *testing.T) {
	f := newFixture(t)
	admin, adminID := f.user(t, "posting-admin@example.test")
	companyID := admin.registerCompany(t)
	admin.selectCompany(t, companyID)
	scope := db.TxOptions{CompanyID: companyID.String(), UserID: adminID.String()}
	finance, financeID := f.user(t, "posting-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)
	other, otherCompanyID := f.admin(t, "posting-other@example.test")
	platform, platformID := f.user(t, "posting-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	cash := admin.create(t, accountPayload("CASH", "asset", nil, true))
	revenue := admin.create(t, accountPayload("REV", "revenue", nil, true))
	year := decode[fiscalYearResponse](t, admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2032-01-01", "2032-02-29"), 201))
	require.Len(t, year.Periods, 2)
	openPeriod, closedPeriod := year.Periods[0].ID, year.Periods[1].ID
	require.NoError(t, f.asJournalOwner(t, companyID, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE accounting.fiscal_periods SET status = 'closed', closed_by = $1, closed_at = now() WHERE id = $2`, adminID, closedPeriod)
		return err
	}))
	const jan = "2032-01-31"
	prepare := func(t *testing.T, date string) journalResponse {
		t.Helper()
		return createBalancedDraft(t, admin, date, cash.ID, revenue.ID)
	}
	initial := prepare(t, jan)
	postPath := journalPostPath(initial.ID)

	t.Run("role checks and tenant scope", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "POST", postPath, nil, 401)
		platform.failure(t, "POST", postPath, nil, 403, "forbidden")
		other.failure(t, "POST", postPath, nil, 404, "not_found")
		admin.failure(t, "POST", journalPath+"/bad-id/post", nil, 400, "validation_failed")
		admin.failure(t, "POST", journalPostPath(uuid.New()), nil, 404, "not_found")
		require.Equal(t, http.StatusForbidden, finance.send(t.Context(), "POST", postPath, nil, false).Code)
	})

	t.Run("validates balance, accounts and fiscal period", func(t *testing.T) {
		debit := journalLinePayload(cash.ID, "10.10", "0", "Debit")
		for _, input := range []map[string]any{
			journalPayload(jan, "Unbalanced", debit, journalLinePayload(revenue.ID, "0", "10.00", "Credit")),
			journalPayload(jan, "Single line", debit),
			journalPayload(jan, "Zero total"),
		} {
			invalid := decode[journalResponse](t, admin.request(t, "POST", journalPath, input, 201))
			admin.failure(t, "POST", journalPostPath(invalid.ID), nil, 400, "validation_failed")
			require.Equal(t, invalid, decode[journalResponse](t, admin.request(t, "GET", journalPath+"/"+invalid.ID.String(), nil, 200)))
			f.journalSQLFails(t, scope, "23514", rawPostJournal, openPeriod, adminID, invalid.ID)
		}
		for _, update := range []struct {
			method, path string
			body         any
			undo         any
		}{
			{"POST", accountsPath + "/" + cash.ID.String() + "/deactivate", nil, nil},
			{"PATCH", accountsPath + "/" + cash.ID.String(), map[string]bool{"is_postable": false}, map[string]bool{"is_postable": true}},
		} {
			admin.request(t, update.method, update.path, update.body, 200)
			finance.failure(t, "POST", postPath, nil, 400, "validation_failed")
			if update.method == "PATCH" {
				admin.request(t, update.method, update.path, update.undo, 200)
			} else {
				admin.request(t, "POST", accountsPath+"/"+cash.ID.String()+"/reactivate", nil, 200)
			}
		}
		missing := prepare(t, "2032-03-01")
		finance.failure(t, "POST", journalPostPath(missing.ID), nil, 400, "validation_failed")
		f.journalSQLFails(t, scope, "23514", rawPostJournal, openPeriod, adminID, missing.ID)
		closed := prepare(t, "2032-02-01")
		finance.failure(t, "POST", journalPostPath(closed.ID), nil, 409, "period_closed")
		f.journalSQLFails(t, scope, "23514", rawPostJournal, closedPeriod, adminID, closed.ID)
	})

	before := admin.request(t, "GET", journalPath+"/"+initial.ID.String(), nil, 200)
	response := finance.request(t, "POST", postPath, nil, 200)
	posted := decode[accounting.JournalEntryDetail](t, response)
	require.Equal(t, initial.ID, posted.ID)
	require.Equal(t, "posted", posted.Status)
	require.Equal(t, "JE-000001", *posted.EntryNumber)
	require.EqualValues(t, 1, *posted.NumberSeq)
	require.Equal(t, openPeriod, *posted.FiscalPeriodID)
	require.Equal(t, financeID, *posted.PostedBy)
	require.NotNil(t, posted.PostedAt)
	require.EqualValues(t, initial.Version, posted.Version)
	require.Equal(t, "10.10", posted.TotalDebit)
	require.Equal(t, "10.10", posted.TotalCredit)
	require.Equal(t, initial.Lines[0].ID, posted.Lines[0].ID)
	event := f.journalAudit(t, companyID, response, financeID, "finance")
	require.Equal(t, "journal_entry_posted", event.Action)
	require.Equal(t, initial.ID, event.EntityID)
	require.Equal(t, decode[map[string]any](t, before), event.Before)
	require.Equal(t, decode[map[string]any](t, response), event.After)
	admin.failure(t, "POST", postPath, nil, 409, "conflict")

	t.Run("database protects posted headers and lines", func(t *testing.T) {
		f.journalSQLFails(t, scope, "55000", `UPDATE accounting.journal_entries SET description = 'Changed' WHERE id = $1`, initial.ID)
		f.journalSQLFails(t, scope, "55000", `DELETE FROM accounting.journal_entries WHERE id = $1`, initial.ID)
		f.journalSQLFails(t, scope, "55000", `DELETE FROM accounting.journal_lines WHERE entry_id = $1`, initial.ID)
		f.journalSQLFails(t, scope, "55000", `INSERT INTO accounting.journal_lines (company_id, entry_id, account_id, line_number, debit)
			VALUES ($1, $2, $3, 3, 10)`, companyID, initial.ID, cash.ID)
		updateLine := `UPDATE accounting.journal_lines SET memo = 'Changed' WHERE entry_id = $1`
		f.journalSQLFails(t, scope, "42501", updateLine, initial.ID)
		err := f.asJournalOwner(t, companyID, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), updateLine, initial.ID)
			return err
		})
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "55000", pgErr.Code)
	})

	t.Run("a repeatable-read snapshot cannot post superseded lines", func(t *testing.T) {
		draft := prepare(t, jan)
		stale, err := f.owner.BeginTx(t.Context(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
		require.NoError(t, err)
		defer func() { _ = stale.Rollback(context.WithoutCancel(t.Context())) }()
		_, err = stale.Exec(t.Context(), `SELECT set_config('app.company_id', $1, true)`, companyID.String())
		require.NoError(t, err)
		var lines int
		require.NoError(t, stale.QueryRow(t.Context(), `SELECT count(*) FROM accounting.journal_lines WHERE entry_id = $1`, draft.ID).Scan(&lines))
		require.Equal(t, 2, lines)
		require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `DELETE FROM accounting.journal_lines WHERE id = $1`, draft.Lines[1].ID)
			return err
		}))
		_, err = stale.Exec(t.Context(), rawPostJournal, openPeriod, adminID, draft.ID)
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, "40001", pgErr.Code)
	})

	secondDraft := prepare(t, jan)
	t.Run("failed audit rolls back the post and allocation", func(t *testing.T) {
		_, err := f.owner.Exec(t.Context(), `ALTER TABLE audit.audit_logs ADD CONSTRAINT reject_journal_post
			CHECK (action <> 'journal_entry_posted') NOT VALID`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := f.owner.Exec(context.WithoutCancel(t.Context()), `ALTER TABLE audit.audit_logs DROP CONSTRAINT reject_journal_post`)
			require.NoError(t, err)
		})
		admin.failure(t, "POST", journalPostPath(secondDraft.ID), nil, 500, "internal_error")
		require.Equal(t, secondDraft, decode[journalResponse](t, admin.request(t, "GET", journalPath+"/"+secondDraft.ID.String(), nil, 200)))
	})
	second := decode[journalResponse](t, admin.request(t, "POST", journalPostPath(secondDraft.ID), nil, 200))
	require.Equal(t, "JE-000002", *second.EntryNumber)

	t.Run("reversal link can be set once", func(t *testing.T) {
		const link = `UPDATE accounting.journal_entries SET reversed_by_entry_id = $1 WHERE id = $2`
		require.NoError(t, f.pool.WithTx(t.Context(), scope, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), link, second.ID, posted.ID)
			return err
		}))
		current := decode[accounting.JournalEntryDetail](t, admin.request(t, "GET", journalPath+"/"+posted.ID.String(), nil, 200))
		require.Equal(t, &second.ID, current.ReversedByEntryID)
		f.journalSQLFails(t, scope, "55000", link, nil, posted.ID)
		f.journalSQLFails(t, scope, "55000", link, second.ID, posted.ID)
		f.journalSQLFails(t, scope, "55000", `UPDATE accounting.journal_entries SET reversed_by_entry_id = $1, description = 'Changed' WHERE id = $2`, posted.ID, second.ID)
	})

	t.Run("number sequence has forced RLS and is per company", func(t *testing.T) {
		var forced bool
		require.NoError(t, f.owner.QueryRow(t.Context(), `SELECT relrowsecurity AND relforcerowsecurity FROM pg_class
			WHERE oid = 'accounting.number_sequences'::regclass`).Scan(&forced))
		require.True(t, forced)
		otherCash := other.create(t, accountPayload("CASH", "asset", nil, true))
		other.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2032-01-01", "2032-01-31"), 201)
		otherDraft := createBalancedDraft(t, other, jan, otherCash.ID, otherCash.ID)
		otherPosted := decode[journalResponse](t, other.request(t, "POST", journalPostPath(otherDraft.ID), nil, 200))
		require.Equal(t, "JE-000001", *otherPosted.EntryNumber)
		for _, offScope := range []db.TxOptions{{}, {CompanyID: otherCompanyID.String()}} {
			require.NoError(t, f.pool.WithTx(t.Context(), offScope, func(tx pgx.Tx) error {
				var count int
				err := tx.QueryRow(t.Context(), `SELECT count(*) FROM accounting.number_sequences WHERE company_id = $1`, companyID).Scan(&count)
				require.Zero(t, count)
				return err
			}))
		}
		f.journalSQLFails(t, scope, "42501", `INSERT INTO accounting.number_sequences (company_id, key, next_value) VALUES ($1, 'other', 1)`, otherCompanyID)
	})
}

func TestJournalPostingConcurrency(t *testing.T) {
	f := newFixture(t)
	admin, _ := f.admin(t, "posting-race@example.test")
	account := admin.create(t, accountPayload("CASH", "asset", nil, true))
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2032-01-01", "2032-01-31"), 201)
	newDraft := func() uuid.UUID {
		return createBalancedDraft(t, admin, "2032-01-01", account.ID, account.ID).ID
	}
	entries := make([]uuid.UUID, 20)
	for i := range entries {
		entries[i] = newDraft()
	}
	responses := postConcurrently(t, admin, entries...)
	numbers := make([]int64, 0, len(entries))
	want := make([]int64, 0, len(entries))
	for i, response := range responses {
		require.Equal(t, 200, response.Code, response.Body.String())
		posted := decode[journalResponse](t, response)
		require.NotNil(t, posted.NumberSeq)
		require.NotNil(t, posted.EntryNumber)
		require.Equal(t, fmt.Sprintf("JE-%06d", *posted.NumberSeq), *posted.EntryNumber)
		numbers = append(numbers, *posted.NumberSeq)
		want = append(want, int64(i+1))
	}
	require.ElementsMatch(t, want, numbers)

	sameID := newDraft()
	responses = postConcurrently(t, admin, sameID, sameID)
	require.ElementsMatch(t, []int{200, 409}, []int{responses[0].Code, responses[1].Code})
	for _, response := range responses {
		if response.Code == 200 {
			entry := decode[journalResponse](t, response)
			require.Equal(t, "JE-000021", *entry.EntryNumber)
		} else {
			require.Contains(t, response.Body.String(), `"code":"conflict"`)
		}
	}
	last := decode[journalResponse](t, admin.request(t, "POST", journalPostPath(newDraft()), nil, 200))
	require.Equal(t, "JE-000022", *last.EntryNumber)
}

func TestPosterUsesCallerTransaction(t *testing.T) {
	f := newFixture(t)
	admin, userID := f.user(t, "internal-poster@example.test")
	companyID := admin.registerCompany(t)
	admin.selectCompany(t, companyID)
	account := admin.create(t, accountPayload("CASH", "asset", nil, true))
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2032-01-01", "2032-01-31"), 201)
	ctx := audit.WithActor(t.Context(), audit.Actor{UserID: userID, Role: "admin"})
	scope := db.TxOptions{CompanyID: companyID.String(), UserID: userID.String()}
	amount := "15.01"
	input := accounting.NewEntry{CompanyID: companyID, NewJournalDraft: accounting.NewJournalDraft{
		EntryDate: "2032-01-01", Description: "Created and posted by a module",
		Lines: []accounting.NewJournalLine{{AccountID: account.ID, Debit: &amount}, {AccountID: account.ID, Credit: &amount}},
	}}
	var first accounting.JournalEntryDetail
	require.NoError(t, f.pool.WithTx(ctx, scope, func(tx pgx.Tx) error {
		invalid := input
		invalid.Description = "Incomplete internal entry"
		invalid.Lines = invalid.Lines[:1]
		_, err := (accounting.Poster{}).Post(ctx, tx, invalid)
		var issue accounting.Error
		require.ErrorAs(t, err, &issue)
		require.Equal(t, "validation_failed", issue.Code)
		var count int
		require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM accounting.journal_entries WHERE description = $1`, invalid.Description).Scan(&count))
		require.Zero(t, count)
		first, err = (accounting.Poster{}).Post(ctx, tx, input)
		return err
	}))
	require.Equal(t, "posted", first.Status)
	require.Equal(t, "JE-000001", *first.EntryNumber)
	require.Equal(t, "15.01", first.TotalDebit)
	require.NotNil(t, first.PostedBy)
	require.Equal(t, userID, *first.PostedBy)
	require.NoError(t, f.pool.WithTx(ctx, scope, func(tx pgx.Tx) error {
		var actions []string
		err := tx.QueryRow(ctx, `SELECT array_agg(action ORDER BY action) FROM audit.audit_logs
			WHERE entity_id = $1 AND entity_type = 'journal_entry' AND actor_user_id = $2`, first.ID, userID).Scan(&actions)
		require.Equal(t, []string{"journal_entry_created", "journal_entry_posted"}, actions)
		return err
	}))

	var rolledBack uuid.UUID
	errRollback := errors.New("roll back the caller's operation")
	err := f.pool.WithTx(ctx, scope, func(tx pgx.Tx) error {
		second, err := (accounting.Poster{}).Post(ctx, tx, input)
		require.NoError(t, err)
		require.Equal(t, "JE-000002", *second.EntryNumber)
		rolledBack = second.ID
		return errRollback
	})
	require.ErrorIs(t, err, errRollback)
	admin.failure(t, "GET", journalPath+"/"+rolledBack.String(), nil, 404, "not_found")
	draft := createBalancedDraft(t, admin, "2032-01-01", account.ID, account.ID)
	posted := decode[journalResponse](t, admin.request(t, "POST", journalPostPath(draft.ID), nil, 200))
	require.Equal(t, "JE-000002", *posted.EntryNumber)
}

const rawPostJournal = `UPDATE accounting.journal_entries
	SET status = 'posted', fiscal_period_id = $1, posted_by = $2, posted_at = now(), number_seq = 777777, entry_number = 'JE-777777'
	WHERE id = $3`

func (f fixture) asJournalOwner(t *testing.T, companyID uuid.UUID, fn func(pgx.Tx) error) error {
	t.Helper()
	return pgx.BeginFunc(t.Context(), f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `SELECT set_config('app.company_id', $1, true)`, companyID.String()); err != nil {
			return err
		}
		return fn(tx)
	})
}

func journalPostPath(id uuid.UUID) string {
	return journalPath + "/" + id.String() + "/post"
}

func createBalancedDraft(t *testing.T, c *client, date string, debitID, creditID uuid.UUID) journalResponse {
	t.Helper()
	return decode[journalResponse](t, c.request(t, "POST", journalPath, journalPayload(date, "Balanced draft",
		journalLinePayload(debitID, "10.10", "0", "Debit"), journalLinePayload(creditID, "0", "10.10", "Credit")), 201))
}

func postConcurrently(t *testing.T, c *client, ids ...uuid.UUID) []*httptest.ResponseRecorder {
	t.Helper()
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, len(ids))
	for _, id := range ids {
		go func() {
			<-start
			results <- c.send(t.Context(), "POST", journalPostPath(id), nil, true)
		}()
	}
	close(start)
	responses := make([]*httptest.ResponseRecorder, len(ids))
	for i := range responses {
		responses[i] = <-results
	}
	return responses
}
