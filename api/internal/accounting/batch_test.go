package accounting_test

import (
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

func TestChartImports(t *testing.T) {
	const templates = "/api/v1/account-templates"
	const commit = accountsPath + "/import"
	const preview = commit + "/preview"
	const header = "code,name,type,parent_code,is_postable\n"
	type report struct {
		CanImport bool `json:"can_import"`
		Imported  int  `json:"imported"`
		Rows      []struct {
			Line     int      `json:"line"`
			Errors   []string `json:"errors"`
			Warnings []string `json:"warnings"`
		} `json:"rows"`
	}
	f := newFixture(t)
	admin, company := f.admin(t, "batch-admin@example.test")
	other, _ := f.admin(t, "other-batch-admin@example.test")
	finance, financeID := f.user(t, "batch-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: company.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), "INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')", company, financeID)
		return err
	}))
	finance.selectCompany(t, company)
	for _, route := range []struct{ method, path string }{
		{"GET", templates}, {"POST", templates + "/standard/apply"}, {"POST", preview}, {"POST", commit},
	} {
		finance.failure(t, route.method, route.path, nil, 403, "forbidden")
	}
	admin.request(t, "GET", templates, nil, 200)
	admin.failure(t, "POST", templates+"/missing/apply", nil, 404, "not_found")
	applied := decode[report](t, admin.request(t, "POST", templates+"/standard/apply", nil, 200))
	require.True(t, applied.CanImport)
	require.Positive(t, applied.Imported)
	duplicate := decode[report](t, admin.request(t, "POST", templates+"/standard/apply", nil, 200))
	require.False(t, duplicate.CanImport)
	require.Zero(t, duplicate.Imported)

	// Preview works with child-first ordering, which confirmation must reorder.
	valid := map[string]string{"csv": header + "X110,Office safe,asset,X100,true\nX100,Physical storage,asset,,false\n"}
	checked := decode[report](t, admin.request(t, "POST", preview, valid, 200))
	require.True(t, checked.CanImport)
	require.Zero(t, checked.Imported)
	before := admin.request(t, "GET", accountsPath+"?tree=true", nil, 200)
	require.NotContains(t, before.Body.String(), "Office safe")
	created := decode[report](t, admin.request(t, "POST", commit, valid, 200))
	require.Equal(t, 2, created.Imported)
	tree := decode[accounting.Page[*accounting.AccountNode]](t, admin.request(t, "GET", accountsPath+"?tree=true", nil, 200))
	root := tree.Items[len(tree.Items)-1]
	require.Equal(t, "X100", root.Code)
	require.Len(t, root.Children, 1)
	require.Equal(t, "X110", root.Children[0].Code)
	logs := admin.request(t, "GET", "/api/v1/audit-logs?entity_type=account", nil, 200)
	require.Contains(t, logs.Body.String(), "Office safe")

	bad := map[string]string{"csv": header + "X100,Existing,asset,,false\nA,Cycle A,asset,B,false\nB,Cycle B,asset,A,false\nD,Draft,asset,,true\n"}
	blocked := decode[report](t, admin.request(t, "POST", commit, bad, 200))
	require.False(t, blocked.CanImport)
	require.Zero(t, blocked.Imported)
	require.NotEmpty(t, blocked.Rows[0].Errors)
	require.Contains(t, blocked.Rows[1].Errors[0], "cycle")
	require.NotContains(t, admin.request(t, "GET", accountsPath, nil, 200).Body.String(), "Draft")
	admin.failure(t, "POST", preview, map[string]string{"csv": "name,code\nX,X"}, 400, "validation_failed")
	admin.request(t, "POST", accountsPath+"/"+root.ID.String()+"/deactivate", nil, 200)
	warning := decode[report](t, admin.request(t, "POST", preview, map[string]string{"csv": header + "X120,New safe,asset,X100,true\n"}, 200))
	require.True(t, warning.CanImport)
	require.NotEmpty(t, warning.Rows[0].Warnings)

	foreign := decode[report](t, other.request(t, "POST", preview, map[string]string{"csv": header + "X120,Foreign child,asset,X100,true\n"}, 200))
	require.False(t, foreign.CanImport)
	require.Contains(t, foreign.Rows[0].Errors[0], "not found")
	// Company-local codes can be used by another tenant.
	require.True(t, decode[report](t, other.request(t, "POST", commit, valid, 200)).CanImport)
}
