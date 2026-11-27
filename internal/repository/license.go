package repository

import (
	"context"
	"database/sql"
	"errors"

	"kelin-go/internal/legacy"
)

const licenseDomainQuery = "SELECT domain FROM domainname WHERE ID=1 LIMIT 1"
const licenseDomainUpdate = "UPDATE domainname SET domain=? WHERE ID=1"

func (r Users) LicenseDomain(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var domain sql.NullString
	err := r.DB.QueryRowContext(ctx, licenseDomainQuery).Scan(&domain)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return domain.String, err
}

func (r Users) SetLicenseDomain(ctx context.Context, domain string) error {
	// Preserve the original varchar(100) CP936 binding, not a new domain parser.
	value, err := legacy.SQLVarCharCP936(legacy.TextFromString(domain))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	_, err = r.DB.ExecContext(ctx, licenseDomainUpdate, value.String())
	return err
}
