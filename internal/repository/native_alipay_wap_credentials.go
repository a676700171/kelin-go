package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
)

func (r NativeAlipayWAPRepository) ValidateNativeAlipayWAPConfiguration() error {
	if r.Pool.ReadDB == nil || r.Pool.CommandDB == nil || r.Pool.Timeout <= 0 ||
		!nativeAdminDirectBindingValid(r.Pool.Binding) || !database.LegacyCommandUsesMatchedRows(r.Pool.CommandDB) {
		return auth.ErrNativeAlipayWAP
	}
	return nil
}

// Read the selected live site's original merchant row on the same bound lease.
// Keys are neither imported from the reference ZIP nor retained in a global cache.
func (r NativeAlipayWAPRepository) AlipayWAPCredentials(ctx context.Context, site int64) (out auth.NativeAlipayWAPCredentials, err error) {
	if ctx == nil || site <= 0 {
		return out, auth.ErrNativeAlipayWAP
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	rows, err := conn.QueryContext(ctx, "SELECT `isclose`,`p1_MerId`,`email`,`merchantKey` FROM `chinabank_WAP_Config` WHERE `banktype`=1 AND `siteid`=?", site)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		count++
		if count != 1 {
			return auth.NativeAlipayWAPCredentials{}, auth.ErrNativeAlipayWAP
		}
		var closed int64
		var partner, email, key sql.NullString
		if err = rows.Scan(&closed, &partner, &email, &key); err != nil {
			return auth.NativeAlipayWAPCredentials{}, err
		}
		if closed == 0 {
			return auth.NativeAlipayWAPCredentials{}, auth.ErrNativeAlipayWAPClosed
		}
		out = auth.NativeAlipayWAPCredentials{Partner: strings.TrimSpace(partner.String), SellerEmail: strings.TrimSpace(email.String), Key: key.String}
		if out.Partner == "" || out.SellerEmail == "" || out.Key == "" {
			return auth.NativeAlipayWAPCredentials{}, auth.ErrNativeAlipayWAP
		}
	}
	if err = rows.Err(); err != nil {
		return auth.NativeAlipayWAPCredentials{}, err
	}
	if count != 1 {
		return auth.NativeAlipayWAPCredentials{}, auth.ErrNativeAlipayWAP
	}
	return out, rows.Close()
}
