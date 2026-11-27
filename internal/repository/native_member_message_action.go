package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeMessageAddNumber(cell sql.NullString, delta int64) (sql.NullString, error) {
	if !cell.Valid {
		return cell, nil
	}
	value, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(cell.String))
	if e != nil {
		return sql.NullString{}, e
	}
	if delta > 0 && value > math.MaxInt64-delta || delta < 0 && value < math.MinInt64-delta {
		return sql.NullString{}, auth.ErrNativeMemberMessage
	}
	return sql.NullString{String: strconv.FormatInt(value+delta, 10), Valid: true}, nil
}
func (r NativeMemberMessageRepository) verifiedMessageUpdate(ctx context.Context, stage, tableName, selectSQL, updateSQL string, selectArgs, writeArgs []any, columns []string, change func([]sql.NullString) error) (out auth.NativeMemberMessageReceipt, err error) {
	out.Stage = stage
	conn, ctx, close, err := r.open(ctx, true, tableName)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	before, e := nativeCommonRead(ctx, conn, selectSQL, selectArgs...)
	if e != nil {
		return out, e
	}
	expected := make([][]sql.NullString, len(before))
	for i, row := range before {
		if !slices.Equal(row.columns, columns) || len(row.values) != len(columns) {
			return out, auth.ErrNativeMemberMessage
		}
		expected[i] = slices.Clone(row.values)
		if e := change(expected[i]); e != nil {
			return out, e
		}
	}
	out.Attempted = true
	result, e := conn.ExecContext(ctx, updateSQL, writeArgs...)
	if e != nil {
		return out, e
	}
	out.Rows, e = result.RowsAffected()
	if e != nil {
		return out, e
	}
	if out.Rows != int64(len(before)) {
		return out, auth.ErrNativeMemberMessage
	}
	after, e := nativeCommonRead(ctx, conn, selectSQL, selectArgs...)
	if e != nil || len(after) != len(before) {
		return out, errors.Join(auth.ErrNativeMemberMessage, e)
	}
	for i, row := range after {
		if !slices.Equal(row.columns, columns) || !slices.Equal(row.values, expected[i]) {
			return out, auth.ErrNativeMemberMessage
		}
	}
	out.Confirmed, out.ReadbackConfirmed = true, true
	return out, nil
}
func (r NativeMemberMessageRepository) ProgressMessageAction7(ctx context.Context, scope auth.NativeMemberMessageScope) (auth.NativeMemberMessageReceipt, error) {
	if !nativeMessageScopeValid(scope) {
		return auth.NativeMemberMessageReceipt{}, auth.ErrNativeMemberMessage
	}
	table, e := r.table("wap_action")
	if e != nil {
		return auth.NativeMemberMessageReceipt{}, e
	}
	where := " WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=7"
	args := []any{scope.SiteID, scope.UserID}
	selectSQL := "SELECT `id`,`siteid`,`userid`,`num`,`numFinish`,`state` FROM " + table + where + " ORDER BY `id`"
	// MySQL assignments are left-to-right. State must see the old numFinish.
	updateSQL := "UPDATE " + table + " SET `state`=(CASE WHEN (`numFinish`+1)>=`num` THEN 1 ELSE 0 END),`numFinish`=CAST(`numFinish` AS DECIMAL(38,0))+1" + where
	return r.verifiedMessageUpdate(ctx, "message-action7-progress", "wap_action", selectSQL, updateSQL, args, args, []string{"id", "siteid", "userid", "num", "numFinish", "state"}, func(row []sql.NullString) error {
		count, e := nativeMessageAddNumber(row[4], 1)
		if e != nil {
			return e
		}
		state := "0"
		if row[3].Valid && count.Valid {
			limit, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(row[3].String))
			if e != nil {
				return e
			}
			value, e := strconv.ParseInt(count.String, 10, 64)
			if e != nil {
				return e
			}
			if value >= limit {
				state = "1"
			}
		}
		row[4] = count
		row[5] = sql.NullString{String: state, Valid: true}
		return nil
	})
}
func (r NativeMemberMessageRepository) CountMessageCompletedActions(ctx context.Context, scope auth.NativeMemberMessageScope) (int64, error) {
	if !nativeMessageScopeValid(scope) {
		return 0, auth.ErrNativeMemberMessage
	}
	table, e := r.table("wap_action")
	if e != nil {
		return 0, e
	}
	n, e := r.scalar(ctx, []string{"wap_action"}, "SELECT COUNT(*) FROM "+table+" WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `state`=1", scope.SiteID, scope.UserID)
	if e != nil {
		return 0, e
	}
	if n > math.MaxInt32 {
		return 0, auth.ErrNativeMemberMessage
	}
	return n, nil
}
func (r NativeMemberMessageRepository) RewardMessageAction(ctx context.Context, scope auth.NativeMemberMessageScope, money, experience int64) (auth.NativeMemberMessageReceipt, error) {
	if !nativeMessageScopeValid(scope) {
		return auth.NativeMemberMessageReceipt{}, auth.ErrNativeMemberMessage
	}
	table, e := r.table("user")
	if e != nil {
		return auth.NativeMemberMessageReceipt{}, e
	}
	args := []any{scope.SiteID, scope.UserID}
	selectSQL := "SELECT `userid`,`siteid`,`money`,`expR`,`actionstate` AS `actionstate` FROM " + table + " WHERE `siteid`=? AND `userid`=? ORDER BY `userid`"
	updateSQL := "UPDATE " + table + " SET `money`=CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`actionstate`=1 WHERE `siteid`=? AND `userid`=?"
	return r.verifiedMessageUpdate(ctx, "message-action7-reward", "user", selectSQL, updateSQL, args, []any{money, experience, scope.SiteID, scope.UserID}, []string{"userid", "siteid", "money", "expR", "actionstate"}, func(row []sql.NullString) error {
		var e error
		row[2], e = nativeMessageAddNumber(row[2], money)
		if e != nil {
			return e
		}
		row[3], e = nativeMessageAddNumber(row[3], experience)
		if e != nil {
			return e
		}
		row[4] = sql.NullString{String: "1", Valid: true}
		return nil
	})
}
func (r NativeMemberMessageRepository) MessageActionBankLog(ctx context.Context, scope auth.NativeMemberMessageScope, amount int64, amountText, nickname, ip, remark string) (out auth.NativeMemberMessageReceipt, err error) {
	out.Stage = "message-action7-banklog"
	parsed, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(amountText))
	if e != nil || parsed != amount || !nativeMessageScopeValid(scope) {
		return out, auth.ErrNativeMemberMessage
	}
	conn, ctx, close, err := r.open(ctx, true, "user", "wap_banklog")
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	users, _ := r.table("user")
	table, _ := r.table("wap_banklog")
	var balance sql.NullString
	if e := conn.QueryRowContext(ctx, "SELECT `money` FROM "+users+" WHERE `siteid`=? AND `userid`=?", scope.SiteID, scope.UserID).Scan(&balance); e != nil {
		return out, e
	}
	clockQuery := "SELECT DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d %H:%i:%s.%f')"
	var earliest string
	if e := conn.QueryRowContext(ctx, clockQuery).Scan(&earliest); e != nil {
		return out, e
	}
	note := legacy.TextFromString(remark)
	note = note[:min(len(note), 200)]
	action := "\u5b8c\u6210\u4efb\u52a1"
	if !replyAddWellFormed(note) || !replyAddWellFormed(legacy.TextFromString(nickname)) || len(legacy.TextFromString(nickname)) > 50 || len(legacy.TextFromString(ip)) > 30 {
		return out, auth.ErrNativeMemberMessage
	}
	if e := guardWAPVisitInsertIdentity(ctx, conn); e != nil {
		return out, e
	}
	query := "INSERT INTO " + table + " (`siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,`addtime`,`HangBiaoShi`) SELECT ?,?,?,?,`money`,?,?,?,?," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",NULL FROM " + users + " WHERE `siteid`=? AND `userid`=?"
	args := []any{scope.SiteID, scope.UserID, action, amountText, scope.UserID, nickname, note.String(), ip, scope.SiteID, scope.UserID}
	out.Attempted = true
	result, e := conn.ExecContext(ctx, query, args...)
	if e != nil {
		return out, e
	}
	out.Rows, e = result.RowsAffected()
	if e != nil || out.Rows != 1 {
		return out, errors.Join(auth.ErrNativeMemberMessage, e)
	}
	out.Identity, e = result.LastInsertId()
	if e != nil || out.Identity <= 0 {
		return out, errors.Join(auth.ErrNativeMemberMessage, e)
	}
	columns := []string{"siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "addtime", "HangBiaoShi"}
	projection := "`siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,DATE_FORMAT(`addtime`,'%Y-%m-%d %H:%i:%s.%f') AS `addtime`,`HangBiaoShi`"
	rows, e := nativeCommonRead(ctx, conn, "SELECT "+projection+" FROM "+table+" WHERE `id`=?", out.Identity)
	if e != nil || len(rows) != 1 || !slices.Equal(rows[0].columns, columns) {
		return out, errors.Join(auth.ErrNativeMemberMessage, e)
	}
	var latest string
	if e := conn.QueryRowContext(ctx, clockQuery).Scan(&latest); e != nil {
		return out, e
	}
	clock := rows[0].values[9]
	if !clock.Valid || clock.String < earliest || clock.String > latest {
		return out, auth.ErrNativeMemberMessage
	}
	var left any
	if balance.Valid {
		left = balance.String
	}
	want := []any{scope.SiteID, scope.UserID, action, amountText, left, scope.UserID, nickname, note.String(), ip, clock.String, nil}
	if !nativeMessageCellsEqual(rows[0].values, want) {
		return out, auth.ErrNativeMemberMessage
	}
	out.Confirmed, out.ReadbackConfirmed = true, true
	return out, nil
}

func (r NativeMemberMessageRepository) MessageStorageReady() bool {
	if r.Pool.ReadDB == nil || r.Pool.CommandDB == nil || r.Pool.Timeout <= 0 || !nativeAdminDirectBindingValid(r.Pool.Binding) {
		return false
	}
	for _, name := range nativeMessageTables {
		if strings.TrimSpace(r.Schema[name]) == "" {
			return false
		}
	}
	return true
}
