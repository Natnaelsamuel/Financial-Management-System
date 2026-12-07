package accounting_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
)

const (
	templatesPath     = "/api/v1/account-templates"
	applyTemplatePath = accountsPath + "/apply-template"
	importPath        = accountsPath + "/import"
	previewPath       = importPath + "?dry_run=true"
	exportPath        = accountsPath + "/export"
	csvHeader         = "code,name,type,subtype,parent_code,is_postable\n"
)

type importReport struct {
	CanImport bool     `json:"can_import"`
	Imported  int      `json:"imported"`
	Warnings  []string `json:"warnings"`
	Rows      []struct {
		Line     int      `json:"line"`
		Errors   []string `json:"errors"`
		Warnings []string `json:"warnings"`
	} `json:"rows"`
}

func TestAccountTemplates(t *testing.T) {
	f := newFixture(t)
	admin, company := f.admin(t, "template-admin@example.test")
	other, otherCompany := f.admin(t, "other-template-admin@example.test")
	type template struct {
		ID           uuid.UUID `json:"id"`
		Key          string    `json:"key"`
		Description  string    `json:"description"`
		IsDraft      bool      `json:"is_draft"`
		AccountCount int       `json:"account_count"`
	}
	catalog := decode[[]template](t, admin.request(t, "GET", templatesPath, nil, 200))
	require.Len(t, catalog, 2)
	require.Equal(t, "service", catalog[0].Key)
	require.Equal(t, "trading", catalog[1].Key)
	for _, item := range catalog {
		require.NotEqual(t, uuid.Nil, item.ID)
		require.NotEmpty(t, item.Description)
		require.True(t, item.IsDraft)
		require.Positive(t, item.AccountCount)
	}
	admin.failure(t, "POST", applyTemplatePath, map[string]string{}, 400, "validation_failed")
	admin.failure(t, "POST", applyTemplatePath, map[string]string{"template_key": "missing"}, 404, "not_found")
	service := map[string]string{"template_key": "service"}
	require.Equal(t, 403, admin.send(t.Context(), "POST", applyTemplatePath, []byte(`{"template_key":"service"}`), false).Code)
	response := admin.request(t, "POST", applyTemplatePath, service, 200)
	applied := decode[importReport](t, response)
	require.True(t, applied.CanImport)
	require.Empty(t, applied.Warnings)
	require.Equal(t, catalog[0].AccountCount, applied.Imported)
	require.Len(t, applied.Rows, applied.Imported)
	assertCreatedAudits(t, f, company, response, applied.Imported)

	tree := decode[accounting.Page[*accounting.AccountNode]](t, admin.request(t, "GET", accountsPath+"?tree=true", nil, 200))
	require.Len(t, tree.Items, 5)
	var rootCodes, subtypes []string
	for _, root := range tree.Items {
		rootCodes = append(rootCodes, root.Code)
		require.False(t, root.IsPostable)
		for _, child := range root.Children {
			if child.Subtype != nil {
				subtypes = append(subtypes, *child.Subtype)
				if *child.Subtype == "retained_earnings" {
					require.True(t, child.IsSystem)
					admin.failure(t, "POST", accountsPath+"/"+child.ID.String()+"/deactivate", nil, 409, "conflict")
				}
			}
		}
	}
	require.Equal(t, []string{"1000", "2000", "3000", "4000", "5000"}, rootCodes)
	require.ElementsMatch(t, []string{"cash", "bank", "accounts_receivable", "accounts_payable", "retained_earnings"}, subtypes)
	admin.failure(t, "POST", applyTemplatePath, service, 409, "conflict")

	require.Equal(t, csvHeader, other.request(t, "GET", exportPath, nil, 200).Body.String())
	unrelated := other.create(t, accountPayload("UNRELATED", "expense", nil, true))
	path := accountsPath + "/" + unrelated.ID.String()
	other.request(t, "POST", path+"/deactivate", nil, 200)
	blocked := other.request(t, "POST", applyTemplatePath, service, 409)
	require.Contains(t, blocked.Body.String(), "empty chart")
	require.Empty(t, f.accountAudits(t, otherCompany, blocked))
	require.Equal(t, csvHeader+"UNRELATED,UNRELATED,expense,,,true\n", other.request(t, "GET", exportPath, nil, 200).Body.String())
	other.request(t, "DELETE", path, nil, 204)
	trading := other.request(t, "POST", templatesPath+"/standard/apply", nil, 200)
	tradingReport := decode[importReport](t, trading)
	require.Empty(t, tradingReport.Warnings)
	require.Equal(t, catalog[1].AccountCount, tradingReport.Imported)
	assertCreatedAudits(t, f, otherCompany, trading, tradingReport.Imported)
	require.Contains(t, other.request(t, "GET", exportPath, nil, 200).Body.String(), "1300,Inventory,asset")
	other.failure(t, "POST", templatesPath+"/services/apply", nil, 409, "conflict")

	t.Run("concurrent template applications", func(t *testing.T) {
		admin.selectCompany(t, admin.registerCompany(t))
		start := make(chan struct{})
		statuses := make(chan int, 2)
		for _, key := range []string{"service", "trading"} {
			payload, err := json.Marshal(map[string]string{"template_key": key})
			require.NoError(t, err)
			go func() {
				<-start
				statuses <- admin.send(t.Context(), "POST", applyTemplatePath, payload, true).Code
			}()
		}
		close(start)
		require.ElementsMatch(t, []int{200, 409}, []int{<-statuses, <-statuses})
	})
}

