package repository

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"math"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

type NativeMemberUserInfoReceipt struct {
	Stage                                  string
	Attempted, Committed, ReadBackVerified bool
	Affected, InsertID                     int64
}

const nativeUserInfoVisitCountSQL = "SELECT COUNT(*) FROM `wap2_visitzone` WHERE `userid`=? AND `touserid`=?"
const nativeUserInfoVisitUpdateSQL = "UPDATE `wap2_visitzone` SET `addtime`=NOW(3) WHERE `userid`=? AND `touserid`=?"
const nativeUserInfoTodayCountSQL = "SELECT COUNT(*) FROM `wap2_visitzone` WHERE `touserid`=? AND DATEDIFF(CURRENT_DATE(),DATE(`addtime`))<1"
const nativeUserInfoZoneUpdateSQL = "UPDATE `user` SET `ZoneCount`=`ZoneCount`+1 WHERE `userid`=?"

func nativeUserInfoExec(ctx context.Context, conn *sql.Conn, receipt *NativeMemberUserInfoReceipt, query string, args ...any) error {
	receipt.Attempted = true
	result, err := conn.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	receipt.Committed = true
	receipt.Affected, err = result.RowsAffected()
	if err != nil {
		return err
	}
	if strings.HasPrefix(query, "INSERT ") {
		receipt.InsertID, err = result.LastInsertId()
	}
	return err
}
func nativeUserInfoRowsEqual(before, after []referenceUserInfoRow) bool {
	if len(before) != len(after) {
		return false
	}
	for i := range before {
		if !maps.Equal(before[i], after[i]) {
			return false
		}
	}
	return true
}
func nativeUserInfoDateNow(ctx context.Context, conn *sql.Conn) (time.Time, error) {
	var value string
	err := conn.QueryRowContext(ctx, "SELECT DATE_FORMAT(NOW(3),'%Y-%m-%d %H:%i:%s.%f')").Scan(&value)
	if err != nil {
		return time.Time{}, err
	}
	return nativeLatestUserInfoDate(value)
}
func nativeUserInfoDateBetween(row referenceUserInfoRow, name string, low, high time.Time) bool {
	cell, ok := row[name]
	if !ok || !cell.Valid {
		return false
	}
	date, err := nativeLatestUserInfoDate(cell.String)
	return err == nil && !date.Before(low) && !date.After(high)
}
func nativeUserInfoAdd(a, b int64) (int64, error) {
	if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
		return 0, legacy.ErrCLROverflow
	}
	return a + b, nil
}
func nativeUserInfoReplaceInteger(row referenceUserInfoRow, column string, delta int64) error {
	value, ok := row[column]
	if !ok {
		return ErrNativeMemberUserInfo
	}
	if !value.Valid {
		return nil
	}
	old, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value.String))
	if e != nil {
		return e
	}
	next, e := nativeUserInfoAdd(old, delta)
	if e != nil {
		return e
	}
	value.String = strconv.FormatInt(next, 10)
	row[column] = value
	return nil
}

func (r NativeMemberUserInfoRepository) VisitZoneCount(ctx context.Context, viewer, target int64) (count int64, err error) {
	if viewer < 0 || target <= 0 {
		return 0, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, false, []string{"wap2_visitzone"}, func(ctx context.Context, conn *sql.Conn) error {
		var e error
		count, e = nativeUserInfoCount(ctx, conn, nativeUserInfoVisitCountSQL, viewer, target)
		return e
	})
	return count, err
}

