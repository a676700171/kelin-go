package repository

import (
	"context"
	"database/sql"
	"errors"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

func (r NativeRegistrationDirectStore) ReadNativeRegistrationPolicy(ctx context.Context, siteID int64) (out auth.NativeRegistrationPolicy, err error) {
	if siteID <= 0 {
		return out, auth.ErrNativeRegistrationPending
	}
	conn, bounded, cancel, err := r.nativeRegistrationConnection(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	defer conn.Close()
	var filter sql.NullString
	if err := conn.QueryRowContext(bounded, "SELECT `length`,`filter`,`isclose` FROM `domainname` WHERE `ID`=1 LIMIT 1").Scan(&out.MinimumLength, &filter, &out.CaptchaMode); err != nil {
		return out, err
	}
	out.Filter = filter.String
	var order, remark sql.NullString
	// No SMS row means public manual mode zero, not the old facade's mode one.
	err = conn.QueryRowContext(bounded, "SELECT `isClose`,`myorder`,`myorderid`,`remark` FROM `wap_sms_reg` WHERE `siteid`=? ORDER BY `id` LIMIT 1", siteID).Scan(&out.Mode, &order, &out.OrderID, &remark)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Order, out.Remark = order.String, remark.String
	return out, nil
}

func (r NativeRegistrationDirectStore) RegistrationCodeUserID(ctx context.Context, code string) (int64, error) {
	value := legacy.TextFromString(code).Trim()
	if len(value) == 0 {
		return -1, nil
	}
	conn, bounded, cancel, err := r.nativeRegistrationConnection(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	defer conn.Close()
	bundle, err := registrationNameResource()
	if err != nil {
		return 0, err
	}
	rows, err := conn.QueryContext(bounded, "SELECT `regcode`,`userid` FROM `user_regcode`")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	result, found := int64(-1), false
	for rows.Next() {
		var stored, user sql.NullString
		if err := rows.Scan(&stored, &user); err != nil {
			return 0, err
		}
		if stored.Valid && !utf8.ValidString(stored.String) {
			return 0, ErrRegistrationNameComparisonPending
		}
		truth, err := bundle.Equal(sql80resources.SQLText{Null: !stored.Valid, Units: legacy.TextFromString(stored.String)}, sql80resources.SQLText{Units: value})
		if err != nil {
			return 0, err
		}
		if truth != sql80resources.SQLTrue {
			continue
		}
		// Original TOP1 has no order. Do not invent which of two matching
		// codes grants admission; ambiguity remains an explicit qualification
		// failure, not a used/missing-code result or a creation success.
		if found {
			return 0, registrationWritePending("unordered duplicate invitation lookup")
		}
		found = true
		if user.Valid && user.String != "" {
			result, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(user.String))
			if err != nil {
				return 0, err
			}
		}
	}
	return result, errors.Join(rows.Err(), rows.Close())
}
func (r NativeRegistrationDirectStore) UserActionSeconds(ctx context.Context, siteID, userID int64, ip string) (int64, error) {
	return r.Users.UserActionSeconds(ctx, siteID, userID, ip)
}
func (r NativeRegistrationDirectStore) RegistrationNameExists(ctx context.Context, name string) (bool, error) {
	return r.Users.RegistrationNameExists(ctx, name)
}
func (r NativeRegistrationDirectStore) RegistrationNicknameExists(ctx context.Context, siteID int64, name string) (bool, error) {
	return r.Users.RegistrationNicknameExists(ctx, siteID, name)
}

func (r NativeRegistrationDirectStore) RegistrationEmailExists(ctx context.Context, siteID int64, email string) (bool, error) {
	conn, bounded, cancel, err := r.nativeRegistrationConnection(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	defer conn.Close()
	return nativeRegistrationCompareRows(bounded, conn, "SELECT `email` FROM `user` WHERE `siteid`=?", email, siteID)
}

func nativeRegistrationCompareRows(ctx context.Context, conn *sql.Conn, query, value string, args ...any) (bool, error) {
	if !utf8.ValidString(value) {
		return false, ErrRegistrationNameComparisonPending
	}
	bundle, err := registrationNameResource()
	if err != nil {
		return false, err
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	parameter := sql80resources.SQLText{Units: legacy.TextFromString(value)}
	found := false
	for rows.Next() {
		var cell sql.NullString
		if err := rows.Scan(&cell); err != nil {
			return false, err
		}
		if cell.Valid && !utf8.ValidString(cell.String) {
			return false, ErrRegistrationNameComparisonPending
		}
		truth, err := bundle.Equal(sql80resources.SQLText{Null: !cell.Valid, Units: legacy.TextFromString(cell.String)}, parameter)
		if err != nil {
			return false, err
		}
		found = found || truth == sql80resources.SQLTrue
	}
	return found, errors.Join(rows.Err(), rows.Close())
}

func (r NativeRegistrationDirectStore) RegistrationDailyIPCount(ctx context.Context, ip string) (int64, error) {
	conn, bounded, cancel, err := r.nativeRegistrationConnection(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	defer conn.Close()
	// Preserve literal siteid1000 and managerlvl02. Compare every original
	// candidate with the admitted SQL80 CI_AS table, not a MySQL approximation.
	value, err := registrationQuotedText(ip, 0)
	if err != nil {
		return 0, err
	}
	bundle, err := registrationNameResource()
	if err != nil {
		return 0, err
	}
	rows, err := conn.QueryContext(bounded, "SELECT `managerlvl`,`LastLoginIP` FROM `user` WHERE `siteid`=1000 AND DATE(`RegTime`)=CURRENT_DATE()")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var count int64
	for rows.Next() {
		var level, stored sql.NullString
		if err := rows.Scan(&level, &stored); err != nil {
			return 0, err
		}
		if !level.Valid {
			continue
		}
		// SQL2008 compares managerlvl to the unquoted numeric literal 02.
		// An invalid stored numeric value fails, rather than being hidden by
		// a MySQL string prefilter. NULL does not satisfy that predicate.
		manager, err := registrationIntegerAssignment(level.String, 32)
		if err != nil {
			return 0, err
		}
		if manager != 2 {
			continue
		}
		if stored.Valid && !utf8.ValidString(stored.String) {
			return 0, ErrRegistrationNameComparisonPending
		}
		truth, err := bundle.Equal(sql80resources.SQLText{Null: !stored.Valid, Units: legacy.TextFromString(stored.String)}, sql80resources.SQLText{Units: legacy.TextFromString(value)})
		if err != nil {
			return 0, err
		}
		if truth == sql80resources.SQLTrue {
			count++
		}
	}
	return count, errors.Join(rows.Err(), rows.Close())
}

type NativeRegistrationActivation struct {
	Matched, Activated bool
	UserID             int64
	Nickname           string
	Mutation           NativeRegistrationMutation
}

func (r NativeRegistrationDirectStore) CheckNativeRegistrationActivationCapabilities(ctx context.Context) error {
	conn, bounded, cancel, err := r.nativeRegistrationConnection(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	defer conn.Close()
	return guardRegistrationUpdateSession(bounded, conn, "user")
}

func (r NativeRegistrationDirectStore) ActivateNativeRegistration(ctx context.Context, siteID, userID int64, code legacy.Text) (out NativeRegistrationActivation, err error) {
	if siteID <= 0 || userID < 0 {
		return out, auth.ErrNativeRegistrationPending
	}
	conn, bounded, cancel, err := r.nativeRegistrationConnection(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	defer conn.Close()
	if err := guardRegistrationUpdateSession(bounded, conn, "user"); err != nil {
		return out, err
	}
	tx, err := conn.BeginTx(context.WithoutCancel(bounded), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return out, err
	}
	committing := false
	defer func() {
		if !committing {
			rollbackErr := tx.Rollback()
			if !errors.Is(rollbackErr, sql.ErrTxDone) {
				err = errors.Join(err, rollbackErr)
			}
		}
	}()
	rows, err := tx.QueryContext(bounded, "SELECT `userid`,`siteid`,`nickname`,`password`,`LockUser` FROM `user` WHERE `siteid`=? AND `userid`=? FOR UPDATE", siteID, userID)
	if err != nil {
		return out, err
	}
	var id, site, lock int64
	var nickname, password sql.NullString
	if !rows.Next() {
		err = errors.Join(rows.Err(), rows.Close())
		return out, err
	}
	if err := rows.Scan(&id, &site, &nickname, &password, &lock); err != nil {
		_ = rows.Close()
		return out, err
	}
	if rows.Next() {
		_ = rows.Close()
		return out, auth.ErrNativeRegistrationPending
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return out, err
	}
	if id != userID || site != siteID || lock != 1 || !password.Valid || !utf8.ValidString(password.String) || !utf8.ValidString(nickname.String) {
		return out, nil
	}
	want := legacy.EncodeKLText(legacy.TextFromString(password.String))
	if code.String() != want.String() {
		return out, nil
	}
	out.Matched, out.UserID, out.Nickname = true, id, nickname.String
	out.Mutation.Attempted, out.Mutation.Unknown = true, true
	result, err := tx.ExecContext(bounded, "UPDATE `user` SET `LockUser`=0 WHERE `userid`=? AND `siteid`=?", userID, siteID)
	if err != nil {
		return out, err
	}
	if result == nil {
		return out, auth.ErrNativeRegistrationPending
	}
	out.Mutation.Affected, err = result.RowsAffected()
	if err != nil || out.Mutation.Affected != 1 {
		return out, errors.Join(auth.ErrNativeRegistrationPending, err)
	}
	committing = true
	if err := tx.Commit(); err != nil {
		return out, err
	}
	out.Mutation.Confirmed, out.Mutation.Unknown = true, false
	var observedID, observedSite, observedLock int64
	if err := nativeBankOneRow(bounded, conn, "SELECT `userid`,`siteid`,`LockUser` FROM `user` WHERE `userid`=? AND `siteid`=?", []string{"userid", "siteid", "LockUser"}, []any{&observedID, &observedSite, &observedLock}, userID, siteID); err != nil {
		return out, err
	}
	if observedID != userID || observedSite != siteID || observedLock != 0 {
		return out, auth.ErrNativeRegistrationPending
	}
	out.Activated = true
	return out, nil
}

var _ auth.NativeRegistrationChecks = NativeRegistrationDirectStore{}
