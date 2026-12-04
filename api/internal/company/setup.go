package company

import "strings"

type SetupStatus struct {
	Complete bool       `json:"complete"`
	Steps    SetupSteps `json:"steps"`
}

type SetupSteps struct {
	CompanyDetails     bool `json:"company_details"`
	AccountingSettings bool `json:"accounting_settings"`
}

func setupFields(fields ...bool) int32 {
	var mask int32
	for index, supplied := range fields {
		if supplied {
			mask |= 1 << index
		}
	}
	return mask
}

func companySetup(c Company) SetupStatus {
	// Earlier registrations could specify non-default accounting values.
	confirmed := c.accountingSetupFields | setupFields(
		c.FiscalYearStartMonth != 1, c.CalendarType != "gregorian", c.AccountingMethod != "accrual", c.BaseCurrency != "ETB",
	)
	steps := SetupSteps{
		CompanyDetails:     strings.TrimSpace(c.Name) != "" && strings.TrimSpace(c.TIN) != "" && strings.TrimSpace(c.Address) != "",
		AccountingSettings: confirmed == 15,
	}
	return SetupStatus{Complete: steps.CompanyDetails && steps.AccountingSettings, Steps: steps}
}
