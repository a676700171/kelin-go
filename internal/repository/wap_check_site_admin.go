package repository

import (
	"context"
	"database/sql"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapAdminDomainQuery = "SELECT " + auth.WAPAdminDomainColumns + " FROM DomainName WHERE ID=? LIMIT 1"

func (r Users) GetWAPAdminDomain(ctx context.Context, id int64) (*auth.WAPAdminDomainModel, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var cells [22]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	err := r.DB.QueryRowContext(ctx, wapAdminDomainQuery, id).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var values [22]legacy.Text
	for i, cell := range cells {
		values[i] = legacy.TextFromString(cell.String)
	}
	return auth.MapWAPAdminDomain(values)
}