// Existing UPDATE deliberately has no siteid predicate. New INSERT includes
// it. The count-driven branch, independent commits and raw left(16) names are
// retained; no UPSERT, transaction, retry or conditional affected-row branch.
func (r NativeMemberUserInfoRepository) SaveVisitZone(ctx context.Context, site, viewer, target, sourceCount int64, nickname, targetNickname legacy.Text) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "visit-zone"
	if site <= 0 || viewer < 0 || target <= 0 || sourceCount < 0 || nickname == nil || targetNickname == nil {
		return receipt, ErrNativeMemberUserInfo
	}
	nickname = nativeUserInfoLeft(nickname, 16)
	targetNickname = nativeUserInfoLeft(targetNickname, 16)
	err = r.with(ctx, true, []string{"wap2_visitzone"}, func(ctx context.Context, conn *sql.Conn) error {
		low, e := nativeUserInfoDateNow(ctx, conn)
		if e != nil {
			return e
		}
		if sourceCount > 0 {
			before, e := readReferenceUserInfoRows(ctx, conn, "SELECT * FROM `wap2_visitzone` WHERE `userid`=? AND `touserid`=? ORDER BY `id`", viewer, target)
			if e != nil {
				return e
			}
			if e := nativeUserInfoExec(ctx, conn, &receipt, nativeUserInfoVisitUpdateSQL, viewer, target); e != nil {
				return e
			}
			after, e := readReferenceUserInfoRows(ctx, conn, "SELECT * FROM `wap2_visitzone` WHERE `userid`=? AND `touserid`=? ORDER BY `id`", viewer, target)
			if e != nil {
				return e
			}
			high, e := nativeUserInfoDateNow(ctx, conn)
			if e != nil {
				return e
			}
			if receipt.Affected != int64(len(before)) || len(after) != len(before) {
				return ErrNativeMemberUserInfo
			}
			for i, row := range after {
				if !nativeUserInfoDateBetween(row, "addtime", low, high) {
					return ErrNativeMemberUserInfo
				}
				copy := maps.Clone(row)
				copy["addtime"] = before[i]["addtime"]
				if !maps.Equal(copy, before[i]) {
					return ErrNativeMemberUserInfo
				}
			}
		} else {
			if e := nativeUserInfoExec(ctx, conn, &receipt, referenceUserInfoVisitInsertSQL, site, viewer, nickname.String(), target, targetNickname.String()); e != nil {
				return e
			}
			if receipt.Affected != 1 || receipt.InsertID <= 0 {
				return ErrNativeMemberUserInfo
			}
			rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT * FROM `wap2_visitzone` WHERE `id`=?", receipt.InsertID)
			if e != nil {
				return e
			}
			high, e := nativeUserInfoDateNow(ctx, conn)
			if e != nil {
				return e
			}
			if len(rows) != 1 {
				return ErrNativeMemberUserInfo
			}
			row := rows[0]
			for name, want := range map[string]string{"id": strconv.FormatInt(receipt.InsertID, 10), "siteid": strconv.FormatInt(site, 10), "userid": strconv.FormatInt(viewer, 10), "touserid": strconv.FormatInt(target, 10), "nickname": nickname.String(), "tonickname": targetNickname.String()} {
				if row[name] != (sql.NullString{String: want, Valid: true}) {
					return ErrNativeMemberUserInfo
				}
			}
			if len(row) != 8 || row["hangbiaoshi"].Valid || !nativeUserInfoDateBetween(row, "addtime", low, high) {
				return ErrNativeMemberUserInfo
			}
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}
func nativeUserInfoLeft(value legacy.Text, size int) legacy.Text {
	if len(value) > size {
		return value[:size]
	}
	return value
}

func (r NativeMemberUserInfoRepository) TodayZoneCount(ctx context.Context, target int64) (count int64, err error) {
	if target <= 0 {
		return 0, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, false, []string{"wap2_visitzone"}, func(ctx context.Context, conn *sql.Conn) error {
		var e error
		count, e = nativeUserInfoCount(ctx, conn, nativeUserInfoTodayCountSQL, target)
		return e
	})
	return count, err
}

func (r NativeMemberUserInfoRepository) ReadZoneFlag(ctx context.Context, site, viewer int64, ip legacy.Text) (flag legacy.Text, err error) {
	flag = legacy.Text{}
	if site <= 0 || viewer < 0 || ip == nil {
		return nil, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, false, []string{"fcount"}, func(ctx context.Context, conn *sql.Conn) error {
		rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT `SubMoneyFlag` FROM `fcount` WHERE `fip`=? AND `fuserid`=? AND `userid`=? ORDER BY `fid` DESC LIMIT 1", ip.String(), site, viewer)
		if e != nil || len(rows) == 0 {
			return e
		}
		flag, e = rows[0].text("SubMoneyFlag")
		return e
	})
	if err != nil {
		flag = nil
	}
	return flag, err
}

func (r NativeMemberUserInfoRepository) IncrementZone(ctx context.Context, site, target int64) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "target-zone-increment"
	if site <= 0 || target <= 0 {
		return receipt, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, true, []string{"user"}, func(ctx context.Context, conn *sql.Conn) error {
		before, e := readReferenceUserInfoRows(ctx, conn, "SELECT * FROM `user` WHERE `userid`=?", target)
		if e != nil {
			return e
		}
		if len(before) != 1 || nativeUserInfoStrictID(before[0], "siteid", site) != nil {
			return ErrNativeMemberUserInfo
		}
		want := maps.Clone(before[0])
		if e := nativeUserInfoReplaceInteger(want, "zonecount", 1); e != nil {
			return e
		}
		if e := nativeUserInfoExec(ctx, conn, &receipt, nativeUserInfoZoneUpdateSQL, target); e != nil {
			return e
		}
		after, e := readReferenceUserInfoRows(ctx, conn, "SELECT * FROM `user` WHERE `userid`=?", target)
		if e != nil {
			return e
		}
		if receipt.Affected != 1 || !nativeUserInfoRowsEqual([]referenceUserInfoRow{want}, after) {
			return ErrNativeMemberUserInfo
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}

func (r NativeMemberUserInfoRepository) WriteZoneFlag(ctx context.Context, site, viewer int64, ip, flag legacy.Text) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "fcount-zone-flag"
	if site <= 0 || viewer < 0 || ip == nil || flag == nil {
		return receipt, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, true, []string{"fcount"}, func(ctx context.Context, conn *sql.Conn) error {
		query := "SELECT * FROM `fcount` WHERE `fip`=? AND `fuserid`=? AND `userid`=? ORDER BY `fid`"
		before, e := readReferenceUserInfoRows(ctx, conn, query, ip.String(), site, viewer)
		if e != nil {
			return e
		}
		want := make([]referenceUserInfoRow, len(before))
		for i, row := range before {
			want[i] = maps.Clone(row)
			want[i]["submoneyflag"] = sql.NullString{String: flag.String(), Valid: true}
		}
		if e := nativeUserInfoExec(ctx, conn, &receipt, referenceUserInfoFlagSQL, flag.String(), ip.String(), site, viewer); e != nil {
			return e
		}
		after, e := readReferenceUserInfoRows(ctx, conn, query, ip.String(), site, viewer)
		if e != nil {
			return e
		}
		if receipt.Affected != int64(len(before)) || !nativeUserInfoRowsEqual(want, after) {
			return ErrNativeMemberUserInfo
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}

func (r NativeMemberUserInfoRepository) AdvanceAction4(ctx context.Context, site, viewer int64) (receipt NativeMemberUserInfoReceipt, err error) {
	return r.advanceAction(ctx, site, viewer, 4)
}
func (r NativeMemberUserInfoRepository) AdvanceAction5(ctx context.Context, site, viewer int64) (receipt NativeMemberUserInfoReceipt, err error) {
	return r.advanceAction(ctx, site, viewer, 5)
}
func (r NativeMemberUserInfoRepository) advanceAction(ctx context.Context, site, viewer int64, action int32) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "action" + strconv.FormatInt(int64(action), 10) + "-progress"
	if site <= 0 || viewer <= 0 || action != 4 && action != 5 {
		return receipt, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, true, []string{"wap_action"}, func(ctx context.Context, conn *sql.Conn) error {
		query := "SELECT * FROM `wap_action` WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=" + strconv.FormatInt(int64(action), 10) + " ORDER BY `id`"
		before, e := readReferenceUserInfoRows(ctx, conn, query, site, viewer)
		if e != nil {
			return e
		}
		want := make([]referenceUserInfoRow, len(before))
		for i, row := range before {
			want[i] = maps.Clone(row)
			old, e := nativeUserInfoRowInt(row, "numFinish")
			if e != nil {
				return e
			}
			next, e := nativeUserInfoAdd(old, 1)
			if e != nil || next > 2147483647 || next < -2147483648 {
				return errors.Join(e, legacy.ErrCLROverflow)
			}
			threshold, e := nativeUserInfoRowInt(row, "num")
			if e != nil {
				return e
			}
			state := "0"
			if next >= threshold {
				state = "1"
			}
			want[i]["numfinish"] = sql.NullString{String: strconv.FormatInt(next, 10), Valid: true}
			want[i]["state"] = sql.NullString{String: state, Valid: true}
		}
		if e := nativeUserInfoExec(ctx, conn, &receipt, referenceUserInfoActionSQL, site, viewer, action); e != nil {
			return e
		}
		after, e := readReferenceUserInfoRows(ctx, conn, query, site, viewer)
		if e != nil {
			return e
		}
		if receipt.Affected != int64(len(before)) || !nativeUserInfoRowsEqual(want, after) {
			return ErrNativeMemberUserInfo
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}

func (r NativeMemberUserInfoRepository) CompletedActionCount(ctx context.Context, site, viewer int64) (count int64, err error) {
	if site <= 0 || viewer <= 0 {
		return 0, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, false, []string{"wap_action"}, func(ctx context.Context, conn *sql.Conn) error {
		var e error
		count, e = nativeUserInfoCount(ctx, conn, referenceUserInfoActionCountSQL, site, viewer)
		return e
	})
	return count, err
}

func (r NativeMemberUserInfoRepository) RewardActions(ctx context.Context, site, viewer, money, experience int64) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "daily-action-reward"
	if site <= 0 || viewer <= 0 || money < 0 || experience < 0 {
		return receipt, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, true, []string{"user"}, func(ctx context.Context, conn *sql.Conn) error {
		query := "SELECT * FROM `user` WHERE `siteid`=? AND `userid`=?"
		before, e := readReferenceUserInfoRows(ctx, conn, query, site, viewer)
		if e != nil {
			return e
		}
		if len(before) != 1 {
			return ErrNativeMemberUserInfo
		}
		want := maps.Clone(before[0])
		if e := nativeUserInfoReplaceInteger(want, "money", money); e != nil {
			return e
		}
		if e := nativeUserInfoReplaceInteger(want, "expr", experience); e != nil {
			return e
		}
		want["actionstate"] = sql.NullString{String: "1", Valid: true}
		if e := nativeUserInfoExec(ctx, conn, &receipt, referenceUserInfoRewardSQL, money, experience, site, viewer); e != nil {
			return e
		}
		after, e := readReferenceUserInfoRows(ctx, conn, query, site, viewer)
		if e != nil {
			return e
		}
		if receipt.Affected != 1 || !nativeUserInfoRowsEqual([]referenceUserInfoRow{want}, after) {
			return ErrNativeMemberUserInfo
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}

// Source SaveBankLog left-truncates only action(10) and remark(200). Preserve
// raw money text (including +/leading zero), pre-mutation nickname and IP.
func (r NativeMemberUserInfoRepository) SaveActionBankLog(ctx context.Context, site, viewer int64, money, nickname, remark, ip legacy.Text) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "daily-action-banklog"
	if site <= 0 || viewer <= 0 || money == nil || nickname == nil || remark == nil || ip == nil {
		return receipt, ErrNativeMemberUserInfo
	}
	action := nativeUserInfoLeft(legacy.TextFromString("\u5b8c\u6210\u4efb\u52a1"), 10)
	remark = nativeUserInfoLeft(remark, 200)
	err = r.with(ctx, true, []string{"user", "wap_banklog"}, func(ctx context.Context, conn *sql.Conn) error {
		low, e := nativeUserInfoDateNow(ctx, conn)
		if e != nil {
			return e
		}
		var left sql.NullString
		if e := conn.QueryRowContext(ctx, "SELECT `money` FROM `user` WHERE `userid`=? AND `siteid`=?", viewer, site).Scan(&left); e != nil {
			return e
		}
		if e := nativeUserInfoExec(ctx, conn, &receipt, referenceUserInfoBankSQL, site, viewer, action.String(), money.String(), viewer, nickname.String(), remark.String(), ip.String(), viewer, site); e != nil {
			return e
		}
		if receipt.Affected != 1 || receipt.InsertID <= 0 {
			return ErrNativeMemberUserInfo
		}
		rows, e := readReferenceUserInfoRows(ctx, conn, "SELECT * FROM `wap_banklog` WHERE `id`=?", receipt.InsertID)
		if e != nil {
			return e
		}
		high, e := nativeUserInfoDateNow(ctx, conn)
		if e != nil {
			return e
		}
		if len(rows) != 1 {
			return ErrNativeMemberUserInfo
		}
		row := rows[0]
		for key, want := range map[string]string{"id": strconv.FormatInt(receipt.InsertID, 10), "siteid": strconv.FormatInt(site, 10), "userid": strconv.FormatInt(viewer, 10), "actionname": action.String(), "money": money.String(), "opera_userid": strconv.FormatInt(viewer, 10), "opera_nickname": nickname.String(), "remark": remark.String(), "ip": ip.String()} {
			if row[key] != (sql.NullString{String: want, Valid: true}) {
				return ErrNativeMemberUserInfo
			}
		}
		if len(row) != 12 || row["leftmoney"] != left || row["hangbiaoshi"].Valid || !nativeUserInfoDateBetween(row, "addtime", low, high) {
			return ErrNativeMemberUserInfo
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}
