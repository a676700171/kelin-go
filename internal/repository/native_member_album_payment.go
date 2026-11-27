package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (r NativeMemberAlbumRepository) ReadAlbumPaymentFlag(ctx context.Context, s auth.NativeAlbumScope, ip string) (out legacy.Text, err error) {
	if !auth.NativeAlbumScopeValid(s) || len(ip) > 30 {
		return nil, auth.ErrNativeMemberAlbum
	}
	c, ctx, close, err := r.open(ctx, false, "fcount")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, close()) }()
	table, _ := r.table("fcount")
	rows, e := nativeCommonRead(ctx, c, "SELECT `SubMoneyFlag` FROM "+table+" WHERE `fip`=? AND `fuserid`=? AND `userid`=? ORDER BY `fid` DESC LIMIT 1", ip, s.SiteID, s.ActorID)
	if e != nil {
		return nil, e
	}
	if len(rows) == 0 {
		return legacy.TextFromString(""), nil
	}
	if len(rows) != 1 || !slices.Equal(rows[0].columns, []string{"SubMoneyFlag"}) || len(rows[0].values) != 1 {
		return nil, auth.ErrNativeMemberAlbum
	}
	return legacy.TextFromString(rows[0].values[0].String), nil
}

func (r NativeMemberAlbumRepository) DebitAlbumPayment(ctx context.Context, s auth.NativeAlbumScope, price int64) (auth.NativeAlbumReceipt, error) {
	if !auth.NativeAlbumScopeValid(s) || price < 0 || price == math.MinInt64 {
		return auth.NativeAlbumReceipt{}, auth.ErrNativeMemberAlbum
	}
	table, e := r.table("user")
	if e != nil {
		return auth.NativeAlbumReceipt{}, e
	}
	args := []any{s.SiteID, s.ActorID}
	read := "SELECT `userid`,`siteid`,`money` FROM " + table + " WHERE `siteid`=? AND `userid`=? ORDER BY `userid`"
	write := "UPDATE " + table + " SET `money`=CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)) WHERE `siteid`=? AND `userid`=?"
	return r.verifiedAlbumCellUpdate(ctx, "album-payment-debit", "user", read, write, args, []any{price, s.SiteID, s.ActorID}, []string{"userid", "siteid", "money"}, func(row []sql.NullString) error {
		var e error
		row[2], e = nativeAlbumAddCell(row[2], -price)
		return e
	})
}

func (r NativeMemberAlbumRepository) SetAlbumPaymentFlag(ctx context.Context, s auth.NativeAlbumScope, ip string, flag legacy.Text) (auth.NativeAlbumReceipt, error) {
	if !auth.NativeAlbumScopeValid(s) || flag == nil || !replyAddWellFormed(flag) || len(ip) > 30 {
		return auth.NativeAlbumReceipt{}, auth.ErrNativeMemberAlbum
	}
	table, e := r.table("fcount")
	if e != nil {
		return auth.NativeAlbumReceipt{}, e
	}
	args := []any{ip, s.SiteID, s.ActorID}
	read := "SELECT `fid`,`SubMoneyFlag` FROM " + table + " WHERE `fip`=? AND `fuserid`=? AND `userid`=? ORDER BY `fid`"
	write := "UPDATE " + table + " SET `SubMoneyFlag`=? WHERE `fip`=? AND `fuserid`=? AND `userid`=?"
	return r.verifiedAlbumCellUpdate(ctx, "album-payment-flag", "fcount", read, write, args, []any{flag.String(), ip, s.SiteID, s.ActorID}, []string{"fid", "SubMoneyFlag"}, func(row []sql.NullString) error {
		row[1] = sql.NullString{String: flag.String(), Valid: true}
		return nil
	})
}

func (r NativeMemberAlbumRepository) AlbumPaymentBankLog(ctx context.Context, s auth.NativeAlbumScope, amount legacy.Text, nickname, ip string, remark legacy.Text) (auth.NativeAlbumReceipt, error) {
	// The source stores "-"+raw subMoney, even if that is "-+001". Its
	// varchar money column is not an integer parameter to be re-normalized.
	return r.albumBankLog(ctx, s, "album-payment-banklog", "\u5185\u5bb9\u6263\u5e01", amount.String(), nickname, ip, remark)
}
