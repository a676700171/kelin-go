package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeMemberBankConflict = errors.New("native member bank snapshot changed or is ambiguous")

type NativeMemberBankInterestRepository struct {
	DB      *sql.DB
	Timeout time.Duration
}

const nativeBankLogDDL = "CREATE TABLE `wap_banklog` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `userid` bigint NOT NULL,\n" +
	"  `actionName` varchar(10) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `money` varchar(20) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `leftMoney` varchar(20) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `opera_userid` bigint DEFAULT NULL,\n" +
	"  `opera_nickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `remark` varchar(200) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `ip` varchar(30) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `addtime` datetime(3) NOT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`),\n" +
	"  KEY `PK_addtime` (`addtime`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func nativeBankLogDDLProven(ddl string) bool {
	for _, typ := range []string{"varchar(10)", "varchar(20)", "varchar(50)", "varchar(200)", "varchar(30)"} {
		ddl = strings.ReplaceAll(ddl, typ+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", typ+" COLLATE utf8mb4_bin")
	}
	lines := strings.Split(ddl, "\n")
	last := len(lines) - 1
	if lines[last] == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC" {
		lines[last] = ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	} else {
		lines[last] = visitWriteDDLIdentityLine(lines[last])
	}
	return strings.Join(lines, "\n") == nativeBankLogDDL
}

const nativeBankSnapshotSQL = "SELECT `userid`,`siteid`,`myBankMoney`,DATEDIFF(CURRENT_DATE(),`myBankTime`) AS `days` FROM `user` WHERE `siteid`=? AND `userid`=?"

var nativeBankTargetTimeSQL = "SELECT CAST(CAST(TIMESTAMPADD(DAY,-?," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ") AS DATETIME(3)) AS CHAR) AS `target_time`"

const nativeBankUpdateSQL = "UPDATE `user` SET `myBankMoney`=?,`myBankTime`=? WHERE `siteid`=? AND `userid`=?"
const nativeBankBalanceReadSQL = "SELECT `userid`,`siteid`,`myBankMoney`,CAST(`myBankTime` AS CHAR) AS `bank_time` FROM `user` WHERE `siteid`=? AND `userid`=?"

var nativeBankLogInsertSQL = "INSERT INTO `wap_banklog` (`siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,`addtime`,`HangBiaoShi`) SELECT ?,?,?,?,`money`,?,?,?,?," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",NULL FROM `user` WHERE `userid`=? AND `siteid`=?"

const nativeBankLogReadSQL = "SELECT `id`,`siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,CAST(`addtime` AS CHAR) AS `log_time`,`HangBiaoShi` FROM `wap_banklog` WHERE `id`=?"

var nativeBankMessageInsertSQL = "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`,`addtime`) VALUES (?,?,?,?,?,?,1," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ")"

const nativeBankMessageReadSQL = "SELECT `id`,`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`tonickname`,`isnew`,`issystem`,CAST(`addtime` AS CHAR) AS `message_time`,`HangBiaoShi` FROM `wap_message` WHERE `id`=?"

type nativeMemberBankOperation struct {
	conn   *sql.Conn
	ctx    context.Context
	cancel context.CancelFunc
	plan   auth.NativeMemberBankPlan
	phase  int
}

var _ auth.NativeMemberBankStore = NativeMemberBankInterestRepository{}

func nativeBankText(value legacy.Text) string { return value.String() }

func nativeBankWellFormed(value legacy.Text) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0xd800 && value[i] <= 0xdbff {
			i++
			if i == len(value) || value[i] < 0xdc00 || value[i] > 0xdfff {
				return false
			}
		} else if value[i] >= 0xdc00 && value[i] <= 0xdfff {
			return false
		}
	}
	return true
}

