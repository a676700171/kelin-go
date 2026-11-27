package repository

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeClanPK struct {
	ID, SiteID, UserID, HangBiaoShi, PassTime int64
	JoinTime, AttackTime                      time.Time
	Nickname, IDName                          string
	Raw                                       [9]sql.NullString
}
type NativeClanPKMessage struct {
	ID, SiteID, UserID, TargetID, Type, HangBiaoShi int64
	Nickname, TargetNickname, Message               string
	Time                                            time.Time
	Raw                                             [10]sql.NullString
}

var nativeClanPKColumns = strings.Split("id,siteid,userid,jointime,attacktime,HangBiaoShi,passTime,nickname,idname", ",")
var nativeClanPKMessageColumns = strings.Split("id,siteid,userid,nickname,douserid,donickname,time,type,message,HangBiaoShi", ",")

func nativeClanPKModel(raw [9]sql.NullString) (m NativeClanPK, err error) {
	m.Raw = raw
	if err = nativeClanRawValid(raw[:]); err != nil {
		return m, err
	}
	if m.ID, err = nativeClanNumber(raw[0]); err != nil {
		return m, err
	}
	if m.SiteID, err = nativeClanNumber(raw[1]); err != nil {
		return m, err
	}
	if m.UserID, err = nativeClanNumber(raw[2]); err != nil {
		return m, err
	}
	if m.JoinTime, err = nativeClanDate(raw[3]); err != nil {
		return m, err
	}
	if m.AttackTime, err = nativeClanDate(raw[4]); err != nil {
		return m, err
	}
	if m.HangBiaoShi, err = nativeClanNumber(raw[5]); err != nil {
		return m, err
	}
	if m.PassTime, err = nativeClanNumber(raw[6]); err != nil {
		return m, err
	}
	m.Nickname, m.IDName = raw[7].String, raw[8].String
	return m, nil
}

func nativeClanPKMessageModel(raw [10]sql.NullString, list bool) (m NativeClanPKMessage, err error) {
	m.Raw = raw
	if err = nativeClanRawValid(raw[:]); err != nil {
		return m, err
	}
	if m.ID, err = nativeClanNumber(raw[0]); err != nil {
		return m, err
	}
	if m.SiteID, err = nativeClanNumber(raw[1]); err != nil {
		return m, err
	}
	if m.UserID, err = nativeClanNumber(raw[2]); err != nil {
		return m, err
	}
	m.Nickname = raw[3].String
	if m.TargetID, err = nativeClanNumber(raw[4]); err != nil {
		return m, err
	}
	m.TargetNickname = raw[5].String
	if list && (!raw[6].Valid || raw[6].String == "") {
		return m, legacy.ErrCLRNullString
	}
	if m.Time, err = nativeClanDate(raw[6]); err != nil {
		return m, err
	}
	if list {
		m.Type, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(raw[7].String))
	} else {
		m.Type, err = nativeClanNumber(raw[7])
	}
	if err != nil {
		return m, err
	}
	m.Message = raw[8].String
	m.HangBiaoShi, err = nativeClanNumber(raw[9])
	return m, err
}

