package accounting

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type NewFiscalYear struct {
	Name      string            `json:"name"`
	StartDate string            `json:"start_date"`
	EndDate   string            `json:"end_date"`
	Mode      string            `json:"mode"`
	Periods   []NewFiscalPeriod `json:"periods"`
}

type NewFiscalPeriod struct {
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type fiscalDates struct{ start, end time.Time }

type fiscalYearSpec struct {
	name string
	fiscalDates
	periods []fiscalPeriodSpec
}

type fiscalPeriodSpec struct {
	name string
	fiscalDates
}

const maxFiscalYearMonths = 13

func prepareFiscalYear(input NewFiscalYear) (fiscalYearSpec, error) {
	name := strings.TrimSpace(input.Name)
	if !validFiscalName(name) {
		return fiscalYearSpec{}, fieldProblem("validation_failed", "Name must contain 1 to 200 characters", "name")
	}
	dates, err := parseFiscalDates(input.StartDate, input.EndDate, "")
	if err != nil {
		return fiscalYearSpec{}, err
	}
	// Match PostgreSQL's month arithmetic by clamping to the target month's last day.
	limitMonth := time.Date(dates.start.Year(), dates.start.Month()+maxFiscalYearMonths, 1, 0, 0, 0, 0, time.UTC)
	limitDay := min(dates.start.Day(), limitMonth.AddDate(0, 1, -1).Day())
	if !dates.end.Before(limitMonth.AddDate(0, 0, limitDay-1)) {
		return fiscalYearSpec{}, fieldProblem("validation_failed", "Fiscal year may span at most 13 months", "end_date")
	}
	year := fiscalYearSpec{name: name, fiscalDates: dates}
	switch input.Mode {
	case "monthly":
		if dates.start.Day() != 1 {
			return fiscalYearSpec{}, fieldProblem("validation_failed", "Monthly mode requires the first day of a month", "start_date")
		}
		if len(input.Periods) != 0 {
			return fiscalYearSpec{}, fieldProblem("validation_failed", "Provide periods only in custom mode", "periods")
		}
		year.periods = monthlyFiscalPeriods(dates)
	case "custom":
		year.periods, err = customFiscalPeriods(dates, input.Periods)
		if err != nil {
			return fiscalYearSpec{}, err
		}
	default:
		return fiscalYearSpec{}, fieldProblem("validation_failed", "Mode must be monthly or custom", "mode")
	}
	return year, nil
}

func parseFiscalDates(startValue, endValue, fieldPrefix string) (fiscalDates, error) {
	start, err := time.Parse(time.DateOnly, startValue)
	if err != nil || start.Year() == 0 {
		return fiscalDates{}, fieldProblem("validation_failed", "Provide a Gregorian date in YYYY-MM-DD format", fieldPrefix+"start_date")
	}
	end, err := time.Parse(time.DateOnly, endValue)
	if err != nil || end.Year() == 0 {
		return fiscalDates{}, fieldProblem("validation_failed", "Provide a Gregorian date in YYYY-MM-DD format", fieldPrefix+"end_date")
	}
	if end.Before(start) {
		return fiscalDates{}, fieldProblem("validation_failed", "End date must be on or after the start date", fieldPrefix+"end_date")
	}
	return fiscalDates{start: start, end: end}, nil
}

func monthlyFiscalPeriods(year fiscalDates) []fiscalPeriodSpec {
	periods := make([]fiscalPeriodSpec, 0, maxFiscalYearMonths)
	for start := year.start; !start.After(year.end); start = start.AddDate(0, 1, 0) {
		end := start.AddDate(0, 1, -1)
		if end.After(year.end) {
			end = year.end
		}
		periods = append(periods, fiscalPeriodSpec{name: start.Format("January 2006"), fiscalDates: fiscalDates{start: start, end: end}})
	}
	return periods
}

func customFiscalPeriods(year fiscalDates, input []NewFiscalPeriod) ([]fiscalPeriodSpec, error) {
	days := int(year.end.Sub(year.start)/(24*time.Hour)) + 1
	if len(input) == 0 || len(input) > days {
		return nil, fieldProblem("validation_failed", "Provide one or more periods of at least one day each", "periods")
	}
	periods := make([]fiscalPeriodSpec, 0, len(input))
	nextStart := year.start
	for i, period := range input {
		field := fmt.Sprintf("periods[%d].", i)
		name := strings.TrimSpace(period.Name)
		if !validFiscalName(name) {
			return nil, fieldProblem("validation_failed", "Name must contain 1 to 200 characters", field+"name")
		}
		dates, err := parseFiscalDates(period.StartDate, period.EndDate, field)
		if err != nil {
			return nil, err
		}
		if !dates.start.Equal(nextStart) {
			return nil, fieldProblem("validation_failed", "Periods must be in date order and cover the year without gaps or overlaps", field+"start_date")
		}
		if dates.end.After(year.end) {
			return nil, fieldProblem("validation_failed", "Period must end within the fiscal year", field+"end_date")
		}
		periods = append(periods, fiscalPeriodSpec{name: name, fiscalDates: dates})
		nextStart = dates.end.AddDate(0, 0, 1)
	}
	if !nextStart.Equal(year.end.AddDate(0, 0, 1)) {
		return nil, fieldProblem("validation_failed", "Last period must end on the last day of the fiscal year", "periods")
	}
	return periods, nil
}

func validFiscalName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= 200 && !strings.ContainsRune(name, 0)
}
