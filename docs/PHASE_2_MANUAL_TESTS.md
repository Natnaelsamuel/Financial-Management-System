# Phase 2 manual test guide

Run the cases in order on a fresh local company. The walkthrough covers Steps 2.1 through 2.9, from fiscal setup and the first opening balance to batch posting and reopening a period. Expected journal numbers assume this guide supplies the company's first postings. For a failure, record the case, the action, the actual result, and the API request ID if available. [Phase 2 plan](PLAN.md) · [Project status](STATUS.md)

## Set up the test company

1. Start the local stack from the repository root with `make up`. On Windows, the equivalent command is `docker compose --project-directory . -f deploy/docker-compose.yml up --build --wait --wait-timeout 120`.

2. In the web app, create a founder account, verify its email in Mailpit, and sign in. Register **Phase 2 Books A**. If the company is pending, use the platform account to approve it as **Trial** and refresh the founder's workspace. Open **Company setup** and save the profile and accounting preferences. Use **January**, **Gregorian**, **Accrual**, and **ETB**. Add a suffix to the company name for subsequent runs. [Web app](http://localhost:3000) · [Mailpit](http://localhost:8025) · [Approval instructions](../README.md#review-company-registrations-as-a-platform-admin)

3. In the chart step of **Company setup**, choose **Service business**, click **Apply template**, and wait for **Your chart is ready**. If you already applied the Service business template, use the existing chart. Click **Finish setup** if you are still in the wizard.

4. In **Chart of accounts**, click **Import CSV**. Save the file below as `phase-2-chart.csv` in UTF-8, upload it, and click **Preview import** and **Confirm import**. It adds three accounts under the template's existing headers.

   ```csv
   code,name,type,subtype,parent_code,is_postable
   1400,Inactive cash,asset,,1000,true
   2100,VAT payable,liability,vat_output,2000,true
   5100,Rent expense,expense,,5000,true
   ```

   The template already supplies `1000 Assets`, `1010 Cash`, `1020 Bank`, `1200 Accounts receivable`, `3010 Owner's equity`, and `4010 Service revenue`. The template's `3100` is Retained earnings. Use `3010` for the owner's investment in the cases below.

5. In **Chart of accounts**, expand **Assets** and choose **Deactivate** on `1400 Inactive cash`. Keep the other accounts active. In **Company settings**, verify **Posting mode** is **Real-time posting** and **Allow finance members to view all activity** is unchecked.