func (l *NativeClanLease) PK(site, user int64) (*NativeClanPK, error) {
	if err := l.remainingObject("wap_clan_pk_view"); err != nil {
		return nil, err
	}
	rows, err := l.raw("wap_clan_pk_view", nativeClanPKColumns, "`siteid`=? AND `userid`=?", "", []any{site, user}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var raw [9]sql.NullString
	copy(raw[:], rows[0])
	m, err := nativeClanPKModel(raw)
	return &m, err
}

func (l *NativeClanLease) pkByID(id int64) (*NativeClanPK, error) {
	rows, err := l.raw("wap_clan_pk", nativeClanPKColumns[:6], "`id`=?", "", []any{id}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var raw [9]sql.NullString
	copy(raw[:], rows[0])
	m, err := nativeClanPKModel(raw)
	return &m, err
}

func (l *NativeClanLease) CountPK(site int64) (int64, error) {
	if err := l.remainingObject("wap_clan_pk"); err != nil {
		return 0, err
	}
	var n int64
	err := l.conn.QueryRowContext(l.ctx, "SELECT COUNT(*) FROM `wap_clan_pk` WHERE `siteid`=?", site).Scan(&n)
	return n, err
}

func (l *NativeClanLease) PKMembers(site, page, size, total int64) ([]NativeClanPK, error) {
	if err := l.remainingObject("wap_clan_pk_view"); err != nil {
		return nil, err
	}
	rows, err := l.paged("wap_clan_pk_view", nativeClanPKColumns, "`siteid`=?", []any{site}, "id", page, size, total, true)
	if err != nil {
		return nil, err
	}
	var out []NativeClanPK
	for _, row := range rows {
		var raw [9]sql.NullString
		copy(raw[:], row)
		m, e := nativeClanPKModel(raw)
		if e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	return out, nil
}

func (l *NativeClanLease) SavePK(model NativeClanPK, add bool) (receipt NativeClanReceipt, err error) {
	if err = l.remainingObject("wap_clan_pk"); err != nil {
		return receipt, err
	}
	verb := "UPDATE"
	if add {
		verb = "INSERT"
	}
	if err = l.commandGuard([]string{"wap_clan_pk"}, [][2]string{{"wap_clan_pk", verb}}); err != nil {
		return receipt, err
	}
	args := make([]any, 5)
	for i, value := range []int64{model.SiteID, model.UserID, model.HangBiaoShi} {
		n, e := nativeClanInt32(value)
		if e != nil {
			return receipt, e
		}
		if i < 2 {
			args[i] = n
		} else {
			args[4] = n
		}
	}
	join, err := nativeMemberUASQLDateTime(model.JoinTime)
	if err != nil {
		return receipt, err
	}
	attack, err := nativeMemberUASQLDateTime(model.AttackTime)
	if err != nil {
		return receipt, err
	}
	args[2], args[3] = join, attack
	if add {
		receipt.Stage, receipt.Attempted = "arena PK full model insert", true
		result, e := l.conn.ExecContext(l.ctx, "INSERT INTO `wap_clan_pk` (`siteid`,`userid`,`jointime`,`attacktime`,`HangBiaoShi`) VALUES (?,?,?,?,?)", args...)
		if e != nil {
			return receipt, e
		}
		receipt.Committed = true
		receipt.Affected, err = result.RowsAffected()
		if err != nil || receipt.Affected != 1 {
			return receipt, errors.Join(ErrNativeClan, err)
		}
		receipt.InsertID, err = result.LastInsertId()
		if err != nil || receipt.InsertID <= 0 {
			return receipt, errors.Join(ErrNativeClan, err)
		}
		model.ID = receipt.InsertID
	} else {
		id, e := nativeClanInt32(model.ID)
		if e != nil {
			return receipt, e
		}
		receipt, err = l.exec("arena PK full model update", "UPDATE `wap_clan_pk` SET `siteid`=?,`userid`=?,`jointime`=?,`attacktime`=?,`HangBiaoShi`=? WHERE `id`=?", append(args, id)...)
		if err != nil {
			return receipt, err
		}
	}
	actual, err := l.pkByID(model.ID)
	if err != nil || actual == nil || actual.SiteID != model.SiteID || actual.UserID != model.UserID || actual.HangBiaoShi != model.HangBiaoShi || !actual.JoinTime.Equal(join) || !actual.AttackTime.Equal(attack) || receipt.Affected < 0 || receipt.Affected > 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) PrunePK(site int64) (receipt NativeClanReceipt, err error) {
	if err = l.remainingObject("wap_clan_pk"); err != nil {
		return receipt, err
	}
	if err = l.commandGuard([]string{"wap_clan_pk"}, [][2]string{{"wap_clan_pk", "DELETE"}}); err != nil {
		return receipt, err
	}
	var rawClock sql.NullString
	if err = l.conn.QueryRowContext(l.ctx, "SELECT CAST("+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+" AS BINARY)").Scan(&rawClock); err != nil || !rawClock.Valid {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	at, err := nativeClanDate(rawClock)
	if err != nil {
		return receipt, err
	}
	where := "`siteid`=? AND TIMESTAMPDIFF(SECOND,DATE_FORMAT(`jointime`,'%Y-%m-%d %H:%i:%s'),DATE_FORMAT(?,'%Y-%m-%d %H:%i:%s'))>180"
	// Pin one database clock sample across target discovery,
	// DELETE and verification. Never resample and condemn newly expired rows.
	targets, err := l.raw("wap_clan_pk", []string{"id"}, where, "", []any{site, at}, 0, 0)
	if err != nil {
		return receipt, err
	}
	receipt, err = l.exec("arena first-page prune", "DELETE FROM `wap_clan_pk` WHERE "+where, site, at)
	if err != nil {
		return receipt, err
	}
	if receipt.Affected != int64(len(targets)) {
		return receipt, ErrNativeClan
	}
	remaining, err := l.raw("wap_clan_pk", []string{"id"}, where, "", []any{site, at}, 0, 0)
	if err != nil || len(remaining) != 0 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) CountPKMessages(site, clan int64) (int64, error) {
	if err := l.remainingObject("wap_clan_pk_message"); err != nil {
		return 0, err
	}
	var count int64
	err := l.conn.QueryRowContext(l.ctx, "SELECT COUNT(*) FROM `wap_clan_pk_message` WHERE `siteid`=? AND `clan_id`=?", site, clan).Scan(&count)
	return count, err
}

func (l *NativeClanLease) PKMessages(site, clan, page, size, total int64, top bool) ([]NativeClanPKMessage, error) {
	if err := l.remainingObject("wap_clan_pk_message"); err != nil {
		return nil, err
	}
	var rows [][]sql.NullString
	var err error
	if top {
		rows, err = l.raw("wap_clan_pk_message", nativeClanPKMessageColumns, "`siteid`=? AND `type`<>4", "`id` DESC", []any{site}, 5, 0)
	} else {
		rows, err = l.paged("wap_clan_pk_message", nativeClanPKMessageColumns, "`siteid`=? AND `clan_id`=?", []any{site, clan}, "id", page, size, total, true)
	}
	if err != nil {
		return nil, err
	}
	var out []NativeClanPKMessage
	for _, row := range rows {
		var raw [10]sql.NullString
		copy(raw[:], row)
		m, e := nativeClanPKMessageModel(raw, true)
		if e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	return out, nil
}

func (l *NativeClanLease) AddPKMessage(site, user, target, kind int64, nickname, targetNickname, message string, clan *int64, includeTime bool) (receipt NativeClanReceipt, err error) {
	if err = l.remainingObject("wap_clan_pk_message"); err != nil {
		return receipt, err
	}
	if err = l.commandGuard([]string{"wap_clan_pk_message"}, [][2]string{{"wap_clan_pk_message", "INSERT"}}); err != nil {
		return receipt, err
	}
	columns := "`siteid`,`userid`,`nickname`,`douserid`,`donickname`,`type`,`message`"
	values := "?,?,?,?,?,?,?"
	args := []any{site, user, nickname, target, targetNickname, kind, message}
	if includeTime {
		columns += ",`time`"
		values += "," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")
	}
	if clan != nil {
		columns += ",`clan_id`"
		values += ",?"
		args = append(args, *clan)
	}
	receipt.Stage, receipt.Attempted = "inline PK message insert", true
	result, err := l.conn.ExecContext(l.ctx, "INSERT INTO `wap_clan_pk_message` ("+columns+") VALUES ("+values+")", args...)
	if err != nil {
		return receipt, err
	}
	receipt.Committed = true
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.InsertID, err = result.LastInsertId()
	if err != nil || receipt.InsertID <= 0 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	rows, err := l.raw("wap_clan_pk_message", nativeClanPKMessageColumns, "`id`=?", "", []any{receipt.InsertID}, 1, 0)
	if err != nil || len(rows) != 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	want := map[int]string{0: strconv.FormatInt(receipt.InsertID, 10), 1: strconv.FormatInt(site, 10), 2: strconv.FormatInt(user, 10), 3: nickname, 4: strconv.FormatInt(target, 10), 5: targetNickname, 7: strconv.FormatInt(kind, 10), 8: message}
	for i, value := range want {
		if !rows[0][i].Valid || rows[0][i].String != value {
			return receipt, ErrNativeClan
		}
	}
	if includeTime {
		if !rows[0][6].Valid {
			return receipt, ErrNativeClan
		}
		if _, e := nativeClanDate(rows[0][6]); e != nil {
			return receipt, e
		}
	}
	if clan != nil {
		var actual sql.NullInt64
		if err = l.conn.QueryRowContext(l.ctx, "SELECT `clan_id` FROM `wap_clan_pk_message` WHERE `id`=?", receipt.InsertID).Scan(&actual); err != nil || !actual.Valid || actual.Int64 != *clan {
			return receipt, errors.Join(ErrNativeClan, err)
		}
	}
	// Omitted time/clan_id/Hang fields are not fabricated as zero/GETDATE/NULL.
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) SameClanMembers(site, user, target int64) (int64, error) {
	var n int64
	err := l.conn.QueryRowContext(l.ctx, "SELECT COUNT(*) FROM `wap_clan_user` WHERE `siteid`=? AND `userid`=? AND `clan_id` IN (SELECT `clan_id` FROM `wap_clan_user` WHERE `siteid`=? AND `userid`=?)", site, target, site, user).Scan(&n)
	return n, err
}

func (l *NativeClanLease) DeletePKMessage(site, clan, id int64) (receipt NativeClanReceipt, err error) {
	if err = l.remainingObject("wap_clan_pk_message"); err != nil {
		return receipt, err
	}
	if err = l.commandGuard([]string{"wap_clan_pk_message"}, [][2]string{{"wap_clan_pk_message", "DELETE"}}); err != nil {
		return receipt, err
	}
	receipt, err = l.exec("clan scoped chat deletion", "DELETE FROM `wap_clan_pk_message` WHERE `id`=? AND `clan_id`=? AND `siteid`=?", id, clan, site)
	if err != nil {
		return receipt, err
	}
	var n int64
	if err = l.conn.QueryRowContext(l.ctx, "SELECT COUNT(*) FROM `wap_clan_pk_message` WHERE `id`=? AND `clan_id`=? AND `siteid`=?", id, clan, site).Scan(&n); err != nil || n != 0 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) AttackMember(site, user int64, delta auth.NativeClanAttackDelta, victim bool) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"wap_clan_user"}, [][2]string{{"wap_clan_user", "UPDATE"}}); err != nil {
		return receipt, err
	}
	columns := []string{"id", "mark", "power", "pk_attack", "pk_attacked"}
	before, err := l.raw("wap_clan_user", columns, "`siteid`=? AND `userid`=?", "", []any{site, user}, 0, 0)
	if err != nil {
		return receipt, err
	}
	query := "UPDATE `wap_clan_user` SET `mark`=`mark`+?,`power`=`power`-?,`pk_attack`=`pk_attack`+1 WHERE `siteid`=? AND `userid`=?"
	args := []any{delta.OwnMark, delta.OwnPower, site, user}
	if victim {
		query = "UPDATE `wap_clan_user` SET `power`=`power`-?,`pk_attacked`=`pk_attacked`+1 WHERE `siteid`=? AND `userid`=?"
		args = []any{delta.VictimPower, site, user}
	}
	receipt, err = l.exec("attack all matching memberships", query, args...)
	if err != nil {
		return receipt, err
	}
	after, err := l.raw("wap_clan_user", columns, "`siteid`=? AND `userid`=?", "", []any{site, user}, 0, 0)
	if err != nil {
		return receipt, err
	}
	if len(before) != len(after) || receipt.Affected < 0 || receipt.Affected > int64(len(before)) {
		return receipt, ErrNativeClan
	}
	for _, old := range before {
		found := false
		for _, row := range after {
			if row[0] != old[0] {
				continue
			}
			found = true
			for i := 1; i < 5; i++ {
				change := int64(0)
				if victim {
					if i == 2 {
						change = -delta.VictimPower
					}
					if i == 4 {
						change = 1
					}
				} else {
					if i == 1 {
						change = delta.OwnMark
					}
					if i == 2 {
						change = -delta.OwnPower
					}
					if i == 3 {
						change = 1
					}
				}
				if old[i].Valid != row[i].Valid {
					return receipt, ErrNativeClan
				}
				if old[i].Valid {
					a, e := nativeClanNumber(old[i])
					if e != nil {
						return receipt, e
					}
					b, e := nativeClanNumber(row[i])
					if e != nil || b != a+change {
						return receipt, errors.Join(ErrNativeClan, e)
					}
				}
			}
			break
		}
		if !found {
			return receipt, ErrNativeClan
		}
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) AttackClans(site, user, mark int64) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"wap_clan_list"}, [][2]string{{"wap_clan_list", "UPDATE"}}); err != nil {
		return receipt, err
	}
	where := "`siteid`=? AND `id` IN (SELECT `clan_id` FROM `wap_clan_user` WHERE `siteid`=? AND `userid`=?)"
	args := []any{site, site, user}
	cols := []string{"id", "clan_mark"}
	before, err := l.raw("wap_clan_list", cols, where, "", args, 0, 0)
	if err != nil {
		return receipt, err
	}
	receipt, err = l.exec("attack original own clans mark", "UPDATE `wap_clan_list` SET `clan_mark`=`clan_mark`+? WHERE "+where, mark, site, site, user)
	if err != nil {
		return receipt, err
	}
	after, err := l.raw("wap_clan_list", cols, where, "", args, 0, 0)
	if err != nil {
		return receipt, err
	}
	if len(before) != len(after) {
		return receipt, ErrNativeClan
	}
	for _, old := range before {
		found := false
		for _, row := range after {
			if row[0] == old[0] {
				found = true
				if old[1].Valid != row[1].Valid {
					return receipt, ErrNativeClan
				}
				if old[1].Valid {
					a, e := nativeClanNumber(old[1])
					if e != nil {
						return receipt, e
					}
					b, e := nativeClanNumber(row[1])
					if e != nil || b != a+mark {
						return receipt, errors.Join(ErrNativeClan, e)
					}
				}
				break
			}
		}
		if !found {
			return receipt, ErrNativeClan
		}
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}
