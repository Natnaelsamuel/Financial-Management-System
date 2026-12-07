package accounting

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting/accountingsql"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
)

func (s *Service) exportChart(ctx context.Context, identity auth.Identity) ([]byte, error) {
	var rows []accountingsql.ExportAccountsRow
	err := s.db.WithTx(ctx, identity.TxOptions(), func(tx pgx.Tx) error {
		var err error
		rows, err = accountingsql.New(tx).ExportAccounts(ctx, identity.CompanyID)
		return err
	})
	if err != nil {
		return nil, err
	}

	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	if err := writer.Write(csvColumns); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := writer.Write([]string{
			row.Code, row.Name, row.Type, csvValue(row.Subtype), csvValue(row.ParentCode), strconv.FormatBool(row.IsPostable),
		}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return output.Bytes(), writer.Error()
}

func csvValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
