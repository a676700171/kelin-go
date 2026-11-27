package repository

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

// Extra objects are admitted only by their complete actual captured DDL pins.
// The predecessor's six-object guard is not relaxed or replaced.
func (l *NativeClanLease) remainingObject(name string) error {
	if l == nil {
		return ErrNativeClan
	}
	pin, ok := l.repository.Schema.Objects[name]
	if !ok || pin == ([32]byte{}) {
		return ErrNativeClan
	}
	rows, err := l.conn.QueryContext(l.ctx, "SHOW CREATE TABLE `"+name+"`")
	if err != nil {
		return err
	}
	columns, err := rows.Columns()
	if err != nil || len(columns) < 2 || !rows.Next() {
		return errors.Join(ErrNativeClan, err, rows.Err(), rows.Close())
	}
	cells := make([]sql.NullString, len(columns))
	args := make([]any, len(cells))
	for i := range cells {
		args[i] = &cells[i]
	}
	err = rows.Scan(args...)
	more := rows.Next()
	err = errors.Join(err, rows.Err(), rows.Close())
	if err != nil {
		return err
	}
	if more || !cells[0].Valid || cells[0].String != name || !cells[1].Valid || NativeClanSchemaDigest(cells[1].String) != pin {
		return ErrNativeClan
	}
	return nil
}

