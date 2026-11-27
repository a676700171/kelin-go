package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"kelin-go/internal/auth"
)

type NativeAlipayWAPRepository struct{ Pool NativeAdminDirectPool }

var _ auth.NativeAlipayWAPStore = NativeAlipayWAPRepository{}

const nativeAlipayWAPOrderSelect = "SELECT `id`,`siteid`,`userid`,`bankType`,`orderID`,`Amount`,`leftmoney`,`opera_nickname`,`ip`,`FrpID`,`Code`,`cardNO` FROM `chinabank_wap_order` WHERE `orderID`=?"

type nativeAlipayWAPQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func nativeAlipayWAPReadOrder(ctx context.Context, q nativeAlipayWAPQuerier, id string, lock bool) (*auth.NativeAlipayWAPOrder, error) {
	query := nativeAlipayWAPOrderSelect
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := q.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out *auth.NativeAlipayWAPOrder
	for rows.Next() {
		if out != nil {
			return nil, auth.ErrNativeAlipayWAP
		}
		v := auth.NativeAlipayWAPOrder{}
		var left, nick, ip, trade sql.NullString
		if err := rows.Scan(&v.ID, &v.SiteID, &v.UserID, &v.BankType, &v.OrderID, &v.Amount, &left, &nick, &ip, &v.FRPID, &v.Code, &trade); err != nil {
			return nil, err
		}
		v.LeftMoney, v.Nickname, v.IP, v.TradeNo = left.String, nick.String, ip.String, trade.String
		out = &v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, rows.Close()
}

func (r NativeAlipayWAPRepository) AlipayWAPConfig(ctx context.Context, site int64) (out *auth.NativeAlipayWAPConfig, err error) {
	if ctx == nil || site <= 0 {
		return nil, auth.ErrNativeAlipayWAP
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	rows, err := conn.QueryContext(ctx, "SELECT `isclose`,`remark`,`p1_MerId`,`email` FROM `chinabank_WAP_Config` WHERE `banktype`=1 AND `siteid`=?", site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		if out != nil {
			return nil, auth.ErrNativeAlipayWAP
		}
		var closed int64
		var remark, partner, email sql.NullString
		if err = rows.Scan(&closed, &remark, &partner, &email); err != nil {
			return nil, err
		}
		out = &auth.NativeAlipayWAPConfig{SiteID: site, IsClose: fmt.Sprint(closed), Remark: remark.String, Partner: partner.String, Email: email.String}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return out, rows.Close()
}

func (r NativeAlipayWAPRepository) AlipayWAPOrder(ctx context.Context, id string) (out *auth.NativeAlipayWAPOrder, err error) {
	if ctx == nil || id == "" || len(id) > 50 {
		return nil, auth.ErrNativeAlipayWAP
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	return nativeAlipayWAPReadOrder(ctx, conn, id, false)
}

// Check only the existing native table capabilities required by this new WEB
// operation. The older purchase mapping lacks four original WEB columns; it
// must not silently drop them or invent another schema to make an INSERT pass.
func (r NativeAlipayWAPRepository) guard(ctx context.Context, conn *sql.Conn, operation string) error {
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `chinabank_wap_order`").Scan(&name, &ddl); err != nil {
		return err
	}
	if name != "chinabank_wap_order" || !strings.Contains(ddl, "ENGINE=InnoDB") {
		return auth.ErrNativeAlipayWAP
	}
	rows, err := conn.QueryContext(ctx, "SELECT COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='chinabank_wap_order'")
	if err != nil {
		return err
	}
	columns := map[string]bool{}
	for rows.Next() {
		var column string
		if err = rows.Scan(&column); err != nil {
			rows.Close()
			return err
		}
		columns[strings.ToLower(column)] = true
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return err
	}
	for _, column := range []string{"id", "siteid", "userid", "orderid", "amount", "cardno", "cardpwd", "frpid", "code", "codeinfo", "banktype", "leftmoney", "opera_userid", "opera_nickname", "ip"} {
		if !columns[column] {
			return fmt.Errorf("%w: original WEB order column %s missing", auth.ErrNativeAlipayWAP, column)
		}
	}
	if err = nativeRelationsPrivilege(ctx, conn, r.Pool.Binding.Schema, "chinabank_wap_order", operation); err != nil {
		return err
	}
	var triggers int64
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='chinabank_wap_order'").Scan(&triggers); err != nil {
		return err
	}
	if triggers != 0 {
		return auth.ErrNativeAlipayWAP
	}
	return nil
}

func (r NativeAlipayWAPRepository) CreateAlipayWAPOrder(ctx context.Context, owner *auth.NativeMemberRelationOwner, in auth.NativeAlipayWAPOrder) (out auth.NativeAlipayWAPOrder, err error) {
	site, user, err := owner.IDs()
	if err != nil || ctx == nil || site != in.SiteID || user != in.UserID || in.BankType != 1 || in.OrderID == "" || len(in.OrderID) > 50 || in.FRPID != "ShopAlipay_web" || in.Code != "0" {
		return out, auth.ErrNativeAlipayWAP
	}
	conn, ctx, cancel, err := r.Pool.OpenCommand(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err = r.guard(ctx, conn, "INSERT"); err != nil {
		return out, err
	}
	// The original table has no unique orderID index. Serializable next-key
	// locking makes the absent-order check and insertion one atomic decision.
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	row, err := nativeAlipayWAPReadOrder(ctx, tx, in.OrderID, true)
	if err != nil {
		return out, err
	}
	if row == nil {
		_, err = tx.ExecContext(ctx, "INSERT INTO `chinabank_wap_order` (`siteid`,`userid`,`orderID`,`Amount`,`cardNO`,`cardPwd`,`FrpID`,`Code`,`bankType`,`leftmoney`,`opera_userid`,`opera_nickname`,`ip`) VALUES (?,?,?,?,'','','ShopAlipay_web','0',1,?,?,?,?)", site, user, in.OrderID, in.Amount, in.LeftMoney, user, in.Nickname, in.IP)
		if err != nil {
			return out, err
		}
		row, err = nativeAlipayWAPReadOrder(ctx, tx, in.OrderID, true)
		if err != nil {
			return out, err
		}
	}
	if row == nil || row.ID <= 0 || row.SiteID != site || row.UserID != user || row.BankType != 1 || row.FRPID != in.FRPID || row.Code != "0" || !auth.NativeAlipayWAPSameAmount(row.Amount, in.Amount) {
		return out, auth.ErrNativeAlipayWAP
	}
	if err = tx.Commit(); err != nil {
		return out, err
	}
	return *row, nil
}

func (r NativeAlipayWAPRepository) SettleAlipayWAPTrade(ctx context.Context, verified *auth.NativeAlipayWAPVerifiedTrade) (credited bool, err error) {
	order, trade, err := verified.Order()
	if err != nil || ctx == nil {
		return false, auth.ErrNativeAlipayWAPInvalidTrade
	}
	conn, ctx, cancel, err := r.Pool.OpenCommand(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err = r.guard(ctx, conn, "UPDATE"); err != nil {
		return false, err
	}
	if err = guardWAPToGroupBuyUserWrite(ctx, conn); err != nil {
		return false, err
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	current, err := nativeAlipayWAPReadOrder(ctx, tx, order.OrderID, true)
	if err != nil {
		return false, err
	}
	if current == nil || current.ID != order.ID || current.SiteID != order.SiteID || current.UserID != order.UserID || current.BankType != 1 || current.FRPID != "ShopAlipay_web" || !auth.NativeAlipayWAPSameAmount(current.Amount, order.Amount) {
		return false, auth.ErrNativeAlipayWAPInvalidTrade
	}
	if current.Code == "1" {
		if current.TradeNo != trade {
			return false, auth.ErrNativeAlipayWAPInvalidTrade
		}
		return false, tx.Commit()
	}
	if current.Code != "0" {
		return false, auth.ErrNativeAlipayWAPInvalidTrade
	}
	var before string
	if err = tx.QueryRowContext(ctx, "SELECT `RMB` FROM `user` WHERE `siteid`=? AND `userid`=? FOR UPDATE", order.SiteID, order.UserID).Scan(&before); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, "UPDATE `chinabank_wap_order` SET `Code`='1',`cardNO`=?,`CodeInfo`=? WHERE `id`=? AND `siteid`=? AND `userid`=? AND `Code`='0'", trade, "success(\u5145\u503c\u6210\u529f)", order.ID, order.SiteID, order.UserID)
	if err != nil {
		return false, err
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return false, errors.Join(e, auth.ErrNativeAlipayWAP)
	}
	result, err = tx.ExecContext(ctx, "UPDATE `user` SET `RMB`=`RMB`+CAST(? AS DECIMAL(19,4)) WHERE `siteid`=? AND `userid`=?", order.Amount, order.SiteID, order.UserID)
	if err != nil {
		return false, err
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return false, errors.Join(e, auth.ErrNativeAlipayWAP)
	}
	var after string
	if err = tx.QueryRowContext(ctx, "SELECT `RMB` FROM `user` WHERE `siteid`=? AND `userid`=?", order.SiteID, order.UserID).Scan(&after); err != nil {
		return false, err
	}
	b, ok := new(big.Rat).SetString(before)
	a, ok2 := new(big.Rat).SetString(order.Amount)
	got, ok3 := new(big.Rat).SetString(after)
	if !ok || !ok2 || !ok3 || b.Add(b, a).Cmp(got) != 0 {
		return false, auth.ErrNativeAlipayWAP
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
