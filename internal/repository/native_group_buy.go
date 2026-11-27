package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeGroupBuyRepository struct {
	Pool NativeAdminDirectPool
	// Reuse the actual qualified existing action-time reader and its complete
	// mapping, rather than inventing a second time/counter implementation.
	Elapsed NativeForumReplyRepository
}

var _ auth.NativeGroupBuyStore = NativeGroupBuyRepository{}

func (r NativeGroupBuyRepository) GroupBuyElapsed(ctx context.Context, owner *auth.NativeMemberRelationOwner, ip string) (int64, error) {
	site, user, err := owner.IDs()
	if err != nil || r.Pool.Binding != r.Elapsed.Pool.Binding || r.Pool.ReadDB != r.Elapsed.Pool.ReadDB || r.Pool.CommandDB != r.Elapsed.Pool.CommandDB {
		return 0, auth.ErrNativeGroupBuy
	}
	return r.Elapsed.ReplyElapsed(ctx, site, user, ip)
}

func (r NativeGroupBuyRepository) ReadGroupBuyIdentity(ctx context.Context, id int64) (out *auth.WAPSmallTypeModel, err error) {
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err = guardSmallTypeListRead(ctx, conn); err != nil {
		return nil, err
	}
	// Original GetModel is keyed by global id, not a guessed site/card filter.
	rows, err := conn.QueryContext(ctx, smallTypeGetModelSQL, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		if out != nil {
			return nil, auth.ErrNativeGroupBuy
		}
		v := auth.WAPSmallTypeModel{}
		var name, kind string
		if err = rows.Scan(&v.ID, &v.SiteID, &name, &v.Maker, &v.Rank, &kind); err != nil {
			return nil, err
		}
		v.SubclassName, v.SysType = legacy.TextFromString(name), legacy.TextFromString(kind)
		out = &v
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

type nativeGroupBuyUserState struct {
	RMB, EndTime string
	Identity     int64
}

func nativeGroupBuyReadUser(ctx context.Context, conn *sql.Conn, site, user int64) (out *nativeGroupBuyUserState, err error) {
	rows, err := conn.QueryContext(ctx, "SELECT `RMB`,`SessionTimeout`,DATE_FORMAT(`endTime`,'%Y-%m-%d %H:%i:%s') FROM `user` WHERE `siteid`=? AND `userid`=?", site, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		if out != nil {
			return nil, auth.ErrNativeGroupBuy
		}
		v := nativeGroupBuyUserState{}
		if err = rows.Scan(&v.RMB, &v.Identity, &v.EndTime); err != nil {
			return nil, err
		}
		out = &v
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func nativeGroupBuyUpdatePlan(source legacy.Text, site, user int64) (userVisitWritePlan, error) {
	plan, err := planWAPToGroupBuyWrite(source)
	if err != nil {
		return plan, err
	}
	if plan.insert || plan.table != "user" || len(plan.args) != 6 || fmt.Sprint(plan.args[4]) != strconv.FormatInt(site, 10) || fmt.Sprint(plan.args[5]) != strconv.FormatInt(user, 10) {
		return userVisitWritePlan{}, auth.ErrNativeGroupBuy
	}
	amount, err := strconv.ParseInt(fmt.Sprint(plan.args[0]), 10, 64)
	if err != nil || amount < 1 || fmt.Sprint(plan.args[0]) != fmt.Sprint(plan.args[1]) {
		return userVisitWritePlan{}, auth.ErrNativeGroupBuy
	}
	return plan, nil
}

func (r NativeGroupBuyRepository) UpdateGroupBuyIdentity(ctx context.Context, owner *auth.NativeMemberRelationOwner, source legacy.Text) (receipt auth.NativeGroupBuyReceipt, err error) {
	receipt.Stage = "identity update"
	site, user, err := owner.IDs()
	if err != nil {
		return receipt, err
	}
	plan, err := nativeGroupBuyUpdatePlan(source, site, user)
	if err != nil {
		return receipt, err
	}
	conn, ctx, cancel, err := r.Pool.OpenCommand(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return receipt, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	guard := NativeMemberRelationsRepository{Pool: r.Pool}
	if err = guard.guard(ctx, conn, "user", "UPDATE"); err != nil {
		return receipt, err
	}
	if err = guardWAPBookViewPurchaseRMBWrite(ctx, conn); err != nil {
		return receipt, err
	}
	before, err := nativeGroupBuyReadUser(ctx, conn, site, user)
	if err != nil {
		return receipt, err
	}
	// Deliberately separate autocommit statements. The latest original retains
	// this debit/identity if SaveRMBLog or Visit subsequently fails.
	receipt.Attempted = true
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return receipt, err
	}
	receipt.Committed = true
	receipt.Rows, err = result.RowsAffected()
	if err != nil {
		return receipt, err
	}
	after, err := nativeGroupBuyReadUser(ctx, conn, site, user)
	if err != nil {
		return receipt, err
	}
	if before == nil && after == nil && receipt.Rows == 0 {
		receipt.ReadBackVerified = true
		return receipt, nil
	}
	if before == nil || after == nil || receipt.Rows != 1 {
		return receipt, auth.ErrNativeGroupBuy
	}
	b, ok := new(big.Rat).SetString(before.RMB)
	a, ok2 := new(big.Rat).SetString(fmt.Sprint(plan.args[0]))
	got, ok3 := new(big.Rat).SetString(after.RMB)
	if !ok || !ok2 || !ok3 || b.Sub(b, a).Cmp(got) != 0 || strconv.FormatInt(after.Identity, 10) != fmt.Sprint(plan.args[2]) || after.EndTime != fmt.Sprint(plan.args[3]) {
		return receipt, auth.ErrNativeGroupBuy
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (r NativeGroupBuyRepository) guardGroupBuyOrder(ctx context.Context, conn *sql.Conn) error {
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `chinabank_wap_order`").Scan(&name, &ddl); err != nil {
		return err
	}
	if name != "chinabank_wap_order" || !nativeGroupBuyOrderDDLMatches(ddl) {
		return auth.ErrNativeGroupBuy
	}
	if err := nativeRelationsPrivilege(ctx, conn, r.Pool.Binding.Schema, "chinabank_wap_order", "INSERT"); err != nil {
		return err
	}
	var packet, increment, offset int64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset").Scan(&packet, &increment, &offset); err != nil {
		return err
	}
	if packet <= 4096 || increment != 1 || offset != 1 {
		return auth.ErrNativeGroupBuy
	}
	var effects int64
	q := "SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA=? AND EVENT_OBJECT_TABLE=?) + (SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=? AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=? AND REFERENCED_TABLE_NAME=?))"
	if err := conn.QueryRowContext(ctx, q, r.Pool.Binding.Schema, name, r.Pool.Binding.Schema, name, r.Pool.Binding.Schema, name).Scan(&effects); err != nil {
		return err
	}
	if effects != 0 {
		return auth.ErrNativeGroupBuy
	}
	return nil
}

var nativeGroupBuyLogInsert = "INSERT INTO `chinabank_wap_order` (`siteid`,`userid`,`orderID`,`Amount`,`cardNO`,`cardPwd`,`FrpID`,`Code`,`CodeInfo`,`addtime`,`bankType`,`HangBiaoShi`,`leftmoney`,`opera_userid`,`opera_nickname`,`IP`) SELECT ?,?, ?,CAST(? AS DECIMAL(19,4)),'','','','1',?," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",-2,NULL,CAST(`RMB` AS DECIMAL(19,4)),?,?,? FROM `user` WHERE `userid`=? AND `siteid`=?"

// Latest PageWap.SaveRMBLog uses INSERT SELECT over the post-debit user. It is
// neither the old thirteen-column VALUES log nor a provider payment/order.
func (r NativeGroupBuyRepository) SaveGroupBuyRMBLog(ctx context.Context, owner *auth.NativeMemberRelationOwner, in auth.NativeGroupBuyLog) (receipt auth.NativeGroupBuyReceipt, err error) {
	receipt.Stage = "RMB log"
	site, user, err := owner.IDs()
	if err != nil || in.Amount < 1 || in.OrderID == "" || len(in.OrderID) > 50 {
		return receipt, auth.ErrNativeGroupBuy
	}
	conn, ctx, cancel, err := r.Pool.OpenCommand(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return receipt, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	guard := NativeMemberRelationsRepository{Pool: r.Pool}
	if err = guard.guard(ctx, conn, "user", ""); err != nil {
		return receipt, err
	}
	if err = r.guardGroupBuyOrder(ctx, conn); err != nil {
		return receipt, err
	}
	before, err := nativeGroupBuyReadUser(ctx, conn, site, user)
	if err != nil {
		return receipt, err
	}
	remark := fmt.Sprintf("\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b[%d]", in.GroupID)
	amount := "-" + strconv.FormatInt(in.Amount, 10)
	receipt.Attempted = true
	result, err := conn.ExecContext(ctx, nativeGroupBuyLogInsert, site, user, in.OrderID, amount, remark, user, in.Nickname, in.IP, user, site)
	if err != nil {
		return receipt, err
	}
	receipt.Committed = true
	receipt.Rows, err = result.RowsAffected()
	if err != nil {
		return receipt, err
	}
	if receipt.Rows == 0 && before == nil {
		receipt.ReadBackVerified = true
		return receipt, nil
	}
	if receipt.Rows != 1 || before == nil {
		return receipt, auth.ErrNativeGroupBuy
	}
	receipt.RecordID, err = result.LastInsertId()
	if err != nil || receipt.RecordID <= 0 {
		return receipt, errors.Join(err, auth.ErrNativeGroupBuy)
	}
	var actualSite, actualUser, actor, bank int64
	var order, paid, code, info, left, nick, ip string
	err = conn.QueryRowContext(ctx, "SELECT `siteid`,`userid`,`orderID`,`Amount`,`Code`,`CodeInfo`,`bankType`,`leftmoney`,`opera_userid`,`opera_nickname`,`IP` FROM `chinabank_wap_order` WHERE `id`=?", receipt.RecordID).Scan(&actualSite, &actualUser, &order, &paid, &code, &info, &bank, &left, &actor, &nick, &ip)
	if err != nil {
		return receipt, err
	}
	p, ok := new(big.Rat).SetString(paid)
	a, ok2 := new(big.Rat).SetString(amount)
	l, ok3 := new(big.Rat).SetString(left)
	b, ok4 := new(big.Rat).SetString(before.RMB)
	if actualSite != site || actualUser != user || order != in.OrderID || code != "1" || info != remark || bank != -2 || actor != user || nick != in.Nickname || ip != in.IP || !ok || !ok2 || !ok3 || !ok4 || p.Cmp(a) != 0 || l.Cmp(b) != 0 {
		return receipt, auth.ErrNativeGroupBuy
	}
	receipt.ReadBackVerified = true
	return receipt, nil
}
