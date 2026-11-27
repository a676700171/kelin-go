package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeRegistrationRecentUser struct {
	Name         legacy.Text
	RegisteredAt time.Time
}

func (r NativeRegistrationDirectStore) ReadNativeRegistrationRecentUsers(ctx context.Context, siteID int64) ([]NativeRegistrationRecentUser, error) {
	if siteID <= 0 {
		return nil, auth.ErrNativeRegistrationPending
	}
	conn, bounded, cancel, err := r.nativeRegistrationConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer conn.Close()
	rows, err := conn.QueryContext(bounded, "SELECT `username`,CAST(`RegTime` AS CHAR) FROM `user` WHERE `siteid`=? ORDER BY `userid` DESC LIMIT 8", siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NativeRegistrationRecentUser
	for rows.Next() {
		var name, registered sql.NullString
		if err := rows.Scan(&name, &registered); err != nil {
			return nil, err
		}
		if !name.Valid || !registered.Valid || !utf8.ValidString(name.String) {
			return nil, auth.ErrNativeRegistrationPending
		}
		at, err := time.ParseInLocation("2006-01-02 15:04:05.999999", registered.String, time.FixedZone("Asia/Shanghai", 8*60*60))
		if err != nil {
			return nil, err
		}
		out = append(out, NativeRegistrationRecentUser{Name: legacy.TextFromString(name.String), RegisteredAt: at})
	}
	return out, errors.Join(rows.Err(), rows.Close())
}
