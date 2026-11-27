package repository

import (
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

func nativeClanSettingArguments(model NativeClanSetting) ([]any, error) {
	values := []int64{model.SiteID, model.CreateMoney, model.WeekMember, model.Power, model.TransferMoney, model.NeedLevels, model.HangBiaoShi, model.AddMemberNeedMoney, model.MaxClan, model.MaxClanAdd, model.AddPowerNeedMoney}
	args := make([]any, len(values))
	for i, value := range values {
		converted, err := legacy.ParseCLRInt32(legacy.TextFromString(strconv.FormatInt(value, 10)))
		if err != nil {
			return nil, err
		}
		args[i] = converted
	}
	return args, nil
}

func nativeClanSettingEqual(a, b NativeClanSetting) bool {
	return a.ID == b.ID && a.SiteID == b.SiteID && a.CreateMoney == b.CreateMoney && a.WeekMember == b.WeekMember && a.Power == b.Power && a.TransferMoney == b.TransferMoney && a.NeedLevels == b.NeedLevels && a.HangBiaoShi == b.HangBiaoShi && a.AddMemberNeedMoney == b.AddMemberNeedMoney && a.MaxClan == b.MaxClan && a.MaxClanAdd == b.MaxClanAdd && a.AddPowerNeedMoney == b.AddPowerNeedMoney
}

func (l *NativeClanLease) settingByID(id int64) (*NativeClanSetting, error) {
	rows, err := l.raw("wap_clan_setting", nativeClanSettingColumns, "`id`=?", "", []any{id}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var raw [12]sql.NullString
	copy(raw[:], rows[0])
	model, err := nativeClanSettingModel(raw)
	return &model, err
}

func (l *NativeClanLease) AddSetting(model NativeClanSetting) (receipt NativeClanReceipt, saved NativeClanSetting, err error) {
	args, err := nativeClanSettingArguments(model)
	if err != nil {
		return receipt, saved, err
	}
	if err = l.commandGuard([]string{"wap_clan_setting"}, [][2]string{{"wap_clan_setting", "INSERT"}}); err != nil {
		return receipt, saved, err
	}
	receipt.Stage, receipt.Attempted = "missing setting insertion", true
	result, err := l.conn.ExecContext(l.ctx, "INSERT INTO `wap_clan_setting` (`siteid`,`createmoney`,`weekmenber`,`power`,`transfermoney`,`needlvls`,`HangBiaoShi`,`addMenberNeedMoney`,`maxclan`,`maxclanadd`,`addPowerNeedMoney`) VALUES (?,?,?,?,?,?,?,?,?,?,?)", args...)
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
	if _, err = legacy.ParseCLRInt32(legacy.TextFromString(strconv.FormatInt(receipt.InsertID, 10))); err != nil {
		return receipt, saved, err
	}
	saved = model
	saved.ID = receipt.InsertID
	actual, err := l.settingByID(saved.ID)
	if err != nil || actual == nil || !nativeClanSettingEqual(saved, *actual) {
		return receipt, saved, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, saved, nil
}

func (l *NativeClanLease) UpdateSetting(model NativeClanSetting) (receipt NativeClanReceipt, err error) {
	args, err := nativeClanSettingArguments(model)
	if err != nil {
		return receipt, err
	}
	id, err := legacy.ParseCLRInt32(legacy.TextFromString(strconv.FormatInt(model.ID, 10)))
	if err != nil {
		return receipt, err
	}
	if err = l.commandGuard([]string{"wap_clan_setting"}, [][2]string{{"wap_clan_setting", "UPDATE"}}); err != nil {
		return receipt, err
	}
	args = append(args, id)
	receipt, err = l.exec("setting complete update", "UPDATE `wap_clan_setting` SET `siteid`=?,`createmoney`=?,`weekmenber`=?,`power`=?,`transfermoney`=?,`needlvls`=?,`HangBiaoShi`=?,`addMenberNeedMoney`=?,`maxclan`=?,`maxclanadd`=?,`addPowerNeedMoney`=? WHERE `id`=?", args...)
	if err != nil {
		return receipt, err
	}
	actual, err := l.settingByID(model.ID)
	if err != nil || actual == nil || !nativeClanSettingEqual(model, *actual) || receipt.Affected < 0 || receipt.Affected > 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

type NativeClanReceipt struct {
	Stage                                  string
	Attempted, Committed, ReadBackVerified bool
	Affected, InsertID                     int64
}

func (l *NativeClanLease) commandGuard(tables []string, privileges [][2]string) error {
	if l == nil || !l.command {
		return ErrNativeClan
	}
	if err := l.guard(); err != nil {
		return err
	}
	if err := nativeAdminDeleteMetadataVisibility(l.ctx, l.conn, l.repository.Pool.Binding.Schema, tables); err != nil {
		return err
	}
	for _, table := range tables {
		var triggers, references int64
		if err := l.conn.QueryRowContext(l.ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?", table).Scan(&triggers); err != nil {
			return err
		}
		if err := l.conn.QueryRowContext(l.ctx, "SELECT COUNT(*) FROM information_schema.KEY_COLUMN_USAGE WHERE (TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND REFERENCED_TABLE_NAME IS NOT NULL) OR (REFERENCED_TABLE_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)", table, table).Scan(&references); err != nil {
			return err
		}
		if triggers != 0 || references != 0 {
			return ErrNativeClan
		}
	}
	for _, privilege := range privileges {
		if err := nativeRelationsPrivilege(l.ctx, l.conn, l.repository.Pool.Binding.Schema, privilege[0], privilege[1]); err != nil {
			return err
		}
	}
	return nil
}

func (l *NativeClanLease) exec(stage, query string, args ...any) (receipt NativeClanReceipt, err error) {
	receipt.Stage = stage
	if l == nil || !l.command {
		return receipt, ErrNativeClan
	}
	receipt.Attempted = true
	result, err := l.conn.ExecContext(l.ctx, query, args...)
	if err != nil {
		return receipt, err
	}
	receipt.Committed = true
	receipt.Affected, err = result.RowsAffected()
	return receipt, err
}

func (l *NativeClanLease) AddJoinRequest(site, user, clan int64, remark string, at time.Time) (receipt NativeClanReceipt, err error) {
	if site <= 0 || user <= 0 || !utf8.ValidString(remark) || at.IsZero() {
		return receipt, ErrNativeClan
	}
	for _, value := range []int64{site, user, clan} {
		if _, err = nativeClanInt32(value); err != nil {
			return receipt, err
		}
	}
	at, err = nativeMemberUASQLDateTime(at)
	if err != nil {
		return receipt, err
	}
	if err = l.commandGuard([]string{"wap_clan_request"}, [][2]string{{"wap_clan_request", "INSERT"}}); err != nil {
		return receipt, err
	}
	result, err := l.conn.ExecContext(l.ctx, "INSERT INTO `wap_clan_request` (`siteid`,`userid`,`doid`,`clan_id`,`request_state`,`request_message`,`request_time`,`request_type`,`HangBiaoShi`) VALUES (?,?,0,?,0,?,?,1,0)", site, user, clan, remark, at.In(legacy.Shanghai()))
	receipt.Stage, receipt.Attempted = "request insert", true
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
	columns := nativeClanRequestColumns[:10]
	rows, err := l.raw("wap_clan_request", columns, "`id`=?", "", []any{receipt.InsertID}, 1, 0)
	if err != nil || len(rows) != 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	want := map[int]string{0: strconv.FormatInt(receipt.InsertID, 10), 1: strconv.FormatInt(site, 10), 2: strconv.FormatInt(user, 10), 3: "0", 4: strconv.FormatInt(clan, 10), 5: "0", 6: remark, 8: "1", 9: "0"}
	for i, text := range want {
		if !rows[0][i].Valid || rows[0][i].String != text {
			return receipt, ErrNativeClan
		}
	}
	readTime, err := nativeClanDate(rows[0][7])
	if err != nil || !readTime.Equal(at) {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

// Delete all same-scope rows, as the original SQL does; duplicate memberships
// do not become a fabricated single-row DELETE or a transaction rollback.
func (l *NativeClanLease) QuitMember(site, user, clan int64) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"wap_clan_user"}, [][2]string{{"wap_clan_user", "DELETE"}}); err != nil {
		return receipt, err
	}
	receipt, err = l.exec("quit membership delete", "DELETE FROM `wap_clan_user` WHERE `userid`=? AND `clan_id`=? AND `siteid`=?", user, clan, site)
	if err != nil {
		return receipt, err
	}
	var remaining int64
	remaining, err = l.CountMember(site, user, clan)
	if err != nil || remaining != 0 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) QuitCounter(site, clan int64) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"wap_clan_list"}, [][2]string{{"wap_clan_list", "UPDATE"}}); err != nil {
		return receipt, err
	}
	var before sql.NullInt64
	err = l.conn.QueryRowContext(l.ctx, "SELECT `clan_memberCount` FROM `wap_clan_list` WHERE `id`=? AND `siteid`=?", clan, site).Scan(&before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return receipt, err
	}
	missing := errors.Is(err, sql.ErrNoRows)
	receipt, err = l.exec("quit counter decrement", "UPDATE `wap_clan_list` SET `clan_memberCount`=`clan_memberCount`-1 WHERE `id`=? AND `siteid`=?", clan, site)
	if err != nil {
		return receipt, err
	}
	if missing {
		if receipt.Affected != 0 {
			return receipt, ErrNativeClan
		}
		receipt.ReadBackVerified = true
		return receipt, nil
	}
	var after sql.NullInt64
	if err = l.conn.QueryRowContext(l.ctx, "SELECT `clan_memberCount` FROM `wap_clan_list` WHERE `id`=? AND `siteid`=?", clan, site).Scan(&after); err != nil {
		return receipt, err
	}
	if receipt.Affected != 1 || before.Valid != after.Valid || before.Valid && after.Int64 != before.Int64-1 {
		return receipt, ErrNativeClan
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) SetObservedMemberCount(site, clan, count int64) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"wap_clan_list"}, [][2]string{{"wap_clan_list", "UPDATE"}}); err != nil {
		return receipt, err
	}
	receipt, err = l.exec("first member page counter assignment", "UPDATE `wap_clan_list` SET `clan_memberCount`=? WHERE `siteid`=? AND `id`=?", count, site, clan)
	if err != nil {
		return receipt, err
	}
	var actual int64
	err = l.conn.QueryRowContext(l.ctx, "SELECT `clan_memberCount` FROM `wap_clan_list` WHERE `siteid`=? AND `id`=?", site, clan).Scan(&actual)
	if errors.Is(err, sql.ErrNoRows) && receipt.Affected == 0 {
		receipt.ReadBackVerified = true
		return receipt, nil
	}
	if err != nil || actual != count || receipt.Affected < 0 || receipt.Affected > 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) JoinMoney(site, user, amount int64, ip, clanName string) (receipts []NativeClanReceipt, err error) {
	return l.ChargeMoney(site, user, amount, ip, "\u52a0\u5165\u5bb6\u65cf", clanName)
}

