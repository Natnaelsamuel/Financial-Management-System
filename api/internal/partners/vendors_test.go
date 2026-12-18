package partners_test

import (
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
)

const vendorsPath = "/api/v1/vendors"

type idResult struct {
	ID uuid.UUID `json:"id"`
}

type vendorResponse struct {
	ID                       uuid.UUID  `json:"id"`
	CompanyID                uuid.UUID  `json:"company_id"`
	Code                     string     `json:"code"`
	Name                     string     `json:"name"`
	TIN                      string     `json:"tin"`
	VATRegistrationNumber    string     `json:"vat_registration_number"`
	ContactName              string     `json:"contact_name"`
	Phone                    string     `json:"phone"`
	Email                    string     `json:"email"`
	Address                  string     `json:"address"`
	BankName                 string     `json:"bank_name"`
	BankAccountNumber        string     `json:"bank_account_number"`
	PaymentTermsDays         int32      `json:"payment_terms_days"`
	DefaultWithholdingRateID *uuid.UUID `json:"default_withholding_rate_id"`
	IsActive                 bool       `json:"is_active"`
	Notes                    string     `json:"notes"`
	Warnings                 []string   `json:"warnings"`
}

type vendorPage struct {
	Items    []vendorResponse `json:"items"`
	Page     int32            `json:"page"`
	PageSize int32            `json:"page_size"`
}

type vendorBalanceResponse struct {
	VendorID         uuid.UUID `json:"vendor_id"`
	BillsOutstanding string    `json:"bills_outstanding"`
	UnappliedCredits string    `json:"unapplied_credits"`
	NetBalance       string    `json:"net_balance"`
}

