package accounting

type templateAccount struct {
	code, name, kind, parent string
	postable                 bool
}

type template struct {
	key, name string
	accounts  []templateAccount
}

var templates = []template{
	{key: "standard", name: "Standard chart", accounts: []templateAccount{
		{"1000", "Assets", "asset", "", false},
		{"1010", "Cash", "asset", "1000", true},
		{"1020", "Bank", "asset", "1000", true},
		{"1200", "Accounts receivable", "asset", "1000", true},
		{"2000", "Liabilities", "liability", "", false},
		{"2010", "Accounts payable", "liability", "2000", true},
		{"3000", "Equity", "equity", "", false},
		{"3010", "Owner’s equity", "equity", "3000", true},
		{"4000", "Revenue", "revenue", "", false},
		{"4010", "Sales", "revenue", "4000", true},
		{"5000", "Expenses", "expense", "", false},
		{"5010", "Operating expenses", "expense", "5000", true},
	}},
	{key: "services", name: "Service business", accounts: []templateAccount{
		{"1000", "Assets", "asset", "", false},
		{"1010", "Bank", "asset", "1000", true},
		{"1020", "Accounts receivable", "asset", "1000", true},
		{"2000", "Liabilities", "liability", "", false},
		{"2010", "Accounts payable", "liability", "2000", true},
		{"3000", "Owner’s equity", "equity", "", true},
		{"4000", "Revenue", "revenue", "", false},
		{"4010", "Service revenue", "revenue", "4000", true},
		{"5000", "Expenses", "expense", "", false},
		{"5010", "Contractor fees", "expense", "5000", true},
		{"5020", "Office expenses", "expense", "5000", true},
	}},
}

type templateOverview struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	AccountCount int    `json:"account_count"`
}