func (r NativeMemberBankInterestRepository) OpenBankInterest(ctx context.Context, plan auth.NativeMemberBankPlan) (auth.NativeMemberBankOperation, error) {
	expected, err := auth.PlanNativeMemberBankInterest(plan.Input)
	if err != nil || expected.Months == 0 || expected.Rate != plan.Rate || expected.Months != plan.Months || expected.Remainder != plan.Remainder || expected.Interest != plan.Interest || expected.Balance != plan.Balance ||
		r.DB == nil || r.Timeout < 0 || !nativeBankWellFormed(plan.Input.SiteNickname) || !nativeBankWellFormed(plan.Input.IP) || len(plan.Input.SiteNickname) > 50 || len(plan.Input.IP) > 30 {
		return nil, auth.ErrNativeMemberBankDependencies
	}
	timeout := r.Timeout
	if timeout == 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	op := &nativeMemberBankOperation{conn: conn, ctx: ctx, cancel: cancel, plan: expected}
	fail := func(err error) (auth.NativeMemberBankOperation, error) { _ = op.Close(); return nil, err }
	if err := guardWAPVisitWrite(ctx, conn, "user", adminSiteSettingsDDLProven); err != nil {
		return fail(err)
	}
	if err := checkMyBankCandidatePrivilege(ctx, conn, "user", "UPDATE"); err != nil {
		return fail(err)
	}
	if plan.Input.BankMoney != 0 {
		if err := guardWAPVisitWrite(ctx, conn, "wap_banklog", nativeBankLogDDLProven); err != nil {
			return fail(err)
		}
		if err := checkMyBankCandidatePrivilege(ctx, conn, "wap_banklog", "INSERT"); err != nil {
			return fail(err)
		}
		if err := guardWAPVisitWrite(ctx, conn, "wap_message", bookReplyMessageDDLProven); err != nil {
			return fail(err)
		}
		if err := checkMyBankCandidatePrivilege(ctx, conn, "wap_message", "INSERT"); err != nil {
			return fail(err)
		}
	}
	var cells [4]sql.NullInt64
	if err := nativeBankOneRow(ctx, conn, nativeBankSnapshotSQL, []string{"userid", "siteid", "myBankMoney", "days"}, []any{&cells[0], &cells[1], &cells[2], &cells[3]}, plan.Input.SiteID, plan.Input.UserID); err != nil {
		return fail(err)
	}
	for _, cell := range cells {
		if !cell.Valid {
			return fail(ErrNativeMemberBankConflict)
		}
	}
	if cells[0].Int64 != plan.Input.UserID || cells[1].Int64 != plan.Input.SiteID || cells[2].Int64 != plan.Input.BankMoney || cells[3].Int64 != plan.Input.Days {
		return fail(ErrNativeMemberBankConflict)
	}
	return op, nil
}

func nativeBankOneRow(ctx context.Context, conn *sql.Conn, query string, columns []string, dest []any, args ...any) error {
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return err
	}
	if !slices.Equal(names, columns) {
		return auth.ErrNativeMemberBankDependencies
	}
	if !rows.Next() {
		if rows.Err() != nil {
			return rows.Err()
		}
		return ErrNativeMemberBankConflict
	}
	if err := rows.Scan(dest...); err != nil {
		return err
	}
	if rows.Next() {
		return ErrNativeMemberBankConflict
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return rows.Close()
}

func (o *nativeMemberBankOperation) take(ctx context.Context, phase int) error {
	if o == nil || o.conn == nil || o.phase != phase {
		return auth.ErrNativeMemberBankUnconfirmed
	}
	o.phase = -1 // An attempted operation, even an uncertain one, cannot be replayed.
	return ctx.Err()
}

func (o *nativeMemberBankOperation) commandContext(ctx context.Context) (context.Context, context.CancelFunc) {
	command, cancel := context.WithCancel(o.ctx)
	stop := context.AfterFunc(ctx, cancel)
	return command, func() { stop(); cancel() }
}

func (o *nativeMemberBankOperation) UpdateBalance(ctx context.Context) (receipt auth.NativeMemberBankReceipt, err error) {
	if err := o.take(ctx, 0); err != nil {
		return receipt, err
	}
	command, cancel := o.commandContext(ctx)
	defer cancel()
	var target sql.NullString
	if err := nativeBankOneRow(command, o.conn, nativeBankTargetTimeSQL, []string{"target_time"}, []any{&target}, o.plan.Remainder); err != nil {
		return receipt, err
	}
	if !target.Valid {
		return receipt, auth.ErrNativeMemberBankDependencies
	}
	receipt.Attempted = true
	result, err := o.conn.ExecContext(command, nativeBankUpdateSQL, o.plan.Balance, target.String, o.plan.Input.SiteID, o.plan.Input.UserID)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected < 0 || receipt.Affected > 1 {
		if err == nil {
			err = ErrNativeMemberBankConflict
		}
		return receipt, err
	}
	var user, site, balance sql.NullInt64
	var when sql.NullString
	if err := nativeBankOneRow(command, o.conn, nativeBankBalanceReadSQL, []string{"userid", "siteid", "myBankMoney", "bank_time"}, []any{&user, &site, &balance, &when}, o.plan.Input.SiteID, o.plan.Input.UserID); err != nil {
		return receipt, err
	}
	if !user.Valid || !site.Valid || !balance.Valid || !when.Valid || user.Int64 != o.plan.Input.UserID || site.Int64 != o.plan.Input.SiteID || balance.Int64 != o.plan.Balance || when.String != target.String {
		return receipt, auth.ErrNativeMemberBankUnconfirmed
	}
	receipt.Confirmed, o.phase = true, 1
	return receipt, nil
}