func TestVendors(t *testing.T) {
	f := newFixture(t)
	admin, companyID := f.admin(t, "vend-admin@example.test")
	other, _ := f.admin(t, "vend-other@example.test")

	finance, financeID := f.user(t, "vend-finance@example.test")
	require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO company.memberships (company_id, user_id, role) VALUES ($1, $2, 'finance')`, companyID, financeID)
		return err
	}))
	finance.selectCompany(t, companyID)

	platform, platformID := f.user(t, "vend-platform@example.test")
	_, err := f.owner.Exec(t.Context(), `UPDATE auth.users SET is_platform_admin = true WHERE id = $1`, platformID)
	require.NoError(t, err)
	platform.selectCompany(t, platform.registerCompany(t))

	// Tax rates for default_withholding_rate_id validation
	whtPurchases := decode[idResult](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "WHT 2% Purchases", "rate": "2", "kind": "withholding", "applies_to": "purchases",
	}, 201)).ID
	whtBoth := decode[idResult](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "WHT 3% Both", "rate": "3", "kind": "withholding", "applies_to": "both",
	}, 201)).ID
	whtSalesOnly := decode[idResult](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "WHT Sales Only", "rate": "2", "kind": "withholding", "applies_to": "sales",
	}, 201)).ID
	vatPurchases := decode[idResult](t, admin.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "VAT 15% Purchases", "rate": "15", "kind": "vat", "applies_to": "purchases",
	}, 201)).ID
	otherWht := decode[idResult](t, other.request(t, "POST", "/api/v1/tax-rates", map[string]any{
		"name": "Other WHT", "rate": "2", "kind": "withholding", "applies_to": "purchases",
	}, 201)).ID

	t.Run("CRUD, code sequencing, withholding rate validation, duplicate TIN warning, and audit", func(t *testing.T) {
		guest := newClient(t, f.router)
		guest.request(t, "GET", vendorsPath, nil, 401)
		platform.failure(t, "GET", vendorsPath, nil, 403, "forbidden")

		// Validation checks
		admin.failure(t, "POST", vendorsPath, map[string]any{"name": "   "}, 400, "validation_failed")
		admin.failure(t, "POST", vendorsPath, map[string]any{"name": "Bad Terms", "payment_terms_days": -1}, 400, "validation_failed")
		admin.failure(t, "POST", vendorsPath, map[string]any{"name": "Bad Email", "email": "not-an-email"}, 400, "validation_failed")
		admin.failure(t, "POST", vendorsPath, map[string]any{"name": "Sales WHT", "default_withholding_rate_id": whtSalesOnly}, 400, "validation_failed")
		admin.failure(t, "POST", vendorsPath, map[string]any{"name": "VAT Rate", "default_withholding_rate_id": vatPurchases}, 400, "validation_failed")
		admin.failure(t, "POST", vendorsPath, map[string]any{"name": "Foreign Rate", "default_withholding_rate_id": otherWht}, 400, "validation_failed")

		firstRes := admin.request(t, "POST", vendorsPath, map[string]any{
			"name":                        "Ethio Supplies PLC",
			"tin":                         "0098765432",
			"vat_registration_number":     "VAT-V001",
			"contact_name":                "Kebede",
			"phone":                       "+251911000099",
			"email":                       "ap@ethiosupplies.test",
			"address":                     "Kazanchis, Addis Ababa",
			"bank_name":                   "Commercial Bank of Ethiopia",
			"bank_account_number":         "1000123456789",
			"payment_terms_days":          30,
			"default_withholding_rate_id": whtPurchases,
			"notes":                       "Primary supplier",
		}, 201)
		first := decode[vendorResponse](t, firstRes)
		require.Equal(t, "V-000001", first.Code)
		require.Equal(t, "Ethio Supplies PLC", first.Name)
		require.Equal(t, "Commercial Bank of Ethiopia", first.BankName)
		require.Equal(t, "1000123456789", first.BankAccountNumber)
		require.NotNil(t, first.DefaultWithholdingRateID)
		require.Equal(t, whtPurchases, *first.DefaultWithholdingRateID)
		require.True(t, first.IsActive)
		require.Empty(t, first.Warnings)
		assertVendorAudit(t, f, companyID, firstRes, "vendor_created", first.ID)

		// Finance can create and edit vendors; duplicate TIN returns a warning, not an error.
		secondRes := finance.request(t, "POST", vendorsPath, map[string]any{
			"name":                        "Duplicate TIN Vendor",
			"tin":                         "0098765432",
			"default_withholding_rate_id": whtBoth,
		}, 201)
		second := decode[vendorResponse](t, secondRes)
		require.Equal(t, "V-000002", second.Code)
		require.Len(t, second.Warnings, 1)
		assertVendorAudit(t, f, companyID, secondRes, "vendor_created", second.ID)

		// Finance can update and clear default_withholding_rate_id via explicit null.
		patchRes := finance.request(t, "PATCH", vendorsPath+"/"+first.ID.String(), map[string]any{
			"name":                        "Ethio Supplies Updated",
			"default_withholding_rate_id": nil,
		}, 200)
		updated := decode[vendorResponse](t, patchRes)
		require.Equal(t, "Ethio Supplies Updated", updated.Name)
		require.Nil(t, updated.DefaultWithholdingRateID)
		require.Len(t, updated.Warnings, 1)
		assertVendorAudit(t, f, companyID, patchRes, "vendor_updated", first.ID)

		// Clearing second's TIN removes the warning on subsequent update.
		cleared := decode[vendorResponse](t, finance.request(t, "PATCH", vendorsPath+"/"+second.ID.String(), map[string]any{
			"tin": "",
		}, 200))
		require.Empty(t, cleared.Warnings)

		// Read single vendor
		fetched := decode[vendorResponse](t, finance.request(t, "GET", vendorsPath+"/"+first.ID.String(), nil, 200))
		require.Equal(t, "Ethio Supplies Updated", fetched.Name)

		// Delete is not allowed (vendors are never deleted)
		admin.request(t, "DELETE", vendorsPath+"/"+first.ID.String(), nil, 405)
	})

	t.Run("search, active filter, deactivation roles, balance, and cross-tenant isolation", func(t *testing.T) {
		list := decode[vendorPage](t, finance.request(t, "GET", vendorsPath, nil, 200))
		require.Len(t, list.Items, 2)
		firstID := list.Items[0].ID

		byCode := decode[vendorPage](t, finance.request(t, "GET", vendorsPath+"?q=V-000002", nil, 200))
		require.Len(t, byCode.Items, 1)
		require.Equal(t, "V-000002", byCode.Items[0].Code)

		byTIN := decode[vendorPage](t, finance.request(t, "GET", vendorsPath+"?q=0098765432", nil, 200))
		require.Len(t, byTIN.Items, 1)
		require.Equal(t, firstID, byTIN.Items[0].ID)

		// Finance cannot deactivate or reactivate; Admin can.
		finance.failure(t, "POST", vendorsPath+"/"+firstID.String()+"/deactivate", nil, 403, "forbidden")
		deactRes := admin.request(t, "POST", vendorsPath+"/"+firstID.String()+"/deactivate", nil, 200)
		deactivated := decode[vendorResponse](t, deactRes)
		require.False(t, deactivated.IsActive)
		assertVendorAudit(t, f, companyID, deactRes, "vendor_deactivated", firstID)

		activeOnly := decode[vendorPage](t, finance.request(t, "GET", vendorsPath+"?is_active=true", nil, 200))
		require.Len(t, activeOnly.Items, 1)
		inactiveOnly := decode[vendorPage](t, finance.request(t, "GET", vendorsPath+"?is_active=false", nil, 200))
		require.Len(t, inactiveOnly.Items, 1)
		require.Equal(t, firstID, inactiveOnly.Items[0].ID)

		finance.failure(t, "POST", vendorsPath+"/"+firstID.String()+"/reactivate", nil, 403, "forbidden")
		reactRes := admin.request(t, "POST", vendorsPath+"/"+firstID.String()+"/reactivate", nil, 200)
		reactivated := decode[vendorResponse](t, reactRes)
		require.True(t, reactivated.IsActive)
		assertVendorAudit(t, f, companyID, reactRes, "vendor_reactivated", firstID)

		// Stubbed balance returns zero amounts until purchase bills/payments exist.
		bal := decode[vendorBalanceResponse](t, finance.request(t, "GET", vendorsPath+"/"+firstID.String()+"/balance", nil, 200))
		require.Equal(t, firstID, bal.VendorID)
		require.Equal(t, "0.00", bal.BillsOutstanding)
		require.Equal(t, "0.00", bal.UnappliedCredits)
		require.Equal(t, "0.00", bal.NetBalance)

		// Cross-tenant isolation (API + RLS)
		other.failure(t, "GET", vendorsPath+"/"+firstID.String(), nil, 404, "not_found")
		other.failure(t, "PATCH", vendorsPath+"/"+firstID.String(), map[string]any{"name": "Stolen"}, 404, "not_found")
		other.failure(t, "POST", vendorsPath+"/"+firstID.String()+"/deactivate", nil, 404, "not_found")
		other.failure(t, "GET", vendorsPath+"/"+firstID.String()+"/balance", nil, 404, "not_found")
		otherList := decode[vendorPage](t, other.request(t, "GET", vendorsPath+"?company_id="+companyID.String(), nil, 200))
		require.Empty(t, otherList.Items)

		var rlsCount int
		require.NoError(t, f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: uuid.New().String()}, func(tx pgx.Tx) error {
			return tx.QueryRow(t.Context(), `SELECT count(*) FROM partners.vendors`).Scan(&rlsCount)
		}))
		require.Equal(t, 0, rlsCount)
	})
}

func assertVendorAudit(t *testing.T, f fixture, companyID uuid.UUID, response *httptest.ResponseRecorder, action string, entityID uuid.UUID) {
	t.Helper()
	var count int
	err := f.pool.WithTx(t.Context(), db.TxOptions{CompanyID: companyID.String()}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `
			SELECT count(*) FROM audit.audit_logs
			WHERE company_id = $1 AND request_id = $2 AND action = $3 AND entity_id = $4
		`, companyID, response.Header().Get("X-Request-ID"), action, entityID).Scan(&count)
	})
	require.NoError(t, err)
	require.Equal(t, 1, count)
}
