package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var (
	ErrNativeAdminDirectAccounts           = errors.New("native admin account storage unavailable")
	ErrNativeAdminDirectAccountInvalid     = errors.New("invalid native admin account storage input")
	ErrNativeAdminDirectAccountConflict    = errors.New("native admin account changed or is ambiguous")
	ErrNativeAdminDirectAccountUnconfirmed = errors.New("native admin account write unconfirmed; do not retry automatically")
)

type NativeAdminDirectAccountsRepository struct{ Pool NativeAdminDirectPool }

func nativeAdminDirectAccountFailure(stage string, cause error) error {
	if cause == nil {
		return fmt.Errorf("%w: %s", ErrNativeAdminDirectAccounts, stage)
	}
	return fmt.Errorf("%w: %s: %w", ErrNativeAdminDirectAccounts, stage, cause)
}

func nativeAdminDirectAccountCleanup(conn *sql.Conn, attempted bool, err *error) {
	if closeErr := conn.Close(); closeErr != nil {
		*err = nativeAdminDirectAccountCleanupError(attempted, *err, closeErr)
	}
}

func nativeAdminDirectAccountCleanupError(attempted bool, err, closeErr error) error {
	if closeErr == nil {
		return err
	}
	err = errors.Join(err, closeErr)
	if attempted {
		return errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	return err
}

func nativeAdminDirectAccountProjection(columns []string) string {
	parts := make([]string, len(columns))
	for i, column := range columns {
		parts[i] = "CAST(`" + column + "` AS BINARY) AS `" + column + "`"
	}
	return strings.Join(parts, ",")
}

var nativeAdminDirectAccountColumns = strings.Split(adminColumns, ",")

func nativeAdminDirectAccountQuery(byName bool) string {
	where := "`userid`=?"
	if byName {
		where = "`username`=? AND `managerlvl`<>'02'"
	}
	return "SELECT " + nativeAdminDirectAccountProjection(nativeAdminDirectAccountColumns) + " FROM `user` WHERE " + where + " LIMIT 2"
}

func nativeAdminDirectUserReadSchema(ctx context.Context, conn *sql.Conn) ([]string, error) {
	var table, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `user`").Scan(&table, &ddl); err != nil {
		return nil, err
	}
	columns := nativeDefaultsSchemaColumns(ddl)
	if table != "user" || len(columns) == 0 {
		return nil, nativeAdminDirectAccountFailure("complete user DDL", nil)
	}
	return slices.Clone(columns), nil
}

// The decoder receives CLR display seconds; raw SQL date cells remain separate
// for the full-row SID CAS and are never rewritten to these display values.
func nativeAdminDirectDisplayDate(value string) (string, error) {
	date, err := nativeAdminDirectRawDate(value)
	if err != nil {
		return "", err
	}
	return date.Truncate(time.Second).Format("2006-01-02 15:04:05"), nil
}

func nativeAdminDirectRawDate(value string) (time.Time, error) {
	if len(value) < 19 || len(value) > 26 || len(value) == 20 || value[4] != '-' || value[7] != '-' || value[10] != ' ' || value[13] != ':' || value[16] != ':' {
		return time.Time{}, legacy.ErrCLRFormat
	}
	for i, b := range []byte(value) {
		if i == 4 || i == 7 || i == 10 || i == 13 || i == 16 {
			continue
		}
		if i == 19 && len(value) > 19 {
			if b != '.' {
				return time.Time{}, legacy.ErrCLRFormat
			}
			continue
		}
		if b < '0' || b > '9' {
			return time.Time{}, legacy.ErrCLRFormat
		}
	}
	layout := "2006-01-02 15:04:05"
	if len(value) > 19 {
		layout += ".999999"
	}
	date, err := time.ParseInLocation(layout, value, legacy.Shanghai())
	if err != nil || date.Year() < 1 || date.Year() > 9999 {
		return time.Time{}, legacy.ErrCLRFormat
	}
	return date, nil
}

