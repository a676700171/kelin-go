package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var (
	ErrNativePasswordRecoveryStorage     = errors.New("native password recovery storage unavailable")
	ErrNativePasswordRecoveryInput       = errors.New("native password recovery storage input invalid")
	ErrNativePasswordRecoveryUnconfirmed = errors.New("native password recovery write unconfirmed; do not retry automatically")
)

type NativePasswordRecoveryMutation struct {
	Matched, Attempted, Confirmed bool
	Affected                      int64
	Token                         string `json:"-"`
}

// This uses the qualified shared command actor, not administrator authority.
// Admission of the anonymous native request is the controller's responsibility.
type NativePasswordRecoveryRepository struct {
	Pool  NativeAdminDirectPool
	Nonce func() (int, error)
}

func NewNativePasswordRecoveryRepository(pool NativeAdminDirectPool, nonce func() (int, error)) (NativePasswordRecoveryRepository, error) {
	if pool.CommandDB == nil || pool.Timeout <= 0 || !nativeAdminDirectBindingValid(pool.Binding) || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) || nonce == nil {
		return NativePasswordRecoveryRepository{}, ErrNativePasswordRecoveryStorage
	}
	return NativePasswordRecoveryRepository{Pool: pool, Nonce: nonce}, nil
}

func nativeRecoveryText(value string) bool {
	return utf8.ValidString(value) && len(legacy.TextFromString(value)) <= 4096 && !strings.ContainsRune(value, '\x00')
}

func nativeRecoveryDigest(value string) bool {
	return nativeMemberLoginDigest(legacy.TextFromString(value))
}

func nativeRecoveryRequestScope(site int64, identityType, name, email string) (string, []any, string, []any, error) {
	if site <= 0 || !nativeRecoveryText(identityType) || !nativeRecoveryText(name) || !nativeRecoveryText(email) {
		return "", nil, "", nil, ErrNativePasswordRecoveryInput
	}
	if identityType == "0" {
		id, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(name))
		if err != nil {
			return "", nil, "", nil, ErrNativePasswordRecoveryInput
		}
		return "`siteid`=? AND `email`=? AND `userid`=?", []any{site, email, id}, "`userid`=?", []any{id}, nil
	}
	return "`siteid`=? AND `email`=? AND `username`=?", []any{site, email, name}, "`username`=?", []any{name}, nil
}

func nativeRecoveryResetScope(site int64, rank, email string) (string, []any, string, []any, error) {
	if site <= 0 || !nativeRecoveryText(rank) || len(legacy.TextFromString(rank)) != 16 || !nativeRecoveryText(email) {
		return "", nil, "", nil, ErrNativePasswordRecoveryInput
	}
	// The reference checks only rank length, not whether it is uppercase hex.
	return "`siteid`=? AND `SidTimeOut`=? AND `email`=?", []any{site, rank, email}, "`siteid`=? AND `SidTimeOut`=?", []any{site, rank}, nil
}

func (r NativePasswordRecoveryRepository) Request(ctx context.Context, site int64, identityType, name, email string) (out NativePasswordRecoveryMutation, err error) {
	match, matchArgs, scope, scopeArgs, err := nativeRecoveryRequestScope(site, identityType, name, email)
	if err != nil || r.Nonce == nil {
		return out, ErrNativePasswordRecoveryInput
	}
	return r.execute(ctx, match, matchArgs, scope, scopeArgs, "SidTimeOut", name)
}

func (r NativePasswordRecoveryRepository) Reset(ctx context.Context, site int64, rank, email, password string) (out NativePasswordRecoveryMutation, err error) {
	match, matchArgs, scope, scopeArgs, err := nativeRecoveryResetScope(site, rank, email)
	if err != nil || !nativeRecoveryDigest(password) {
		return out, ErrNativePasswordRecoveryInput
	}
	return r.execute(ctx, match, matchArgs, scope, scopeArgs, "password", password)
}

func (r NativePasswordRecoveryRepository) execute(ctx context.Context, match string, matchArgs []any, scope string, scopeArgs []any, column, value string) (out NativePasswordRecoveryMutation, err error) {
	conn, ctx, cancel, err := r.Pool.OpenCommand(ctx)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
			if out.Attempted {
				out.Confirmed = false
				err = errors.Join(ErrNativePasswordRecoveryUnconfirmed, err)
			}
		}
	}()
	return r.executeOnLease(ctx, conn, match, matchArgs, scope, scopeArgs, column, value)
}

