package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var ErrNativeAdminForumWebFeatureDomain = errors.New("original WEB global license domain read is unavailable")

// Latest WapTool.GetDomain reads global domainname.ID1, not a request host,
// site profile or native issuer-normalized domain.
type NativeAdminForumWebFeatureDomainRepository struct{ Pool NativeAdminDirectPool }

const nativeAdminForumWebFeatureDomainSQL = "SELECT `domain` AS `domain` FROM `domainname` WHERE `ID`=1 LIMIT 1"

func (r NativeAdminForumWebFeatureDomainRepository) guard(ctx context.Context, conn *sql.Conn) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil {
		return err
	}
	return nativeAdminUserAddReadSchema(ctx, conn, "domainname", nativeAdminDomainDDLProven)
}

func (r NativeAdminForumWebFeatureDomainRepository) NativeAdminForumWebFeatureDomain(ctx context.Context) (out legacy.Text, err error) {
	conn, bounded, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), bounded.Err())
		if err != nil {
			out = nil
		}
	}()
	if err := r.guard(bounded, conn); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(bounded, nativeAdminForumWebFeatureDomainSQL)
	if err != nil {
		return nil, err
	}
	var raw sql.NullString
	readErr := func() error {
		columns, err := rows.Columns()
		if err != nil {
			return err
		}
		if !slices.Equal(columns, []string{"domain"}) {
			return ErrNativeAdminForumWebFeatureDomain
		}
		if rows.Next() {
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			if rows.Next() {
				return ErrNativeAdminForumWebFeatureDomain
			}
		}
		return rows.Err()
	}()
	if err := errors.Join(readErr, rows.Close()); err != nil {
		return nil, err
	}
	if raw.Valid && !utf8.ValidString(raw.String) {
		return nil, ErrNativeAdminForumWebFeatureDomain
	}
	if err := r.guard(bounded, conn); err != nil {
		return nil, err
	}
	return legacy.TextFromString(raw.String), nil
}