func (l *NativeClanLease) ChargeMoney(site, user, amount int64, ip, action, remark string) (receipts []NativeClanReceipt, err error) {
	if amount <= 0 || !utf8.ValidString(ip) || !utf8.ValidString(remark) || action != "\u52a0\u5165\u5bb6\u65cf" && action != "\u521b\u5efa\u5bb6\u65cf" {
		return nil, ErrNativeClan
	}
	return l.clanMoneyChange(site, user, -amount, ip, action, remark)
}

func (l *NativeClanLease) RefundJoinMoney(site, user, amount int64, ip, clanName string) ([]NativeClanReceipt, error) {
	if amount <= 0 {
		return nil, ErrNativeClan
	}
	return l.clanMoneyChange(site, user, amount, ip, "\u52a0\u5165\u5bb6\u65cf", "\u5931\u8d25\u9000\u5e01,"+clanName)
}

func nativeClanBankLeft(value string, count int) string {
	text := legacy.TextFromString(value)
	if len(text) > count {
		text = text[:count]
	}
	return text.String()
}

func (l *NativeClanLease) clanMoneyChange(site, user, delta int64, ip, action, remark string) (receipts []NativeClanReceipt, err error) {
	if !utf8.ValidString(ip) || !utf8.ValidString(action) || !utf8.ValidString(remark) {
		return nil, ErrNativeClan
	}
	action, remark = nativeClanBankLeft(action, 10), nativeClanBankLeft(remark, 200)
	if err = l.commandGuard([]string{"user", "wap_banklog"}, [][2]string{{"user", "UPDATE"}, {"wap_banklog", "INSERT"}}); err != nil {
		return nil, err
	}
	for _, table := range []string{"user", "wap_banklog"} {
		var name, ddl string
		if err = l.conn.QueryRowContext(l.ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
			return nil, err
		}
		valid := name == table
		if table == "user" {
			valid = valid && registrationInsertDDLProven(table, strings.ReplaceAll(ddl, "\r\n", "\n"))
		} else {
			valid = valid && nativeBankLogDDLProven(strings.ReplaceAll(ddl, "\r\n", "\n"))
		}
		if !valid {
			return nil, ErrNativeClan
		}
	}
	var before sql.NullInt64
	if err = l.conn.QueryRowContext(l.ctx, "SELECT `money` FROM `user` WHERE `siteid`=? AND `userid`=?", site, user).Scan(&before); err != nil {
		return nil, err
	}
	receipt, err := l.exec("clan money adjustment", "UPDATE `user` SET `money`=`money`+? WHERE `siteid`=? AND `userid`=?", delta, site, user)
	receipts = append(receipts, receipt)
	if err != nil {
		return receipts, err
	}
	var after sql.NullInt64
	if err = l.conn.QueryRowContext(l.ctx, "SELECT `money` FROM `user` WHERE `siteid`=? AND `userid`=?", site, user).Scan(&after); err != nil {
		return receipts, err
	}
	if receipt.Affected != 1 || before.Valid != after.Valid || before.Valid && after.Int64 != before.Int64+delta {
		return receipts, ErrNativeClan
	}
	receipts[0].ReadBackVerified = true
	log := NativeClanReceipt{Stage: "joining bank log", Attempted: true}
	result, err := l.conn.ExecContext(l.ctx, nativeBankLogInsertSQL, site, user, action, strconv.FormatInt(delta, 10), site, "\u7cfb\u7edf", remark, ip, user, site)
	if err != nil {
		return append(receipts, log), err
	}
	log.Committed = true
	log.Affected, err = result.RowsAffected()
	if err != nil || log.Affected != 1 {
		return append(receipts, log), errors.Join(ErrNativeClan, err)
	}
	log.InsertID, err = result.LastInsertId()
	if err != nil || log.InsertID <= 0 {
		return append(receipts, log), errors.Join(ErrNativeClan, err)
	}
	var raw [12]sql.NullString
	dest := make([]any, len(raw))
	for i := range raw {
		dest[i] = &raw[i]
	}
	if err = nativeBankOneRow(l.ctx, l.conn, nativeBankLogReadSQL, []string{"id", "siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "log_time", "HangBiaoShi"}, dest, log.InsertID); err != nil {
		return append(receipts, log), err
	}
	want := map[int]string{0: strconv.FormatInt(log.InsertID, 10), 1: strconv.FormatInt(site, 10), 2: strconv.FormatInt(user, 10), 3: action, 4: strconv.FormatInt(delta, 10), 6: strconv.FormatInt(site, 10), 7: "\u7cfb\u7edf", 8: remark, 9: ip}
	for i, text := range want {
		if !raw[i].Valid || raw[i].String != text {
			return append(receipts, log), ErrNativeClan
		}
	}
	if raw[5].Valid != after.Valid || after.Valid && raw[5].String != strconv.FormatInt(after.Int64, 10) || !raw[10].Valid || raw[11].Valid {
		return append(receipts, log), ErrNativeClan
	}
	log.ReadBackVerified = true
	return append(receipts, log), nil
}

func NativeClanReceiptsVerified(receipts []NativeClanReceipt) bool {
	return len(receipts) > 0 && !slices.ContainsFunc(receipts, func(r NativeClanReceipt) bool { return !r.Attempted || !r.Committed || !r.ReadBackVerified })
}
