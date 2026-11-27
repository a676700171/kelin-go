package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeAlbumAddCell(cell sql.NullString, delta int64) (sql.NullString, error) {
	if !cell.Valid {
		return cell, nil
	}
	n, e := strconv.ParseInt(cell.String, 10, 64)
	if e != nil {
		return sql.NullString{}, e
	}
	if delta > 0 && n > math.MaxInt64-delta || delta < 0 && n < math.MinInt64-delta {
		return sql.NullString{}, auth.ErrNativeMemberAlbum
	}
	return sql.NullString{String: strconv.FormatInt(n+delta, 10), Valid: true}, nil
}

func (r NativeMemberAlbumRepository) verifiedAlbumCellUpdate(ctx context.Context, stage, name, read, write string, readArgs, writeArgs []any, columns []string, change func([]sql.NullString) error) (out auth.NativeAlbumReceipt, err error) {
	out.Stage = stage
	c, ctx, close, err := r.open(ctx, true, name)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	before, e := nativeCommonRead(ctx, c, read, readArgs...)
	if e != nil {
		return out, e
	}
	expected := make([][]sql.NullString, len(before))
	for i, row := range before {
		if !slices.Equal(row.columns, columns) || len(row.values) != len(columns) {
			return out, auth.ErrNativeMemberAlbum
		}
		expected[i] = slices.Clone(row.values)
		if e := change(expected[i]); e != nil {
			return out, e
		}
	}
	out.Attempted = true
	result, e := c.ExecContext(ctx, write, writeArgs...)
	if e != nil {
		return out, e
	}
	out.Committed = true
	out.Rows, e = result.RowsAffected()
	if e != nil || out.Rows != int64(len(before)) {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	after, e := nativeCommonRead(ctx, c, read, readArgs...)
	if e != nil || len(after) != len(before) {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	for i, row := range after {
		if !slices.Equal(row.columns, columns) || !slices.Equal(row.values, expected[i]) {
			return out, auth.ErrNativeMemberAlbum
		}
	}
	out.ReadBackVerified = true
	return out, nil
}

func (r NativeMemberAlbumRepository) ProgressAlbumAction8(ctx context.Context, s auth.NativeAlbumScope) (auth.NativeAlbumReceipt, error) {
	if !auth.NativeAlbumScopeValid(s) {
		return auth.NativeAlbumReceipt{}, auth.ErrNativeMemberAlbum
	}
	table, e := r.table("wap_action")
	if e != nil {
		return auth.NativeAlbumReceipt{}, e
	}
	args := []any{s.SiteID, s.ActorID}
	where := " WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=8"
	read := "SELECT `id`,`siteid`,`userid`,`num`,`numFinish`,`state` FROM " + table + where + " ORDER BY `id`"
	// Assignment order matters: SQL Server evaluates both RHS from the old
	// row; MySQL must assign state before changing numFinish.
	write := "UPDATE " + table + " SET `state`=(CASE WHEN (`numFinish`+1)>=`num` THEN 1 ELSE 0 END),`numFinish`=CAST(`numFinish` AS DECIMAL(38,0))+1" + where
	return r.verifiedAlbumCellUpdate(ctx, "album-action8-progress", "wap_action", read, write, args, args, []string{"id", "siteid", "userid", "num", "numFinish", "state"}, func(row []sql.NullString) error {
		next, e := nativeAlbumAddCell(row[4], 1)
		if e != nil {
			return e
		}
		state := "0"
		if row[3].Valid && next.Valid {
			limit, e := strconv.ParseInt(row[3].String, 10, 64)
			if e != nil {
				return e
			}
			n, e := strconv.ParseInt(next.String, 10, 64)
			if e != nil {
				return e
			}
			if n >= limit {
				state = "1"
			}
		}
		row[4], row[5] = next, sql.NullString{String: state, Valid: true}
		return nil
	})
}

func (r NativeMemberAlbumRepository) CountAlbumCompletedActions(ctx context.Context, s auth.NativeAlbumScope) (count int64, err error) {
	if !auth.NativeAlbumScopeValid(s) {
		return 0, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "wap_action")
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("wap_action")
	if e := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `state`=1", s.SiteID, s.ActorID).Scan(&count); e != nil {
		return 0, e
	}
	if count < 0 || count > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return count, nil
}

func (r NativeMemberAlbumRepository) RewardAlbumAction(ctx context.Context, s auth.NativeAlbumScope, money, experience int64) (auth.NativeAlbumReceipt, error) {
	if !auth.NativeAlbumScopeValid(s) {
		return auth.NativeAlbumReceipt{}, auth.ErrNativeMemberAlbum
	}
	table, e := r.table("user")
	if e != nil {
		return auth.NativeAlbumReceipt{}, e
	}
	args := []any{s.SiteID, s.ActorID}
	read := "SELECT `userid`,`siteid`,`money`,`expR`,`actionstate` AS `actionstate` FROM " + table + " WHERE `siteid`=? AND `userid`=? ORDER BY `userid`"
	write := "UPDATE " + table + " SET `money`=CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`actionstate`=1 WHERE `siteid`=? AND `userid`=?"
	return r.verifiedAlbumCellUpdate(ctx, "album-action8-reward", "user", read, write, args, []any{money, experience, s.SiteID, s.ActorID}, []string{"userid", "siteid", "money", "expR", "actionstate"}, func(row []sql.NullString) error {
		var e error
		row[2], e = nativeAlbumAddCell(row[2], money)
		if e != nil {
			return e
		}
		row[3], e = nativeAlbumAddCell(row[3], experience)
		if e != nil {
			return e
		}
		row[4] = sql.NullString{String: "1", Valid: true}
		return nil
	})
}

func (r NativeMemberAlbumRepository) AlbumActionBankLog(ctx context.Context, s auth.NativeAlbumScope, amount int64, amountText, nickname, ip string, remark legacy.Text) (out auth.NativeAlbumReceipt, err error) {
	parsed, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(amountText))
	if e != nil || parsed != amount || !auth.NativeAlbumScopeValid(s) {
		return out, auth.ErrNativeMemberAlbum
	}
	return r.albumBankLog(ctx, s, "album-action8-banklog", "\u5b8c\u6210\u4efb\u52a1", amountText, nickname, ip, remark)
}

