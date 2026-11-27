package auth

import (
	"context"
	"strconv"

	"kelin-go/internal/legacy"
)

type NativeAlbumPaidReadInput struct {
	Scope         NativeAlbumScope
	IDText, Price legacy.Text
	InitialMoney  int64
	Nickname, IP  string
	IndexOf       WAPCultureIndexOf
}
type NativeAlbumPaidReadStore interface {
	ReadAlbumPaymentFlag(context.Context, NativeAlbumScope, string) (legacy.Text, error)
	DebitAlbumPayment(context.Context, NativeAlbumScope, int64) (NativeAlbumReceipt, error)
	SetAlbumPaymentFlag(context.Context, NativeAlbumScope, string, legacy.Text) (NativeAlbumReceipt, error)
	AlbumPaymentBankLog(context.Context, NativeAlbumScope, legacy.Text, string, string, legacy.Text) (NativeAlbumReceipt, error)
}
type NativeAlbumPaidReadResult struct {
	LoginRequired, Denied, RetryForbidden bool
	Message                               string
	Receipts                              []NativeAlbumReceipt
}

func ChargeNativeAlbumRead(ctx context.Context, in NativeAlbumPaidReadInput, store NativeAlbumPaidReadStore) (out NativeAlbumPaidReadResult, err error) {
	if ctx == nil || in.Scope.SiteID <= 0 || in.Scope.ActorID < 0 || in.Scope.ClassID < 0 || store == nil || in.IndexOf == nil {
		return out, ErrNativeMemberAlbum
	}
	numeric, e := NativeAlbumIsNumeric(in.Price)
	if e != nil {
		return out, e
	}
	if !numeric || in.Price.String() == "0" {
		return out, nil
	}
	if in.Scope.ActorID == 0 {
		out.LoginRequired = true
		return out, nil
	}
	flag, e := store.ReadAlbumPaymentFlag(ctx, in.Scope, in.IP)
	if e != nil {
		return out, e
	}
	key := append(legacy.TextFromString("ALB"), in.IDText...)
	found, e := in.IndexOf(flag, key)
	if e != nil {
		return out, e
	}
	if found >= 0 {
		return out, nil
	}
	price, e := legacy.ParseCLRInt64ZhCN(in.Price)
	if e != nil {
		return out, e
	}
	if in.InitialMoney < price {
		out.Denied = true
		out.Message = "\u4f60\u53ea\u6709:" + strconv.FormatInt(in.InitialMoney, 10) + "\u4e2a\u5e01\uff01\u67e5\u770b\u6b64\u5185\u5bb9\u9700\u8981" + in.Price.String() + "\u4e2a\u3002"
		return out, nil
	}
	record := func(r NativeAlbumReceipt, e error) error {
		out.Receipts = append(out.Receipts, r)
		out.RetryForbidden = out.RetryForbidden || r.Attempted
		if e != nil {
			return e
		}
		if !r.Committed || !r.ReadBackVerified {
			return ErrNativeMemberAlbum
		}
		return nil
	}
	r, e := store.DebitAlbumPayment(ctx, in.Scope, price)
	if e := record(r, e); e != nil {
		return out, e
	}
	flag = append(append(flag, key...), ',')
	r, e = store.SetAlbumPaymentFlag(ctx, in.Scope, in.IP, flag)
	if e := record(r, e); e != nil {
		return out, e
	}
	amount := append(legacy.TextFromString("-"), in.Price...)
	remark := append(append(legacy.TextFromString("\u5185\u5bb9\u6807\u8bc6["), key...), ']')
	r, e = store.AlbumPaymentBankLog(ctx, in.Scope, amount, in.Nickname, in.IP, remark)
	if e := record(r, e); e != nil {
		return out, e
	}
	return out, nil
}
