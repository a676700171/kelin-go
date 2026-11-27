package repository

import (
	"database/sql"
	"errors"
	"strconv"
	"time"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

func nativeClanInt32(value int64) (int32, error) {
	return legacy.ParseCLRInt32(legacy.TextFromString(strconv.FormatInt(value, 10)))
}

func nativeClanCompleteArguments(model NativeClan, add bool) ([]any, error) {
	for _, text := range []string{model.Name, model.Image, model.Notice, model.Administrators} {
		if !utf8.ValidString(text) {
			return nil, ErrNativeClan
		}
	}
	ints := []int64{model.SiteID, model.CreateID, model.MemberCount, model.Money, model.Mark, model.JoinMoney, model.HangBiaoShi, model.MaxMemberCount}
	typed := make([]int32, len(ints))
	for i, value := range ints {
		var err error
		typed[i], err = nativeClanInt32(value)
		if err != nil {
			return nil, err
		}
	}
	at, err := nativeMemberUASQLDateTime(model.Created)
	if err != nil {
		return nil, err
	}
	var administrators any = model.Administrators
	if add && !model.Raw[16].Valid {
		administrators = nil
	}
	return []any{typed[0], typed[1], model.Name, typed[2], typed[3], typed[4], at, typed[5], model.Image, model.Notice, model.OpenJoin, model.BBS, model.Chat, typed[6], typed[7], administrators}, nil
}

func nativeClanCompleteEqual(a, b NativeClan) bool {
	return a.ID == b.ID && a.SiteID == b.SiteID && a.CreateID == b.CreateID && a.Name == b.Name && a.MemberCount == b.MemberCount && a.Money == b.Money && a.Mark == b.Mark && a.Created.Equal(b.Created) && a.JoinMoney == b.JoinMoney && a.Image == b.Image && a.Notice == b.Notice && a.OpenJoin == b.OpenJoin && a.BBS == b.BBS && a.Chat == b.Chat && a.HangBiaoShi == b.HangBiaoShi && a.MaxMemberCount == b.MaxMemberCount && a.Administrators == b.Administrators
}

func (l *NativeClanLease) AddClan(model NativeClan) (receipt NativeClanReceipt, saved NativeClan, err error) {
	args, err := nativeClanCompleteArguments(model, true)
	if err != nil {
		return receipt, saved, err
	}
	if err = l.commandGuard([]string{"wap_clan_list"}, [][2]string{{"wap_clan_list", "INSERT"}}); err != nil {
		return receipt, saved, err
	}
	receipt.Stage, receipt.Attempted = "clan insertion", true
	result, err := l.conn.ExecContext(l.ctx, "INSERT INTO `wap_clan_list` (`siteid`,`createid`,`clan_name`,`clan_memberCount`,`clan_money`,`clan_mark`,`clan_createdate`,`clan_joinmoney`,`clan_img`,`clan_notice`,`clan_join`,`clan_bbs`,`clan_chat`,`HangBiaoShi`,`clan_maxMemberCount`,`adminstrator`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", args...)
	if err != nil {
		return receipt, saved, err
	}
	receipt.Committed = true
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		return receipt, saved, errors.Join(ErrNativeClan, err)
	}
	receipt.InsertID, err = result.LastInsertId()
	if err != nil || receipt.InsertID <= 0 {
		return receipt, saved, errors.Join(ErrNativeClan, err)
	}
	if _, err = nativeClanInt32(receipt.InsertID); err != nil {
		return receipt, saved, err
	}
	saved = model
	saved.ID = receipt.InsertID
	saved.Created = args[6].(time.Time)
	actual, err := l.Clan(saved.ID)
	if err != nil || actual == nil || !nativeClanCompleteEqual(saved, *actual) || !model.Raw[16].Valid && actual.Raw[16].Valid {
		return receipt, saved, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, saved, nil
}

func (l *NativeClanLease) UpdateClan(model NativeClan) (receipt NativeClanReceipt, err error) {
	args, err := nativeClanCompleteArguments(model, false)
	if err != nil {
		return receipt, err
	}
	id, err := nativeClanInt32(model.ID)
	if err != nil {
		return receipt, err
	}
	if err = l.commandGuard([]string{"wap_clan_list"}, [][2]string{{"wap_clan_list", "UPDATE"}}); err != nil {
		return receipt, err
	}
	args = append(args, id)
	receipt, err = l.exec("clan complete model update", "UPDATE `wap_clan_list` SET `siteid`=?,`createid`=?,`clan_name`=?,`clan_memberCount`=?,`clan_money`=?,`clan_mark`=?,`clan_createdate`=?,`clan_joinmoney`=?,`clan_img`=?,`clan_notice`=?,`clan_join`=?,`clan_bbs`=?,`clan_chat`=?,`HangBiaoShi`=?,`clan_maxMemberCount`=?,`adminstrator`=? WHERE `id`=?", args...)
	if err != nil {
		return receipt, err
	}
	model.Created = args[6].(time.Time)
	actual, err := l.Clan(model.ID)
	if err != nil || actual == nil || !nativeClanCompleteEqual(model, *actual) || receipt.Affected < 0 || receipt.Affected > 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) AddMember(model NativeClanMember) (receipt NativeClanReceipt, saved NativeClanMember, err error) {
	ints := []int64{model.SiteID, model.UserID, model.ClanID, model.Power, model.Mark, model.Attacks, model.Attacked, model.HangBiaoShi}
	typed := make([]int32, len(ints))
	for i, value := range ints {
		typed[i], err = nativeClanInt32(value)
		if err != nil {
			return receipt, saved, err
		}
	}
	at, err := nativeMemberUASQLDateTime(model.JoinDate)
	if err != nil {
		return receipt, saved, err
	}
	if err = l.commandGuard([]string{"wap_clan_user"}, [][2]string{{"wap_clan_user", "INSERT"}}); err != nil {
		return receipt, saved, err
	}
	receipt.Stage, receipt.Attempted = "clan membership insertion", true
	result, err := l.conn.ExecContext(l.ctx, "INSERT INTO `wap_clan_user` (`siteid`,`userid`,`ismaster`,`clan_id`,`clan_joindate`,`power`,`mark`,`pk_attack`,`pk_attacked`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?,?)", typed[0], typed[1], model.IsMaster, typed[2], at, typed[3], typed[4], typed[5], typed[6], typed[7])
	if err != nil {
		return receipt, saved, err
	}
	receipt.Committed = true
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		return receipt, saved, errors.Join(ErrNativeClan, err)
	}
	receipt.InsertID, err = result.LastInsertId()
	if err != nil || receipt.InsertID <= 0 {
		return receipt, saved, errors.Join(ErrNativeClan, err)
	}
	if _, err = nativeClanInt32(receipt.InsertID); err != nil {
		return receipt, saved, err
	}
	saved = model
	saved.ID = receipt.InsertID
	saved.JoinDate = at
	rows, err := l.raw("wap_clan_user", nativeClanMemberColumns[:11], "`id`=?", "", []any{saved.ID}, 1, 0)
	if err != nil || len(rows) != 1 {
		return receipt, saved, errors.Join(ErrNativeClan, err)
	}
	var raw [16]sql.NullString
	copy(raw[:], rows[0])
	actual, err := nativeClanMemberModel(raw)
	if err != nil || actual.ID != saved.ID || actual.SiteID != saved.SiteID || actual.UserID != saved.UserID || actual.ClanID != saved.ClanID || actual.IsMaster != saved.IsMaster || !actual.JoinDate.Equal(saved.JoinDate) || actual.Power != saved.Power || actual.Mark != saved.Mark || actual.Attacks != saved.Attacks || actual.Attacked != saved.Attacked || actual.HangBiaoShi != saved.HangBiaoShi {
		return receipt, saved, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, saved, nil
}
