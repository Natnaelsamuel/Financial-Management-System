package accounting_test

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

func TestLedgerAndTrialBalanceProperties(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "property-admin@example.test")

	assetsHeader := admin.create(t, accountPayload("1000", "asset", nil, false))
	liabHeader := admin.create(t, accountPayload("2000", "liability", nil, false))

	type testAccount struct {
		id           uuid.UUID
		normalCredit bool
	}
	accounts := []testAccount{
		{id: admin.create(t, accountPayload("1100", "asset", &assetsHeader.ID, true)).ID},
		{id: admin.create(t, accountPayload("1200", "asset", &assetsHeader.ID, true)).ID},
		{id: admin.create(t, accountPayload("2100", "liability", &liabHeader.ID, true)).ID, normalCredit: true},
		{id: admin.create(t, accountPayload("2200", "liability", &liabHeader.ID, true)).ID, normalCredit: true},
		{id: admin.create(t, accountPayload("3100", "equity", nil, true)).ID, normalCredit: true},
		{id: admin.create(t, accountPayload("4100", "revenue", nil, true)).ID, normalCredit: true},
		{id: admin.create(t, accountPayload("5100", "expense", nil, true)).ID},
		{id: admin.create(t, accountPayload("5200", "expense", nil, true)).ID},
	}

	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2040-01-01", "2040-12-31"), 201)
	admin.request(t, "POST", fiscalYearsPath, fiscalYearPayload("monthly", "2041-01-01", "2041-12-31"), 201)

	startDate := time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC)
	const totalDays = 366 + 365 // 2040 (leap) + 2041

	rng := rand.New(rand.NewPCG(20261214, 1))

	type lineSum struct {
		debitCents  int64
		creditCents int64
	}

	assertInvariants := func(step string) {
		t.Helper()
		plain := make(map[uuid.UUID]lineSum, len(accounts))
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
			rows, err := tx.Query(t.Context(), `
				SELECT l.account_id,
				       COALESCE(sum(l.debit), 0)::text,
				       COALESCE(sum(l.credit), 0)::text
				FROM accounting.journal_lines l
				JOIN accounting.journal_entries e ON e.company_id = l.company_id AND e.id = l.entry_id
				WHERE l.company_id = $1 AND e.status = 'posted'
				GROUP BY l.account_id`, companyID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id uuid.UUID
				var debitStr, creditStr string
				if err := rows.Scan(&id, &debitStr, &creditStr); err != nil {
					return err
				}
				plain[id] = lineSum{
					debitCents:  parseCents(t, debitStr),
					creditCents: parseCents(t, creditStr),
				}
			}
			return rows.Err()
		}))

		trial := decode[trialBalanceResponse](t, admin.request(t, "GET", trialBalancePath+"?include_zero=true&rollup=true", nil, 200))
		require.True(t, trial.Balanced, "%s: trial balance must be balanced", step)
		require.Equal(t, trial.Totals.OpeningDebit, trial.Totals.OpeningCredit, step)
		require.Equal(t, trial.Totals.PeriodDebit, trial.Totals.PeriodCredit, step)
		require.Equal(t, trial.Totals.ClosingDebit, trial.Totals.ClosingCredit, step)

		byAccount := make(map[uuid.UUID]trialAmounts, len(trial.Items))
		var sumPeriodDebit, sumPeriodCredit, sumClosingDebit, sumClosingCredit int64
		for _, item := range trial.Items {
			if !item.IsPostable {
				continue
			}
			byAccount[item.AccountID] = item.trialAmounts
			sumPeriodDebit += parseCents(t, item.PeriodDebit)
			sumPeriodCredit += parseCents(t, item.PeriodCredit)
			sumClosingDebit += parseCents(t, item.ClosingDebit)
			sumClosingCredit += parseCents(t, item.ClosingCredit)
		}
		require.Equal(t, sumPeriodDebit, parseCents(t, trial.Totals.PeriodDebit), step)
		require.Equal(t, sumPeriodCredit, parseCents(t, trial.Totals.PeriodCredit), step)
		require.Equal(t, sumClosingDebit, parseCents(t, trial.Totals.ClosingDebit), step)
		require.Equal(t, sumClosingCredit, parseCents(t, trial.Totals.ClosingCredit), step)

		for _, acct := range accounts {
			want := plain[acct.id]
			wantNet := want.debitCents - want.creditCents

			row, ok := byAccount[acct.id]
			require.True(t, ok, "%s: missing account %s in trial balance", step, acct.id)
			require.Equal(t, want.debitCents, parseCents(t, row.PeriodDebit), "%s: period debit for %s", step, acct.id)
			require.Equal(t, want.creditCents, parseCents(t, row.PeriodCredit), "%s: period credit for %s", step, acct.id)
			gotTBNet := parseCents(t, row.ClosingDebit) - parseCents(t, row.ClosingCredit)
			require.Equal(t, wantNet, gotTBNet, "%s: trial balance net for %s", step, acct.id)

			ledger := decode[ledgerResponse](t, admin.request(t, "GET", ledgerPath(acct.id)+"?page_size=100", nil, 200))
			wantLedger := wantNet
			if acct.normalCredit {
				wantLedger = -wantNet
			}
			require.Equal(t, wantLedger, parseCents(t, ledger.ClosingBalance), "%s: ledger closing for %s", step, acct.id)
			if len(ledger.Items) > 0 && len(ledger.Items) < 100 {
				last := ledger.Items[len(ledger.Items)-1]
				require.Equal(t, ledger.ClosingBalance, last.RunningBalance, "%s: ledger running balance for %s", step, acct.id)
			}
		}
	}

	type postedEntry struct {
		id   uuid.UUID
		date string
	}
	var reversible []postedEntry

	const totalEntries = 20
	for i := range totalEntries {
		entryDate := startDate.AddDate(0, 0, rng.IntN(totalDays)).Format(time.DateOnly)
		numDebits := 1 + rng.IntN(3)
		numCredits := 1 + rng.IntN(3)

		debits := make([]int64, numDebits)
		var totalCents int64
		for j := range debits {
			debits[j] = 1 + int64(rng.IntN(50000))
			totalCents += debits[j]
		}
		if int64(numCredits) > totalCents {
			numCredits = int(totalCents)
		}
		credits := splitCents(rng, totalCents, numCredits)

		lines := make([]map[string]any, 0, numDebits+numCredits)
		for _, amt := range debits {
			acct := accounts[rng.IntN(len(accounts))]
			lines = append(lines, journalLinePayload(acct.id, formatCents(amt), "0.00", fmt.Sprintf("D-%d", i)))
		}
		for _, amt := range credits {
			acct := accounts[rng.IntN(len(accounts))]
			lines = append(lines, journalLinePayload(acct.id, "0.00", formatCents(amt), fmt.Sprintf("C-%d", i)))
		}
		rng.Shuffle(len(lines), func(a, b int) { lines[a], lines[b] = lines[b], lines[a] })

		var posted journalResponse
		if i%2 == 0 {
			posted = postReportEntry(t, admin, entryDate, fmt.Sprintf("Random entry %d", i), lines...)
		} else {
			draft := decode[journalResponse](t, admin.request(t, "POST", journalPath, journalPayload(entryDate, fmt.Sprintf("Random draft %d", i), lines...), 201))
			posted = decode[journalResponse](t, admin.request(t, "POST", journalPostPath(draft.ID), nil, 200))
		}
		require.Equal(t, "posted", posted.Status)
		reversible = append(reversible, postedEntry{id: posted.ID, date: posted.EntryDate})
		assertInvariants(fmt.Sprintf("after post %d", i))

		if len(reversible) > 0 && rng.IntN(3) == 0 {
			pick := rng.IntN(len(reversible))
			target := reversible[pick]
			reversible = append(reversible[:pick], reversible[pick+1:]...)

			revDate := startDate.AddDate(0, 0, rng.IntN(totalDays)).Format(time.DateOnly)
			admin.request(t, "POST", journalPath+"/"+target.id.String()+"/reverse", map[string]string{
				"reversal_date": revDate,
				"reason":        fmt.Sprintf("Property reversal %d", i),
			}, 201)
			assertInvariants(fmt.Sprintf("after reversal %d", i))
		}
	}

	for len(reversible) > 0 && rng.IntN(2) == 0 {
		pick := rng.IntN(len(reversible))
		target := reversible[pick]
		reversible = append(reversible[:pick], reversible[pick+1:]...)

		revDate := startDate.AddDate(0, 0, rng.IntN(totalDays)).Format(time.DateOnly)
		admin.request(t, "POST", journalPath+"/"+target.id.String()+"/reverse", map[string]string{
			"reversal_date": revDate,
			"reason":        "Final property reversal",
		}, 201)
		assertInvariants("after trailing reversal")
	}
}

func splitCents(rng *rand.Rand, total int64, parts int) []int64 {
	amounts := make([]int64, parts)
	remaining := total
	for i := range parts - 1 {
		maxTake := remaining - int64(parts-1-i)
		take := int64(1)
		if maxTake > 1 {
			take += rng.Int64N(maxTake)
		}
		amounts[i] = take
		remaining -= take
	}
	amounts[parts-1] = remaining
	return amounts
}

func formatCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

func parseCents(t *testing.T, s string) int64 {
	t.Helper()
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	wholeStr, fracStr, ok := strings.Cut(s, ".")
	if !ok {
		whole, err := strconv.ParseInt(s, 10, 64)
		require.NoError(t, err, "amount %q", s)
		if neg {
			return -whole * 100
		}
		return whole * 100
	}
	require.Len(t, fracStr, 2, "amount %q", s)
	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	require.NoError(t, err, "amount %q", s)
	frac, err := strconv.ParseInt(fracStr, 10, 64)
	require.NoError(t, err, "amount %q", s)
	total := whole*100 + frac
	if neg {
		return -total
	}
	return total
}