6. Use the founder as **Admin**. Invite a second account with the **Finance** role from **Team**. Accept the token from Mailpit in a separate browser profile via `POST /api/v1/invitations/{token}/accept`, then sign in to the web app as Finance and select Books A. Keep the profiles separate for role checks. [Invitation acceptance instructions](../README.md#complete-setup-and-invite-a-teammate)

## 1. Create fiscal years and validate the calendar

1. As Admin, open **Fiscal years → New fiscal year**. Create **FY 2031 A** from `2031-01-01` to `2031-02-28` with **Gregorian months**. Verify January and February are numbered `1` and `2`, cover the full range, and both display **Open**.

2. Try a second Gregorian year starting `2031-02-01`, then one starting `2031-04-01`. Use the last day of the respective month as its end. Both saves should fail, and the year list should still show one year. Also verify a monthly start on `2031-03-02` is rejected, and a year from `2031-03-01` to `2032-04-01` exceeds the 13-month cap.

3. Create **FY 2031 B** from `2031-03-01` to `2031-04-15` with **Custom periods**. Enter **March** from `2031-03-01` to `2031-03-30` and **Short April** from `2031-04-01` to `2031-04-15`. Creating it should fail because March 31 is uncovered. Set March's end to `2031-03-31` and try starting Short April on `2031-03-31`. That should fail because the periods overlap. Set Short April's start back to `2031-04-01` and save. Verify both periods are open and the second ends on April 15.

4. As Finance, open **Fiscal years** and expand both years. You can inspect their periods. The **New fiscal year**, **Close year**, and **Close period** actions are absent.

## 2. Preview, replace, correct, and post opening balances

As Admin, open **Opening balances**, enter `2031-01-01`, and preview this UTF-8 file.

```csv
account_code,debit,credit
9999,15.00,
1000,30.00,
1400,,9.00
1010,10.00,5.00
1010,1.001,
1010,0.00,
1010,7.00,
3010,,5.00
```

- [ ] The preview labels the unknown code, header account, inactive account, both sides populated, excessive precision, and zero amount on their respective rows. The totals from the two valid rows are `7.00` debit, `5.00` credit, and `2.00` difference. **Create draft** stays disabled. **Journal entries** remains empty after the preview.

Replace the file with the one below and preview again. Replacing the upload clears the previous preview. Changing the date likewise clears it. Keep the date at `2031-01-01` for this import.

```csv
account_code,debit,credit
1010,200000.00,
3010,,199999.99
```

1. Verify the preview warns about the `0.01` difference and enables **Create draft**. Create it and choose **Review draft**. The entry is a **Draft** with two lines and no journal number. **Post** stays disabled. The **Opening balances** page now shows the current draft. While it exists, a confirmation upload of the same file and date from Swagger returns `409 conflict`.

2. Use **Delete draft** and confirm. Return to **Opening balances** and verify the import form is available again. Preview and import the same file again.

3. Open **Review draft → Edit draft**. Change the `3010` credit to `200000.00` and **Save draft**. On the detail page, verify equal totals and click **Post**. Expect `JE-000001`, **Posted**, and a link to this journal entry from **Opening balances**. The entry remains dated `2031-01-01`.

## 3. Exercise the line editor and a stale draft

1. As Finance, create a journal entry dated `2031-01-09` called **Editor check**. **Save draft** with the lines empty, then open **Edit draft**. The empty draft has no journal number and **Post** stays disabled.

2. Search for `1010` by code and `cash` by name. The picker offers **Cash**. `1400 Inactive cash` and `1000 Assets` are excluded. Select `1010`, enter `0.10` debit, and press **Tab** from the last row's **Memo** field. Verify a row is added and its account control receives focus.

3. Add `1010` debit `0.20` on the new row. Press **Enter** from that row's **Memo** field to add a third row. Select `3010` and try a credit of `0.301`. Saving should show a precision error. Change it to `0.29` and verify a `0.01` difference and a disabled **Post** button. Change it to `0.30` and verify a `0.00` difference and an enabled **Post** button. Choose **Save draft**.

4. Open **Edit draft** for the same entry in two tabs before saving either. Save a changed description in the first tab. In the second tab, enter a different description and click **Save draft**. Expect a version conflict and your local description still in the field. Click **Reload draft** and verify the first tab's description loads.

5. Save the balanced draft with a new date of `2031-05-01`, then click **Post**. Expect a message requiring a fiscal period for the date. Verify the draft still has no number. Delete this practice draft before continuing.

## 4. Post the worked example

The opening balances from Case 2 supply the owner's `200000.00` investment. Add these three entries in order.

1. As Admin, create **Rent** on `2031-01-10`. Debit `5100` by `30000.00` and credit `1010` by `30000.00`. **Save draft**, then **Post** from its detail page. Expect `JE-000002`.

2. As Admin, create **Credit sale** on `2031-02-05`. Debit `1200` by `115000.00`, credit `4010` by `100000.00`, and credit `2100` by `15000.00`. Click **Post** in the new-entry form. Expect `JE-000003` immediately.

3. As Finance, create **Customer payment** on `2031-02-15`. Debit `1010` by `115000.00` and credit `1200` by `115000.00`. Add the memo `Receipt QA-015` to the debit line. Click **Post**. Expect `JE-000004`.

4. In **Journal entries**, apply **Posted**, February 1–28, account `1010`, and search `qa-015` together. Expect only `JE-000004`. Clear the filters and verify four posted entries. Open a posted entry and verify **Edit draft**, **Delete draft**, and **Post** are absent.

## 5. Reconcile the ledger and trial balance

- [ ] On **Chart of accounts**, expand **Assets** and choose **View ledger** for `1010`. With dates blank, opening is `0.00`. The rows for `JE-000001`, `JE-000002`, and `JE-000004` have running balances of `200000.00`, `170000.00`, and `285000.00` in order. Closing is `285000.00`. Click `JE-000004` and verify it opens **Customer payment**.

- [ ] In the same ledger, set **From date** to `2031-02-01` and **To date** to `2031-02-28`. Click **Apply filters**. Opening is `170000.00`. The one posted row is `JE-000004` with debit `115000.00`, and the closing balance is `285000.00`. The credit-normal `2100` ledger shows a positive `15000.00` closing balance for the same date range.

- [ ] In **Trial balance**, apply `2031-01-01` through `2031-02-28`. Expect **Balanced**, opening totals of `0.00`, period debits and credits of `460000.00` each, and closing debits and credits of `315000.00` each. Cash closes at `285000.00` debit, Rent at `30000.00` debit, and credits are `15000.00` VAT, `200000.00` owner's equity, and `100000.00` service revenue. Receivables shows `115000.00` of activity on each side and a zero closing balance. The unused `1020 Bank` row is hidden by default.

- [ ] Check **Roll up headers** and apply the same range. The `1000 Assets` row shows period debits `430000.00`, period credits `145000.00`, and closing debit `285000.00`. Overall totals remain `315000.00` on each closing side. **Export CSV** downloads `trial-balance.csv` with the header row for Assets, the same amounts, and a Totals row. Verify the numbers in a text editor to see the original decimal strings.

- [ ] Apply `2031-02-01` through `2031-03-31` to span both fiscal years. Opening totals are `200000.00` per side, period totals are `230000.00` per side, and closing totals are `315000.00` per side. Apply `2031-03-01` through `2031-03-31` before any March posting. Opening and closing are `315000.00` per side, with `0.00` March activity. Verify Finance can read both reports.

## 6. Close January, test posting rejection, and reverse rent

1. As Admin, try **Close year** for **FY 2031 A** while periods are open. Confirm the action and verify the message requiring all periods to close. Cancel the dialog. Expand the year, select **Close period** for January, and confirm. January shows **Closed** and February stays **Open**.

2. Save a balanced test draft on `2031-01-20` with `1010` debit `1.00` and `3010` credit `1.00`. Click **Post**. Expect the closed-period message and `409 period_closed` in the response. The entry remains a draft with no number. Delete it before continuing.

3. As Finance, open `JE-000002` and verify **Reverse** is absent. As Admin, open it and choose **Reverse**. Check that a blank reason blocks submission. Supply **Duplicate rent** and a reversal date in January. Posting the reversal should be refused with `period_closed`.

4. Change the reversal date to `2031-03-02` and submit. Expect `JE-000005`, a **Reversal** badge, debit `30000.00` to `1010`, and credit `30000.00` to `5100`. **View original entry** opens `JE-000002` with a **Reversed** badge and its original amounts. **View reversal** returns to `JE-000005`.

5. Run the reports through `2031-03-31`. Rent closes at `0.00`, Cash closes at `315000.00`, and the trial balance still balances. Use **Copy as draft** on `JE-000002` and verify the same description, accounts, memos, and amounts, today's UTC date, and an unassigned draft without a journal number. Delete the copy.

## 7. Review and post a batch

1. While still in real-time mode, save **Carryover receipt** as a draft dated `2031-03-11`. Debit `1010` and credit `3010` by `4.25` each. In **Company settings**, change **Posting mode** to **Batch posting**, check **Require a different batch poster**, and click **Save posting settings**. The existing draft stays available for assignment.

2. As Admin, choose **Journal batches → New batch**. Name it **March receipts** and set the control total to `15.00`. Create another new journal entry called **March receipt**, dated `2031-03-12`, with `1010` debit `10.10` and `3010` credit `10.00`. Select **March receipts** in **Batch** and click **Save to batch**. The entry stays unnumbered.

3. On the batch page, use **Add existing draft** to assign **Carryover receipt**. Remove it once and verify it stays in **Journal entries** as a draft. Add it back. The batch shows two entries, debit `14.35`, credit `14.25`, and difference `-0.65`. The posting issue points to **March receipt**. **Post batch** is disabled for the Admin who created the batch.

4. Try saving **Real-time posting** in Company settings while this batch is open. Expect a message to post or delete open batches, with `409 open_batches_exist`. Refresh Settings and verify the saved mode is still batch.

5. Open both the **Trial balance** and the `1010` ledger, including a date range ending in February. Expect links for **2 unposted drafts** and **1 open batch**. The links open the draft and open-batch lists. The report figures reflect the posted entries for the applied dates.

6. As Admin, try **Close period** for March. The confirmation shows both draft links and a single link to **March receipts**, with March still open. Follow a link to verify it opens the affected item, then return to the batch.

7. As Finance, click **Post batch**. Expect a failed post with a link to the unbalanced **March receipt** and code `422 batch_validation_failed`. Both entries remain drafts. Edit that entry and change its credit to `10.10`. Save and try the batch again. Expect `422 control_total_mismatch` with expected `15.00`, actual `14.35`, and difference `-0.65`. Both entries remain drafts.

8. Set **Control total** to `14.35` and click **Save control total**. Verify a `0.00` difference and then **Post batch** as Finance. The batch becomes **Posted**. **Carryover receipt** receives `JE-000006` and **March receipt** receives `JE-000007`. The posted batch's edit and removal controls are absent. The `1010` ledger through March closes at `315014.35`, and the unposted activity banner disappears on both reports.

9. Create an empty batch called **Empty batch check**. Verify the report banner shows **1 open batch** and **Post batch** is disabled on that batch. Use **Delete batch** and confirm. Verify the empty batch and the banner disappear.

For API checks during steps 3–6, post the batch as its creator and expect `403 same_user_cannot_post`. Try `POST /api/v1/journal-entries/{id}/post` on the balanced **Carryover receipt** and expect `409 batch_mode_requires_batch`. Deleting the populated batch through `DELETE /api/v1/journal-batches/{id}` returns `409 conflict`.

## 8. Replace a posted opening balance in batch mode

1. Keep batch posting on. As Admin, reverse `JE-000001` with date `2031-04-02` and reason **Correct opening capital**. The reversal posts individually as `JE-000008`. **Opening balances** shows the import form again. The original remains available in **Journal entries** with its reversal link.
2. On **Opening balances**, preview and import this file for `2031-04-03`.

```csv
account_code,debit,credit
1010,120000.00,
3010,,120000.00
```

3. Use **Review draft → Post**. The unassigned opening balance posts individually as `JE-000009`. Verify it is the current opening balance and the Cash ledger through April 15 closes at `235014.35`.

## 9. Close a year and reopen it for a late posting

1. As Admin, close **Short April** in **FY 2031 B** while March is open. Then close March. Both closes should succeed now that their drafts are resolved.

2. In **FY 2031 A**, close February and then close the year. Verify the year and both periods display **Closed**. **Reopen period** is disabled while the year is closed.

3. Choose **Reopen year** and try a blank reason. The form requires a reason. Enter **Review late February receipt** and confirm. The year shows **Open** and its periods still show **Closed**. Reopen February with reason **Late receipt approved**. January remains closed.

4. Switch to **Real-time posting** now that every batch is posted or deleted. Save. Create and post **Reopened period check** on `2031-02-20` with `1010` debit `1.00` and `3010` credit `1.00`. Expect `JE-000010`.

## 10. Review who changed the books

- [ ] As Admin, open `JE-000002` and its **Audit history**. Use **View changes** to verify the posting records its entry number and totals. The reversal records **Duplicate rent** and the reversal link.
- [ ] In **Audit log**, use **Filters** and the relevant **Action**. Verify `fiscal_year_created` and `fiscal_period_created`, `journal_entry_updated` and `journal_entry_deleted` for the editor exercise, `journal_entry_batch_changed` for the batch assignment, and `journal_batch_posted` for the batch totals and both entry numbers. Check the actor and timestamp as well as the before and after values. The deleted draft's before values include its lines.
- [ ] Check `fiscal_year_closed` and `fiscal_period_closed` for the closing actor and time. Verify `fiscal_year_reopened` and `fiscal_period_reopened` show the entered reason and status change. Check `company_updated` for the posting mode and second-poster setting. Confirm each posting audit event matches a successful post.
- [ ] As Finance, open `JE-000004` and verify your posting appears in its audit history. Open `JE-000003` and verify Admin's activity is hidden. As Admin, enable **Allow finance members to view all activity** and **Save changes** in Company settings. Refresh the Finance page and verify the audit rows are now visible. **Reverse** remains absent for Finance.

## 11. Check API behavior in Swagger

Use the same browser profile and `localhost` hostname as the desired web session. In Swagger choose **Try it out**. Set `X-CSRF-Protection` to `1` on `POST`, `PUT`, `PATCH`, and `DELETE`. The paths below follow `/api/v1`. For IDs, use the links from the UI or the relevant list response. `GET /fiscal-years/{id}` includes period IDs, and journal and ledger URLs include entry and account IDs. [Swagger UI](http://localhost:8080/swagger/) · [API specification](../api/openapi.yaml)

### Pagination and report amounts

- [ ] Call `GET /accounts/{cash_id}/ledger` with `from=2031-01-01`, `to=2031-02-15`, `page_size=1`, and pages `1`, `2`, and `3`. Expect **Opening balances**, **Rent**, and **Customer payment** in order, with running balances `200000.00`, `170000.00`, and `285000.00`. Every response retains opening `0.00` and closing `285000.00`.
- [ ] Call `GET /reports/trial-balance` with `include_zero=true` and `to=2031-02-15`. Verify `1020 Bank` is included with zero amounts and that totals are still `315000.00` per side at closing. Verify monetary fields in JSON are strings.
- [ ] Call `GET /journal-entries` with `status=posted` and `page_size=1`. Check pages `1` and `2` return distinct entries in latest-date-first order. Use `GET /fiscal-periods` with the ID of **FY 2031 A** and the same page size. Page `1` shows January and page `2` shows February. Use `GET /journal-batches` with `status=posted` and `q=March` to find the posted batch.

### State and role checks

- [ ] As Admin, try `POST /journal-entries/{id}/post`, `PUT /journal-entries/{id}`, and `DELETE /journal-entries/{id}` for `JE-000004`. Each returns `409 conflict`. For `PUT`, supply the entry's `entry_date` and `version` from its GET response and an empty `lines` array to send a valid draft-update body. Refresh the journal and verify its posted values are intact.
- [ ] As Admin, submit a valid reason and `reversal_date` of `2031-02-21` to `POST /journal-entries/{id}/reverse` on `JE-000002` and `JE-000005`. Both return `409 conflict` since the original was already reversed and the second entry is a reversal.
- [ ] As Admin, submit the valid Case 8 CSV to `POST /opening-balances/import` with date `2031-02-21` and `dry_run=false`. Expect `409 conflict`. `GET /opening-balances` still returns `JE-000009` with `source_type=opening_balance`. Preview the same file with `opening_date=2031-01-10` and `dry_run=true`. Expect `409 period_closed`.
- [ ] As Finance in Books A, check `GET /opening-balances` and valid write requests for creating a fiscal year, closing or reopening periods or years, reversing an entry, importing opening balances, and changing the posting mode. Expect `403`. A signed-out session gets `401` on `GET /journal-entries`. The platform reviewer gets `403` on company journal and report routes.
- [ ] In the chart as Admin, try to change the code of `2100 VAT payable` or turn it into a header. The existing posted line blocks the change. Use **Delete account** on `2100` and verify the account is deactivated and its posted balance remains in the trial balance.

### Batch settings and version checks

After Case 9, switch Books A back to **Batch posting** and clear **Require a different batch poster**. Create **Batch metadata check** with a `2.00` control total. Read its `version` in `GET /journal-batches/{id}`. Use that version in `PATCH /journal-batches/{id}` with a changed `description` and `control_total` set to `null`. Expect the control total to clear and the version to increase. Repeat the PATCH with the old version and expect `409 version_conflict`. Add a balanced `1.00` Cash debit and Capital credit draft dated `2031-02-21`, then post the batch as its creator. Expect `JE-000011`.

### Tenant isolation

1. Register and approve a fresh **Phase 2 Books B** using a separate owner account. Sign in as its Admin and select Books B. Use this account for the following checks.
2. Call the individual GET routes for a known Books A journal entry, ledger account, fiscal year, and journal batch. Expect `404 not_found` on each. In Books B, verify journal and batch lists are empty, the opening balance endpoint returns `404`, and the trial balance has zero totals. Books A's activity is absent from the audit list.
3. In Books B, attempt `POST /journal-entries` with `save_as_draft=true`, a valid `entry_date`, and a line using the known Books A Cash account ID with `debit: "1.00"`. Expect `400 validation_failed` and verify the local journal stays empty.

## Database checks from the existing suite

With Docker running, use the accounting integration suite to verify database constraints, concurrent posting, gap-free numbering, audit rollback, and row-level isolation with disposable databases.

```sh
cd api
go test -count=1 ./internal/accounting
```

The relevant tests include `TestJournalPostingConcurrency`, `TestJournalBatchConcurrency`, `TestJournalConstraintsAndAccountUsage`, `TestPosterUsesCallerTransaction`, `TestOpeningBalanceConcurrencyAndAuditRollback`, and `TestFiscalYearsAndPeriods`. The manual cases above check what users see through the app and API. [Run checks](../README.md#run-checks)