func nativeAdminDirectDecodeAccount(cells [65]sql.NullString) (*auth.Account, error) {
	for i, cell := range cells {
		if cell.Valid && !utf8.ValidString(cell.String) {
			return nil, &AdminAccountColumnError{Column: nativeAdminDirectAccountColumns[i], Cause: legacy.ErrCLRFormat}
		}
	}
	for _, i := range []int{20, 22, 52, 58} {
		if cells[i].Valid && cells[i].String != "" {
			value, err := nativeAdminDirectDisplayDate(cells[i].String)
			if err != nil {
				return nil, &AdminAccountColumnError{Column: nativeAdminDirectAccountColumns[i], Cause: err}
			}
			cells[i].String = value
		}
	}
	model, err := decodeAdminAccount(cells)
	if err != nil {
		return nil, err
	}
	if model.UserID <= 0 || model.SiteID <= 0 {
		return nil, ErrNativeAdminDirectAccountConflict
	}
	return &auth.Account{UserID: model.UserID, SiteID: model.SiteID, Username: model.Username,
		Password: model.Password, ManagerLevel: model.ManagerLevel, LockUser: model.LockUser,
		MailServerUserName: model.MailServerUserName, SIDTimeOut: model.SIDTimeOut, Profile: model}, nil
}

func (r NativeAdminDirectAccountsRepository) FindAdminByName(ctx context.Context, username string) (*auth.Account, error) {
	if !utf8.ValidString(username) {
		return nil, ErrNativeAdminDirectAccountInvalid
	}
	return r.find(ctx, true, username)
}

func (r NativeAdminDirectAccountsRepository) FindAdminByID(ctx context.Context, userID int64) (*auth.Account, error) {
	if userID <= 0 {
		return nil, ErrNativeAdminDirectAccountInvalid
	}
	return r.find(ctx, false, userID)
}