func TestChartCSV(t *testing.T) {
	f := newFixture(t)
	admin, company := f.admin(t, "import-admin@example.test")
	other, otherCompany := f.admin(t, "other-import-admin@example.test")

	// A child can precede its parent. Quoted commas, quotes, and newlines must round-trip.
	child := "X110,\"Office safe, \"\"reserve\"\"\nsecond line\",asset,cash,X100,true\n"
	parent := "X100,Physical storage,asset,,,false\n"
	valid := csvHeader + child + parent
	preview := uploadCSV(t, admin, previewPath, valid, 200)
	checked := decode[importReport](t, preview)
	require.True(t, checked.CanImport)
	require.Zero(t, checked.Imported)
	require.Len(t, checked.Rows, 2)
	require.Equal(t, 4, checked.Rows[1].Line)
	require.Len(t, checked.Warnings, 4)
	for _, subtype := range []string{"bank", "accounts_receivable", "accounts_payable", "retained_earnings"} {
		require.Contains(t, checked.Warnings, "Chart is missing an account with subtype "+subtype)
	}
	require.Equal(t, csvHeader, admin.request(t, "GET", exportPath, nil, 200).Body.String())
	require.Empty(t, f.accountAudits(t, company, preview))

	created := uploadCSV(t, admin, importPath+"?dry_run=false", valid, 200)
	confirmed := decode[importReport](t, created)
	require.True(t, confirmed.CanImport)
	require.Equal(t, 2, confirmed.Imported)
	require.Equal(t, checked.Warnings, confirmed.Warnings)
	assertCreatedAudits(t, f, company, created, 2)
	tree := decode[accounting.Page[*accounting.AccountNode]](t, admin.request(t, "GET", accountsPath+"?tree=true", nil, 200))
	require.Len(t, tree.Items, 1)
	root := tree.Items[0]
	require.Equal(t, "X100", root.Code)
	require.Len(t, root.Children, 1)
	require.Equal(t, "X110", root.Children[0].Code)
	require.Equal(t, &root.ID, root.Children[0].ParentID)

	bad := csvHeader + "X100,Existing,asset,,,false\nA,Cycle A,asset,,B,false\nB,Cycle B,asset,,A,false\nwrong,field count\nD,Draft,asset,,,true\n"
	for _, path := range []string{previewPath, importPath} {
		response := uploadCSV(t, admin, path, bad, 200)
		blocked := decode[importReport](t, response)
		require.False(t, blocked.CanImport)
		require.Zero(t, blocked.Imported)
		require.NotEmpty(t, blocked.Rows[0].Errors)
		require.Contains(t, blocked.Rows[1].Errors[0], "cycle")
		require.Contains(t, blocked.Rows[3].Errors[0], "field count")
		require.Empty(t, f.accountAudits(t, company, response))
	}
	require.NotContains(t, admin.request(t, "GET", exportPath, nil, 200).Body.String(), "Draft")
	for _, query := range []string{"?dry_run=yes", "?dry_run=", "?dry_run=%ZZ", "?dry_run=false&dry_run=true"} {
		invalid := uploadCSV(t, admin, importPath+query, csvHeader+"G,Good,asset,,,true\n", 400)
		require.Contains(t, invalid.Body.String(), "validation_failed")
	}
	admin.failure(t, "POST", importPath, map[string]string{"csv": "name,code\nX,X"}, 400, "validation_failed")
	invalidEncoding := uploadCSV(t, admin, previewPath, csvHeader+"R,\xff,asset,,,true\n", 400)
	require.Contains(t, invalidEncoding.Body.String(), "UTF-8")

	admin.request(t, "POST", accountsPath+"/"+root.ID.String()+"/deactivate", nil, 200)
	legacy := map[string]string{"csv": "code,name,type,parent_code\nX120,New safe,asset,X100\n"}
	warning := decode[importReport](t, admin.request(t, "POST", importPath+"/preview", legacy, 200))
	require.True(t, warning.CanImport)
	require.Zero(t, warning.Imported)
	require.Equal(t, []string{"Parent account is inactive"}, warning.Rows[0].Warnings)
	require.Equal(t, checked.Warnings, warning.Warnings)
	foreign := decode[importReport](t, other.request(t, "POST", importPath+"?company_id="+company.String(), legacy, 200))
	require.False(t, foreign.CanImport)
	require.Contains(t, foreign.Rows[0].Errors[0], "not found")
	otherCSV := other.request(t, "GET", exportPath+"?company_id="+company.String(), nil, 200).Body.String()
	require.Equal(t, csvHeader, otherCSV)
	empty := decode[importReport](t, uploadCSV(t, other, importPath, otherCSV, 200))
	require.True(t, empty.CanImport)
	require.Zero(t, empty.Imported)

	exported := admin.request(t, "GET", exportPath, nil, 200)
	require.Equal(t, "text/csv; charset=utf-8", exported.Header().Get("Content-Type"))
	require.Equal(t, `attachment; filename="chart-of-accounts.csv"`, exported.Header().Get("Content-Disposition"))
	require.Equal(t, csvHeader+parent+child, exported.Body.String())
	imported := uploadCSV(t, other, importPath, exported.Body.String(), 200)
	require.Equal(t, 2, decode[importReport](t, imported).Imported)
	assertCreatedAudits(t, f, otherCompany, imported, 2)
	require.Equal(t, exported.Body.String(), other.request(t, "GET", exportPath, nil, 200).Body.String())

	t.Run("accepts 2 MiB and more than 500 rows", func(t *testing.T) {
		var large strings.Builder
		large.WriteString(csvHeader)
		for i := range 501 {
			fmt.Fprintf(&large, "B%d,Bulk account,expense,,,true\n", i)
		}
		const maxBytes = 2 << 20
		atLimit := strings.TrimSuffix(large.String(), "\n") + strings.Repeat(" ", maxBytes-large.Len()) + "\n"
		require.Len(t, atLimit, maxBytes)
		oversized := uploadCSV(t, other, previewPath, atLimit+"\n", 400)
		require.Contains(t, oversized.Body.String(), "2 MiB")
		result := decode[importReport](t, uploadCSV(t, other, importPath, atLimit, 200))
		require.True(t, result.CanImport)
		require.Equal(t, 501, result.Imported)
		rows, err := csv.NewReader(other.request(t, "GET", exportPath, nil, 200).Body).ReadAll()
		require.NoError(t, err)
		require.Len(t, rows, 1+2+501)
	})

	t.Run("an audit error rolls back the whole import", func(t *testing.T) {
		_, err := f.owner.Exec(t.Context(), `ALTER TABLE audit.audit_logs ADD CONSTRAINT reject_one_import
			CHECK ((after->>'code') IS DISTINCT FROM 'ROLLBACK2') NOT VALID`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := f.owner.Exec(context.Background(), `ALTER TABLE audit.audit_logs DROP CONSTRAINT reject_one_import`)
			require.NoError(t, err)
		})
		batch := csvHeader + "ROLLBACK1,First,asset,,,true\nROLLBACK2,Second,asset,,,true\n"
		result := uploadCSV(t, admin, importPath, batch, 500)
		require.Contains(t, result.Body.String(), "internal_error")
		require.Equal(t, exported.Body.String(), admin.request(t, "GET", exportPath, nil, 200).Body.String())
		require.Empty(t, f.accountAudits(t, company, result))
	})
}

func assertCreatedAudits(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, count int) {
	t.Helper()
	entries := f.accountAudits(t, companyID, response)
	require.Len(t, entries, count)
	for _, entry := range entries {
		require.Equal(t, "account_created", entry.Action)
		require.Nil(t, entry.Before)
		require.Equal(t, entry.EntityID.String(), entry.After["id"])
		require.Equal(t, companyID.String(), entry.After["company_id"])
		require.NotEmpty(t, entry.After["code"])
	}
}

func uploadCSV(t *testing.T, client *client, path, content string, status int) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "chart.csv")
	require.NoError(t, err)
	_, err = io.WriteString(file, content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	response := client.sendBody(t.Context(), http.MethodPost, path, &body, writer.FormDataContentType(), true)
	require.Equal(t, status, response.Code, response.Body.String())
	require.NotEmpty(t, response.Header().Get("X-Request-ID"))
	return response
}
