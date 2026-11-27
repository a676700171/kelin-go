package repository

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

const nativeClanDissolveMessageSQL = "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`) SELECT ?,?,'\u7cfb\u7edf',?,?,`userid`,1 FROM `wap_clan_user` WHERE `siteid`=? AND `id`=?"

// The source selects membership.id=family ID, NOT membership.clan_id. Keep
// this odd target, its zero-row outcome and the omitted message fields intact.
func (l *NativeClanLease) DissolveNotice(site, clan int64, title, content string) (receipt NativeClanReceipt, err error) {
	if !utf8.ValidString(title) || !utf8.ValidString(content) {
		return receipt, ErrNativeClan
	}
	if err = l.commandGuard([]string{"wap_message", "wap_clan_user"}, [][2]string{{"wap_message", "INSERT"}, {"wap_clan_user", "SELECT"}}); err != nil {
		return receipt, err
	}
	var table, ddl string
	if err = l.conn.QueryRowContext(l.ctx, "SHOW CREATE TABLE `wap_message`").Scan(&table, &ddl); err != nil {
		return receipt, err
	}
	if table != "wap_message" || !nativeMessageDDLProven(strings.ReplaceAll(ddl, "\r\n", "\n")) {
		return receipt, ErrNativeClan
	}
	targets, err := l.raw("wap_clan_user", []string{"userid"}, "`siteid`=? AND `id`=?", "", []any{site, clan}, 1, 0)
	if err != nil {
		return receipt, err
	}
	receipt.Stage, receipt.Attempted = "dissolve inline membership-id notice", true
	result, err := l.conn.ExecContext(l.ctx, nativeClanDissolveMessageSQL, site, site, title, content, site, clan)
	if err != nil {
		return receipt, err
	}
	receipt.Committed = true
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != int64(len(targets)) {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	if len(targets) == 0 {
		receipt.ReadBackVerified = true
		return receipt, nil
	}
	receipt.InsertID, err = result.LastInsertId()
	if err != nil || receipt.InsertID <= 0 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	columns := []string{"id", "siteid", "userid", "nickname", "title", "content", "touserid", "tonickname", "isnew", "issystem", "addtime", "HangBiaoShi"}
	rows, err := l.raw("wap_message", columns, "`id`=?", "", []any{receipt.InsertID}, 1, 0)
	if err != nil || len(rows) != 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	want := map[int]string{0: strconv.FormatInt(receipt.InsertID, 10), 1: strconv.FormatInt(site, 10), 2: strconv.FormatInt(site, 10), 3: "\u7cfb\u7edf", 4: title, 5: content, 8: "1", 9: "1"}
	for i, text := range want {
		if !rows[0][i].Valid || rows[0][i].String != text {
			return receipt, ErrNativeClan
		}
	}
	if rows[0][6] != targets[0][0] || rows[0][7].Valid || rows[0][10].Valid || rows[0][11].Valid {
		return receipt, ErrNativeClan
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) DeleteClanMembers(site, clan int64) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"wap_clan_user"}, [][2]string{{"wap_clan_user", "DELETE"}}); err != nil {
		return receipt, err
	}
	receipt, err = l.exec("dissolve family memberships deletion", "DELETE FROM `wap_clan_user` WHERE `clan_id`=? AND `siteid`=?", clan, site)
	if err != nil {
		return receipt, err
	}
	remaining, err := l.CountMembers(site, clan)
	if err != nil || remaining != 0 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) DeleteClan(site, clan int64) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"wap_clan_list"}, [][2]string{{"wap_clan_list", "DELETE"}}); err != nil {
		return receipt, err
	}
	receipt, err = l.exec("dissolve family deletion", "DELETE FROM `wap_clan_list` WHERE `id`=? AND `siteid`=?", clan, site)
	if err != nil {
		return receipt, err
	}
	remaining, err := l.count("wap_clan_list", "`id`=? AND `siteid`=?", clan, site)
	if err != nil || remaining != 0 || receipt.Affected < 0 || receipt.Affected > 1 {
		return receipt, errors.Join(ErrNativeClan, err)
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) DissolveClan(site, clan int64, title, content string) (receipts []NativeClanReceipt, err error) {
	receipt, err := l.DissolveNotice(site, clan, title, content)
	receipts = append(receipts, receipt)
	if err != nil {
		return receipts, err
	}
	receipt, err = l.DeleteClanMembers(site, clan)
	receipts = append(receipts, receipt)
	if err != nil {
		return receipts, err
	}
	receipt, err = l.DeleteClan(site, clan)
	receipts = append(receipts, receipt)
	return receipts, err
}

func (l *NativeClanLease) ChargeTransfer(site, user, amount int64, ip string) ([]NativeClanReceipt, error) {
	if amount <= 0 {
		return nil, ErrNativeClan
	}
	return l.clanMoneyChange(site, user, -amount, ip, "\u8f6c\u8ba9\u5bb6\u65cf", "\u8f6c\u8ba9\u5bb6\u65cf")
}