func (o *nativeMemberBankOperation) InsertInterestLog(ctx context.Context) (receipt auth.NativeMemberBankReceipt, err error) {
	if err := o.take(ctx, 1); err != nil {
		return receipt, err
	}
	if o.plan.Input.BankMoney == 0 {
		return receipt, auth.ErrNativeMemberBankDependencies
	}
	command, cancel := o.commandContext(ctx)
	defer cancel()
	i := o.plan.Input
	money := strconv.FormatInt(o.plan.Interest, 10)
	action, operator, remark := "\u94f6\u884c\u5229\u606f", "\u7cfb\u7edf", "\u94f6\u884c\u6708\u7ed3\u606f"
	receipt.Attempted = true
	result, err := o.conn.ExecContext(command, nativeBankLogInsertSQL, i.SiteID, i.UserID, action, money, i.SiteID, operator, remark, nativeBankText(i.IP), i.UserID, i.SiteID)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		if err == nil {
			err = auth.ErrNativeMemberBankUnconfirmed
		}
		return receipt, err
	}
	receipt.InsertID, err = result.LastInsertId()
	if err != nil || receipt.InsertID <= 0 {
		if err == nil {
			err = auth.ErrNativeMemberBankUnconfirmed
		}
		return receipt, err
	}
	var row [12]sql.NullString
	dest := make([]any, len(row))
	for n := range row {
		dest[n] = &row[n]
	}
	if err := nativeBankOneRow(command, o.conn, nativeBankLogReadSQL, []string{"id", "siteid", "userid", "actionName", "money", "leftMoney", "opera_userid", "opera_nickname", "remark", "ip", "log_time", "HangBiaoShi"}, dest, receipt.InsertID); err != nil {
		return receipt, err
	}
	want := map[int]string{0: strconv.FormatInt(receipt.InsertID, 10), 1: strconv.FormatInt(i.SiteID, 10), 2: strconv.FormatInt(i.UserID, 10), 3: action, 4: money, 6: strconv.FormatInt(i.SiteID, 10), 7: operator, 8: remark, 9: nativeBankText(i.IP)}
	for n, value := range want {
		if !row[n].Valid || row[n].String != value {
			return receipt, auth.ErrNativeMemberBankUnconfirmed
		}
	}
	if !row[10].Valid || row[11].Valid {
		return receipt, auth.ErrNativeMemberBankUnconfirmed
	}
	if row[5].Valid {
		if _, err := strconv.ParseInt(row[5].String, 10, 64); err != nil {
			return receipt, err
		}
	}
	receipt.LeftMoney, receipt.LeftMoneyValid = row[5].String, row[5].Valid
	receipt.Confirmed, o.phase = true, 2
	return receipt, nil
}

func (o *nativeMemberBankOperation) InsertInterestMessage(ctx context.Context, title, content legacy.Text) (receipt auth.NativeMemberBankReceipt, err error) {
	if err := o.take(ctx, 2); err != nil {
		return receipt, err
	}
	if !nativeBankWellFormed(title) || !nativeBankWellFormed(content) {
		return receipt, auth.ErrNativeMemberBankDependencies
	}
	command, cancel := o.commandContext(ctx)
	defer cancel()
	i := o.plan.Input
	receipt.Attempted = true
	result, err := o.conn.ExecContext(command, nativeBankMessageInsertSQL, i.SiteID, i.SiteID, nativeBankText(i.SiteNickname), title.String(), content.String(), i.UserID)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected != 1 {
		if err == nil {
			err = auth.ErrNativeMemberBankUnconfirmed
		}
		return receipt, err
	}
	receipt.InsertID, err = result.LastInsertId()
	if err != nil || receipt.InsertID <= 0 {
		if err == nil {
			err = auth.ErrNativeMemberBankUnconfirmed
		}
		return receipt, err
	}
	var row [12]sql.NullString
	dest := make([]any, len(row))
	for n := range row {
		dest[n] = &row[n]
	}
	if err := nativeBankOneRow(command, o.conn, nativeBankMessageReadSQL, []string{"id", "siteid", "userid", "nickname", "title", "content", "touserid", "tonickname", "isnew", "issystem", "message_time", "HangBiaoShi"}, dest, receipt.InsertID); err != nil {
		return receipt, err
	}
	want := map[int]string{0: strconv.FormatInt(receipt.InsertID, 10), 1: strconv.FormatInt(i.SiteID, 10), 2: strconv.FormatInt(i.SiteID, 10), 3: nativeBankText(i.SiteNickname), 4: title.String(), 5: content.String(), 6: strconv.FormatInt(i.UserID, 10), 8: "1", 9: "1"}
	for n, value := range want {
		if !row[n].Valid || row[n].String != value {
			return receipt, auth.ErrNativeMemberBankUnconfirmed
		}
	}
	if row[7].Valid || !row[10].Valid || row[11].Valid {
		return receipt, auth.ErrNativeMemberBankUnconfirmed
	}
	receipt.Confirmed, o.phase = true, 3
	return receipt, nil
}

func (o *nativeMemberBankOperation) Close() error {
	if o == nil {
		return nil
	}
	if o.cancel != nil {
		defer o.cancel()
	}
	if o.conn == nil {
		return nil
	}
	err := o.conn.Close()
	o.conn = nil
	return err
}