// Original purchases/arena/attack use GetModel(siteid/userid), with no clan_id
// and no ORDER BY. Do not replace that winner with a scoped view member.
func (l *NativeClanLease) AnyBaseMember(site, user int64) (*NativeClanMember, error) {
	rows, err := l.raw("wap_clan_user", nativeClanMemberColumns[:11], "`siteid`=? AND `userid`=?", "", []any{site, user}, 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var raw [16]sql.NullString
	copy(raw[:], rows[0])
	m, err := nativeClanMemberModel(raw)
	return &m, err
}

// userActionTime(...,"ss") keeps the original unordered TOP1 and second
// boundary DATEDIFF semantics. Missing row is zero, not an unlimited elapsed.
func (l *NativeClanLease) ActionSeconds(site, user int64, ip string) (int64, error) {
	if err := l.remainingObject("fcount"); err != nil {
		return 0, err
	}
	clock := visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")
	query := "SELECT TIMESTAMPDIFF(SECOND,DATE_FORMAT(`ftime`,'%Y-%m-%d %H:%i:%s'),DATE_FORMAT(" + clock + ",'%Y-%m-%d %H:%i:%s')) FROM `fcount` WHERE `fip`=? AND `fuserid`=? AND `userid`=? LIMIT 1"
	var value sql.NullString
	err := l.conn.QueryRowContext(l.ctx, query, ip, site, user).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !value.Valid || value.String == "" {
		return 0, legacy.ErrCLRNullString
	}
	parsed, err := legacy.ParseCLRInt32(legacy.TextFromString(value.String))
	return int64(parsed), err
}

func (l *NativeClanLease) purchaseUserDDL() error {
	var name, ddl string
	if err := l.conn.QueryRowContext(l.ctx, "SHOW CREATE TABLE `user`").Scan(&name, &ddl); err != nil {
		return err
	}
	if name != "user" || !registrationInsertDDLProven(name, strings.ReplaceAll(ddl, "\r\n", "\n")) {
		return ErrNativeClan
	}
	return nil
}

// Kept separate from bank-log insertion so power UPDATE stays between them.
func (l *NativeClanLease) ChangePurchaseMoney(site, user, delta int64) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"user"}, [][2]string{{"user", "UPDATE"}}); err != nil {
		return receipt, err
	}
	if err = l.purchaseUserDDL(); err != nil {
		return receipt, err
	}
	var before sql.NullInt64
	if err = l.conn.QueryRowContext(l.ctx, "SELECT `money` FROM `user` WHERE `siteid`=? AND `userid`=?", site, user).Scan(&before); err != nil {
		return receipt, err
	}
	receipt, err = l.exec("purchase user money adjustment", "UPDATE `user` SET `money`=`money`+? WHERE `siteid`=? AND `userid`=?", delta, site, user)
	if err != nil {
		return receipt, err
	}
	var after sql.NullInt64
	if err = l.conn.QueryRowContext(l.ctx, "SELECT `money` FROM `user` WHERE `siteid`=? AND `userid`=?", site, user).Scan(&after); err != nil {
		return receipt, err
	}
	if receipt.Affected != 1 || before.Valid != after.Valid || before.Valid && after.Int64 != before.Int64+delta {
		return receipt, ErrNativeClan
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (l *NativeClanLease) addPurchasePower(site, target, delta int64, byClan bool) (receipt NativeClanReceipt, err error) {
	if err = l.commandGuard([]string{"wap_clan_user"}, [][2]string{{"wap_clan_user", "UPDATE"}}); err != nil {
		return receipt, err
	}
	column := "userid"
	if byClan {
		column = "clan_id"
	}
	where := "`siteid`=? AND `" + column + "`=?"
	args := []any{site, target}
	columns := []string{"id", "power"}
	before, err := l.raw("wap_clan_user", columns, where, "", args, 0, 0)
	if err != nil {
		return receipt, err
	}
	receipt, err = l.exec("purchase all matching memberships power", "UPDATE `wap_clan_user` SET `power`=`power`+? WHERE "+where, delta, site, target)
	if err != nil {
		return receipt, err
	}
	after, err := l.raw("wap_clan_user", columns, where, "", args, 0, 0)
	if err != nil {
		return receipt, err
	}
	if len(after) != len(before) || receipt.Affected < 0 || receipt.Affected > int64(len(before)) {
		return receipt, ErrNativeClan
	}
	for _, row := range before {
		found := false
		for _, actual := range after {
			if row[0] == actual[0] {
				if row[1].Valid != actual[1].Valid {
					return receipt, ErrNativeClan
				}
				if row[1].Valid {
					old, e := nativeClanNumber(row[1])
					if e != nil {
						return receipt, e
					}
					value, e := nativeClanNumber(actual[1])
					if e != nil || value != old+delta {
						return receipt, errors.Join(ErrNativeClan, e)
					}
				}
				found = true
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

func (l *NativeClanLease) AddPurchasePowerForUser(site, user, delta int64) (NativeClanReceipt, error) {
	return l.addPurchasePower(site, user, delta, false)
}
func (l *NativeClanLease) AddPurchasePowerForClan(site, clan, delta int64) (NativeClanReceipt, error) {
	return l.addPurchasePower(site, clan, delta, true)
}

// SaveBankLog's actor is explicit: purchases use current userid/nickname, while
// rob uses siteid/system message. No shared joining SYSTEM actor substitution.
func (l *NativeClanLease) RemainingBankLog(site, user int64, action, money string, actor int64, nickname, remark, ip string) (receipt NativeClanReceipt, err error) {
	for _, value := range []string{action, money, nickname, remark, ip} {
		if !utf8.ValidString(value) {
			return receipt, ErrNativeClan
		}
	}
	if err = l.commandGuard([]string{"wap_banklog"}, [][2]string{{"wap_banklog", "INSERT"}}); err != nil {
		return receipt, err
	}
	if err = l.purchaseUserDDL(); err != nil {
		return receipt, err
	}
	var name, ddl string
	if err = l.conn.QueryRowContext(l.ctx, "SHOW CREATE TABLE `wap_banklog`").Scan(&name, &ddl); err != nil {
		return receipt, err
	}
	if name != "wap_banklog" || !nativeBankLogDDLProven(strings.ReplaceAll(ddl, "\r\n", "\n")) {
		return receipt, ErrNativeClan
	}
	action, remark = nativeClanBankLeft(action, 10), nativeClanBankLeft(remark, 200)
	receipt.Stage, receipt.Attempted = "remaining original bank log", true
	result, err := l.conn.ExecContext(l.ctx, nativeBankLogInsertSQL, site, user, action, money, actor, nickname, remark, ip, user, site)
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
	var raw [12]sql.NullString
	dest := make([]any, len(raw))
	for i := range raw {
		dest[i] = &raw[i]
	}
	if err = nativeBankOneRow(l.ctx, l.conn, nativeBankLogReadSQL, []string{"id", "siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "log_time", "HangBiaoShi"}, dest, receipt.InsertID); err != nil {
		return receipt, err
	}
	want := map[int]string{0: strconv.FormatInt(receipt.InsertID, 10), 1: strconv.FormatInt(site, 10), 2: strconv.FormatInt(user, 10), 3: action, 4: money, 6: strconv.FormatInt(actor, 10), 7: nickname, 8: remark, 9: ip}
	for i, value := range want {
		if !raw[i].Valid || raw[i].String != value {
			return receipt, ErrNativeClan
		}
	}
	var balance sql.NullString
	if err = l.conn.QueryRowContext(l.ctx, "SELECT CAST(`money` AS BINARY) FROM `user` WHERE `siteid`=? AND `userid`=?", site, user).Scan(&balance); err != nil {
		return receipt, err
	}
	if raw[5] != balance || !raw[10].Valid || raw[11].Valid {
		return receipt, ErrNativeClan
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}
