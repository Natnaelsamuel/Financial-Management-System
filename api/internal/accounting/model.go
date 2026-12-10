package accounting

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
)

type Account struct {
	ID            uuid.UUID  `json:"id"`
	CompanyID     uuid.UUID  `json:"company_id"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	Subtype       *string    `json:"subtype"`
	ParentID      *uuid.UUID `json:"parent_id"`
	NormalBalance string     `json:"normal_balance"`
	IsPostable    bool       `json:"is_postable"`
	IsActive      bool       `json:"is_active"`
	IsSystem      bool       `json:"is_system"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type NewAccount struct {
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	Type       string     `json:"type"`
	Subtype    *string    `json:"subtype"`
	ParentID   *uuid.UUID `json:"parent_id"`
	IsPostable *bool      `json:"is_postable"`
}

type Changes struct {
	Code       *string                   `json:"code"`
	Name       *string                   `json:"name"`
	Type       *string                   `json:"type"`
	Subtype    NullableChange[string]    `json:"subtype"`
	ParentID   NullableChange[uuid.UUID] `json:"parent_id"`
	IsPostable *bool                     `json:"is_postable"`
}

// NullableChange distinguishes leaving a field alone from explicitly clearing it.
type NullableChange[T any] struct {
	Set   bool
	Value *T
}

func (c *NullableChange[T]) UnmarshalJSON(data []byte) error {
	c.Set = true
	return json.Unmarshal(data, &c.Value)
}

func (c Changes) apply(a Account) Account {
	if c.Code != nil {
		a.Code = *c.Code
	}
	if c.Name != nil {
		a.Name = strings.TrimSpace(*c.Name)
	}
	if c.Type != nil {
		a.Type = *c.Type
	}
	if c.Subtype.Set {
		a.Subtype = c.Subtype.Value
	}
	if c.ParentID.Set {
		a.ParentID = c.ParentID.Value
	}
	if c.IsPostable != nil {
		a.IsPostable = *c.IsPostable
	}
	return a
}

var (
	codePattern    = regexp.MustCompile(`^[A-Za-z0-9]{1,20}$`)
	subtypePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

func validate(a Account) error {
	if !codePattern.MatchString(a.Code) {
		return fieldProblem("validation_failed", "Code must contain 1 to 20 ASCII letters or digits", "code")
	}
	if a.Name == "" || utf8.RuneCountInString(a.Name) > 200 || strings.ContainsRune(a.Name, 0) {
		return fieldProblem("validation_failed", "Name must contain 1 to 200 characters", "name")
	}
	switch a.Type {
	case "asset", "liability", "equity", "revenue", "expense":
	default:
		return fieldProblem("validation_failed", "Provide a valid account type", "type")
	}
	if a.Subtype != nil && !subtypePattern.MatchString(*a.Subtype) {
		return fieldProblem("validation_failed", "Subtype must start with a lowercase letter and contain up to 64 lowercase letters, digits, or underscores", "subtype")
	}
	if a.ParentID != nil && *a.ParentID == uuid.Nil {
		return fieldProblem("validation_failed", "Provide a valid parent account ID", "parent_id")
	}
	return nil
}

type Page[T any] struct {
	Items    []T   `json:"items"`
	Page     int32 `json:"page"`
	PageSize int32 `json:"page_size"`
}

type AccountNode struct {
	Account
	Children []*AccountNode `json:"children"`
}

func accountFrom(row accountingsql.AccountingAccount) Account {
	return Account{
		ID: row.ID, CompanyID: row.CompanyID, Code: row.Code, Name: row.Name, Type: row.Type,
		Subtype: row.Subtype, ParentID: row.ParentID, NormalBalance: row.NormalBalance,
		IsPostable: row.IsPostable, IsActive: row.IsActive, IsSystem: row.IsSystem,
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
}

func snapshot(a Account) audit.Snapshot {
	return audit.Snapshot{
		"id": a.ID, "company_id": a.CompanyID, "code": a.Code, "name": a.Name, "type": a.Type,
		"subtype": a.Subtype, "parent_id": a.ParentID, "normal_balance": a.NormalBalance,
		"is_postable": a.IsPostable, "is_active": a.IsActive, "is_system": a.IsSystem,
		"created_at": a.CreatedAt, "updated_at": a.UpdatedAt,
	}
}

func parseGregorianDate(value, field string) (time.Time, error) {
	date, err := time.Parse(time.DateOnly, value)
	if err != nil || date.Year() == 0 {
		return time.Time{}, fieldProblem("validation_failed", "Provide a Gregorian date in YYYY-MM-DD format", field)
	}
	return date, nil
}

type dateRange struct {
	from, to pgtype.Date
}

func parseDateRange(query url.Values) (dateRange, error) {
	var dates dateRange
	if value := query.Get("from"); value != "" {
		date, err := parseGregorianDate(value, "from")
		if err != nil {
			return dateRange{}, err
		}
		dates.from = pgtype.Date{Time: date, Valid: true}
	}
	if value := query.Get("to"); value != "" {
		date, err := parseGregorianDate(value, "to")
		if err != nil {
			return dateRange{}, err
		}
		dates.to = pgtype.Date{Time: date, Valid: true}
	}
	if dates.from.Valid && dates.to.Valid && dates.to.Time.Before(dates.from.Time) {
		return dateRange{}, fieldProblem("validation_failed", "End date must be on or after the start date", "to")
	}
	return dates, nil
}

func nullableUTCTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	utc := value.Time.UTC()
	return &utc
}