func (r NativeAdminDirectAccountsRepository) find(ctx context.Context, byName bool, argument any) (account *auth.Account, err error) {
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer func() {
		nativeAdminDirectAccountCleanup(conn, false, &err)
		if err != nil {
			account = nil
		}
	}()
	if _, err := nativeAdminDirectUserReadSchema(ctx, conn); err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, nativeAdminDirectAccountQuery(byName), argument)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminDirectAccountColumns) {
		return nil, nativeAdminDirectAccountFailure("65-column account projection", err)
	}
	for rows.Next() {
		if account != nil {
			return nil, ErrNativeAdminDirectAccountConflict
		}
		var cells [65]sql.NullString
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		account, err = nativeAdminDirectDecodeAccount(cells)
		if err != nil {
			return nil, err
		}
		if byName && account.ManagerLevel == "02" || !byName && account.UserID != argument.(int64) {
			return nil, ErrNativeAdminDirectAccountConflict
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return account, nil
}

func (r NativeAdminDirectAccountsRepository) SetUserSID(ctx context.Context, siteID, userID int64, sid string) (err error) {
	if siteID <= 0 || userID <= 0 || !nativeMemberLoginDigest(legacy.TextFromString(sid)) {
		return ErrNativeAdminDirectAccountInvalid
	}
	conn, ctx, cancel, err := r.Pool.OpenCommand(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	attempted := false
	defer func() { nativeAdminDirectAccountCleanup(conn, attempted, &err) }()
	attempted, err = r.setSIDOnLease(ctx, conn, siteID, userID, sid)
	return err
}

func (r NativeAdminDirectAccountsRepository) setSIDOnLease(ctx context.Context, conn *sql.Conn, siteID, userID int64, sid string) (bool, error) {
	if ctx == nil || conn == nil || siteID <= 0 || userID <= 0 || !nativeMemberLoginDigest(legacy.TextFromString(sid)) {
		return false, ErrNativeAdminDirectAccountInvalid
	}
	var columns []string
	if err := guardWAPUserPersonalWithDDL(ctx, conn, 4096, func(ddl string) bool {
		columns = nativeDefaultsSchemaColumns(ddl)
		return len(columns) > 0
	}); err != nil {
		return false, err
	}
	if err := guardNativeDefaultsForeignKeys(ctx, conn); err != nil {
		return false, err
	}
	old, err := nativeAdminDirectReadUserSnapshot(ctx, conn, columns, siteID, userID)
	if err != nil {
		return false, err
	}
	account, err := nativeAdminDirectAccountFromSnapshot(columns, old)
	if err != nil {
		return false, err
	}
	if account.LockUser == 1 || account.ManagerLevel == "" || account.ManagerLevel == "02" {
		return false, ErrNativeAdminDirectAccountConflict
	}
	sidIndex := slices.Index(columns, "SidTimeOut")
	if sidIndex < 0 {
		return false, ErrNativeAdminDirectAccounts
	}
	if old[sidIndex] == (sql.NullString{String: sid, Valid: true}) {
		return false, nil
	}
	query, args, packet, err := nativeAdminDirectSIDUpdate(columns, old, sid)
	if err != nil {
		return false, err
	}
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil {
		return false, err
	}
	if err := guardWAPUserPersonalWithDDL(ctx, conn, packet, func(ddl string) bool {
		return slices.Equal(nativeDefaultsSchemaColumns(ddl), columns)
	}); err != nil {
		return false, err
	}
	if err := guardNativeDefaultsForeignKeys(ctx, conn); err != nil {
		return false, err
	}
	write, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	if write == nil {
		return true, ErrNativeAdminDirectAccountUnconfirmed
	}
	count, err := write.RowsAffected()
	if err != nil {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	if count == 0 {
		return true, ErrNativeAdminDirectAccountConflict
	}
	if count != 1 {
		return true, ErrNativeAdminDirectAccountUnconfirmed
	}
	fresh, err := nativeAdminDirectReadUserSnapshot(ctx, conn, columns, siteID, userID)
	if err != nil {
		return true, errors.Join(ErrNativeAdminDirectAccountUnconfirmed, err)
	}
	expected := slices.Clone(old)
	expected[sidIndex] = sql.NullString{String: sid, Valid: true}
	if !slices.Equal(fresh, expected) {
		return true, ErrNativeAdminDirectAccountUnconfirmed
	}
	return true, nil
}

func (r NativeAdminDirectAccountsRepository) RecordAdminLogin(ctx context.Context, siteID, userID int64, username, ip string) (err error) {
	if siteID <= 0 || userID <= 0 || !nativeAdminDirectLogText(username) || !nativeAdminDirectLogText(ip) {
		return ErrNativeAdminDirectAccountInvalid
	}
	conn, ctx, cancel, err := r.Pool.OpenCommand(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	attempted := false
	defer func() { nativeAdminDirectAccountCleanup(conn, attempted, &err) }()
	attempted, err = r.recordLoginOnLease(ctx, conn, siteID, userID, username, ip)
	return err
}

const nativeAdminDirectMenuColumns = "id,siteid,name,menu,touserid,style,rank,addtime,HangBiaoShi"

func (r NativeAdminDirectAccountsRepository) LoadNativeAdminMenu(ctx context.Context, siteID, userID int64) (menu *auth.NativeAdminMenu, err error) {
	if siteID <= 0 || userID <= 0 {
		return nil, ErrNativeAdminDirectAccountInvalid
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer func() {
		nativeAdminDirectAccountCleanup(conn, false, &err)
		if err != nil {
			menu = nil
		}
	}()
	var table, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `BackGround_menu`").Scan(&table, &ddl); err != nil {
		return nil, err
	}
	if table != "BackGround_menu" || !nativeAdminDirectMenuDDLProven(ddl) {
		return nil, nativeAdminDirectAccountFailure("complete assigned menu DDL", nil)
	}
	return nativeAdminDirectReadMenu(ctx, conn, siteID, userID)
}