// The read-before-write is site-local; the exact original UPDATE predicate is
// deliberately NOT strengthened with site/email/userid or a new CAS condition.
func (r NativePasswordRecoveryRepository) executeOnLease(ctx context.Context, conn *sql.Conn, match string, matchArgs []any, scope string, scopeArgs []any, column, value string) (out NativePasswordRecoveryMutation, err error) {
	if column != "SidTimeOut" && column != "password" || column == "password" && !nativeRecoveryDigest(value) || column == "SidTimeOut" && r.Nonce == nil {
		return out, ErrNativePasswordRecoveryInput
	}
	var columns []string
	if err := guardWAPUserPersonalWithDDL(ctx, conn, 65536, func(ddl string) bool {
		columns = nativeDefaultsSchemaColumns(ddl)
		return len(columns) > 0
	}); err != nil {
		return out, err
	}
	if err := guardNativeDefaultsForeignKeys(ctx, conn); err != nil {
		return out, err
	}
	var selected int64
	err = conn.QueryRowContext(ctx, "SELECT `userid` FROM `user` WHERE "+match+" LIMIT 1", matchArgs...).Scan(&selected)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil || selected <= 0 {
		return out, errors.Join(ErrNativePasswordRecoveryStorage, err)
	}
	out.Matched = true
	if column == "SidTimeOut" {
		nonce, err := r.Nonce()
		if err != nil || nonce < 5000 || nonce >= 99999 {
			return out, ErrNativePasswordRecoveryStorage
		}
		value = legacy.MD5(value + strconv.Itoa(nonce))
		out.Token = value
	}
	before, err := nativeRecoverySnapshot(ctx, conn, columns, scope, scopeArgs)
	if err != nil {
		return out, err
	}
	index := slices.IndexFunc(columns, func(name string) bool { return strings.EqualFold(name, column) })
	if index < 0 || len(before) == 0 {
		return out, ErrNativePasswordRecoveryStorage
	}
	if err := guardNativeAdminDirectBinding(ctx, conn, r.Pool.Binding); err != nil {
		return out, err
	}
	if err := guardWAPUserPersonalWithDDL(ctx, conn, 65536, func(ddl string) bool {
		return slices.Equal(nativeDefaultsSchemaColumns(ddl), columns)
	}); err != nil {
		return out, err
	}
	if err := guardNativeDefaultsForeignKeys(ctx, conn); err != nil {
		return out, err
	}
	out.Attempted = true
	write, err := conn.ExecContext(ctx, "UPDATE `user` SET `"+column+"`=? WHERE "+scope, append([]any{value}, scopeArgs...)...)
	if err != nil || write == nil {
		return out, errors.Join(ErrNativePasswordRecoveryUnconfirmed, err)
	}
	out.Affected, err = write.RowsAffected()
	if err != nil || out.Affected != int64(len(before)) {
		return out, errors.Join(ErrNativePasswordRecoveryUnconfirmed, err)
	}
	after, err := nativeRecoverySnapshot(ctx, conn, columns, scope, scopeArgs)
	if err != nil || len(after) != len(before) {
		return out, errors.Join(ErrNativePasswordRecoveryUnconfirmed, err)
	}
	for i := range before {
		expected := slices.Clone(before[i])
		expected[index] = sql.NullString{String: value, Valid: true}
		if !slices.Equal(after[i], expected) {
			return out, ErrNativePasswordRecoveryUnconfirmed
		}
	}
	if err := ctx.Err(); err != nil {
		return out, errors.Join(ErrNativePasswordRecoveryUnconfirmed, err)
	}
	out.Confirmed = true
	return out, nil
}

func nativeRecoverySnapshot(ctx context.Context, conn *sql.Conn, columns []string, scope string, args []any) (out [][]sql.NullString, err error) {
	rows, err := conn.QueryContext(ctx, "SELECT "+nativeAdminDirectAccountProjection(columns)+" FROM `user` WHERE "+scope+" ORDER BY `userid`", args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, columns) {
		return nil, ErrNativePasswordRecoveryStorage
	}
	identity := slices.IndexFunc(columns, func(name string) bool { return strings.EqualFold(name, "userid") })
	if identity < 0 {
		return nil, ErrNativePasswordRecoveryStorage
	}
	previous := int64(0)
	for rows.Next() {
		// Bounded admission before DML, not a partial UPDATE or silent row limit.
		if len(out) >= 4096 {
			return nil, ErrNativePasswordRecoveryStorage
		}
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for _, cell := range cells {
			if cell.Valid && !utf8.ValidString(cell.String) {
				return nil, ErrNativePasswordRecoveryStorage
			}
		}
		id, err := strconv.ParseInt(cells[identity].String, 10, 64)
		if err != nil || !cells[identity].Valid || id <= previous {
			return nil, ErrNativePasswordRecoveryStorage
		}
		previous = id
		out = append(out, cells)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