func (r NativeMemberAlbumRepository) albumBankLog(ctx context.Context, s auth.NativeAlbumScope, stage, action, amountText, nickname, ip string, remark legacy.Text) (out auth.NativeAlbumReceipt, err error) {
	out.Stage = stage
	if !auth.NativeAlbumScopeValid(s) || len(legacy.TextFromString(amountText)) > 20 || !replyAddWellFormed(legacy.TextFromString(amountText)) {
		return out, auth.ErrNativeMemberAlbum
	}
	note := slices.Clone(remark[:min(len(remark), 200)])
	if !replyAddWellFormed(note) || len(legacy.TextFromString(nickname)) > 50 || !replyAddWellFormed(legacy.TextFromString(nickname)) || len(legacy.TextFromString(ip)) > 30 {
		return out, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, true, "user", "wap_banklog")
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, close()) }()
	users, _ := r.table("user")
	table, _ := r.table("wap_banklog")
	var balance sql.NullString
	if e := c.QueryRowContext(ctx, "SELECT `money` FROM "+users+" WHERE `siteid`=? AND `userid`=?", s.SiteID, s.ActorID).Scan(&balance); e != nil {
		return out, e
	}
	clock := "SELECT DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d %H:%i:%s.%f')"
	var earliest string
	if e := c.QueryRowContext(ctx, clock).Scan(&earliest); e != nil {
		return out, e
	}
	if e := guardWAPVisitInsertIdentity(ctx, c); e != nil {
		return out, e
	}
	query := "INSERT INTO " + table + " (`siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,`addtime`,`HangBiaoShi`) SELECT ?,?,?,?,`money`,?,?,?,?," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",NULL FROM " + users + " WHERE `siteid`=? AND `userid`=?"
	args := []any{s.SiteID, s.ActorID, action, amountText, s.ActorID, nickname, note.String(), ip, s.SiteID, s.ActorID}
	out.Attempted = true
	result, e := c.ExecContext(ctx, query, args...)
	if e != nil {
		return out, e
	}
	out.Committed = true
	out.Rows, e = result.RowsAffected()
	if e != nil || out.Rows != 1 {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	out.ID, e = result.LastInsertId()
	if e != nil || out.ID <= 0 {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	fields := []string{"siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "addtime", "HangBiaoShi"}
	projection := "`siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,DATE_FORMAT(`addtime`,'%Y-%m-%d %H:%i:%s.%f') AS `addtime`,`HangBiaoShi`"
	rows, e := nativeCommonRead(ctx, c, "SELECT "+projection+" FROM "+table+" WHERE `id`=?", out.ID)
	if e != nil || len(rows) != 1 || !slices.Equal(rows[0].columns, fields) || len(rows[0].values) != len(fields) {
		return out, errors.Join(auth.ErrNativeMemberAlbum, e)
	}
	var latest string
	if e := c.QueryRowContext(ctx, clock).Scan(&latest); e != nil {
		return out, e
	}
	date := rows[0].values[9]
	if !date.Valid || date.String < earliest || date.String > latest {
		return out, auth.ErrNativeMemberAlbum
	}
	var left any
	if balance.Valid {
		left = balance.String
	}
	if !nativeAlbumCellsEqual(rows[0].values, []any{s.SiteID, s.ActorID, action, amountText, left, s.ActorID, nickname, note.String(), ip, date.String, nil}) {
		return out, auth.ErrNativeMemberAlbum
	}
	out.ReadBackVerified = true
	return out, nil
}
