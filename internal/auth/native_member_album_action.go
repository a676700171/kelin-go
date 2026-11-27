package auth

import (
	"context"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

type NativeAlbumActionInput struct {
	Scope                           NativeAlbumScope
	ActionTime                      time.Time
	ActionState, Version, MoneyName string
	SnapshotRead                    bool
	Nickname, IP                    string
}
type NativeAlbumActionStore interface {
	ProgressAlbumAction8(context.Context, NativeAlbumScope) (NativeAlbumReceipt, error)
	CountAlbumCompletedActions(context.Context, NativeAlbumScope) (int64, error)
	RewardAlbumAction(context.Context, NativeAlbumScope, int64, int64) (NativeAlbumReceipt, error)
	AlbumActionBankLog(context.Context, NativeAlbumScope, int64, string, string, string, legacy.Text) (NativeAlbumReceipt, error)
}
type NativeAlbumActionResult struct {
	Receipts                 []NativeAlbumReceipt
	Message                  string
	Rewarded, RetryForbidden bool
}

// Snapshot is the same initial getUserInfo mapper as PageWap's userVo. A late
// action-state reread would change this original autocommit branch ordering.
func RunNativeAlbumAction8(ctx context.Context, in NativeAlbumActionInput, store NativeAlbumActionStore, clock func() (time.Time, error)) (out NativeAlbumActionResult, err error) {
	if ctx == nil || !NativeAlbumScopeValid(in.Scope) || store == nil || clock == nil || !in.SnapshotRead {
		return out, ErrNativeMemberAlbum
	}
	now, e := clock()
	if e != nil {
		return out, e
	}
	if in.ActionTime.In(legacy.Shanghai()).Format("2006-01-02") != now.In(legacy.Shanghai()).Format("2006-01-02") {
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
	r, e := store.ProgressAlbumAction8(ctx, in.Scope)
	if e := record(r, e); e != nil {
		return out, e
	}
	if in.ActionState != "0" {
		return out, nil
	}
	count, e := store.CountAlbumCompletedActions(ctx, in.Scope)
	if e != nil {
		return out, e
	}
	values := [3]legacy.Text{}
	for i := range values {
		values[i] = nativeAlbumVersionPart(in.Version, 36+i)
		numeric, e := NativeAlbumIsNumeric(values[i])
		if e != nil {
			return out, e
		}
		if !numeric {
			values[i] = legacy.TextFromString("0")
		}
	}
	if slices.Equal(values[0], legacy.TextFromString("0")) || values[0].String() != strconv.FormatInt(count, 10) {
		return out, nil
	}
	money, e := legacy.ParseCLRInt64ZhCN(values[1])
	if e != nil {
		return out, e
	}
	experience, e := legacy.ParseCLRInt64ZhCN(values[2])
	if e != nil {
		return out, e
	}
	// A numeric banklog money column is not substituted for the original raw
	// NVARCHAR amount text ("+001" and "1" are distinct stored strings).
	if len(values[1]) > 20 {
		return out, ErrNativeMemberAlbum
	}
	r, e = store.RewardAlbumAction(ctx, in.Scope, money, experience)
	if e := record(r, e); e != nil {
		return out, e
	}
	now, e = clock()
	if e != nil {
		return out, e
	}
	date, e := legacy.CLRBusinessDateTime(now, 0)
	if e != nil {
		return out, e
	}
	text, e := legacy.FormatCLRVisitGeneralDateZhCN(date)
	if e != nil {
		return out, e
	}
	remark := append(append(legacy.TextFromString("\u5b8c\u6210\u65f6\u95f4["), text...), ']')
	r, e = store.AlbumActionBankLog(ctx, in.Scope, money, values[1].String(), in.Nickname, in.IP, remark)
	if e := record(r, e); e != nil {
		return out, e
	}
	out.Rewarded = true
	out.Message = "\u606d\u559c\u60a8\u4eca\u5929\u5b8c\u6210" + values[0].String() + "\u4e2a\u4efb\u52a1\uff0c\u9001" + in.MoneyName + ":" + values[1].String() + "\u4e2a\uff1b\u9001\u7ecf\u9a8c:" + values[2].String() + "\u4e2a\u3002"
	return out, nil
}
