package repository

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (r NativeSigninRepository) SigninActionSnapshot(ctx context.Context, site, user int64) (NativeForumDetailActionState, error) {
	return (NativeForumDetailActionRepository{DB: r.Pool.ReadDB, Timeout: r.Pool.Timeout, Binding: r.Pool.Binding}).ReadActionState(ctx, site, user)
}

// The same latest PageWap action leaf supports 13. Its read snapshot is supplied
// before any signin mutation; success/repeated/content rejection all reach it.
func (r NativeSigninRepository) SigninAction13(ctx context.Context, owner *auth.NativeMemberRelationOwner, site *auth.SiteInfo, snapshot NativeForumDetailActionState, nickname, ip legacy.Text, now func() time.Time) (message legacy.Text, receipts []auth.NativeSigninReceipt, err error) {
	selected, user, e := owner.IDs()
	if e != nil || site == nil || site.UserID != selected || now == nil || snapshot.SiteID != selected || snapshot.UserID != user || snapshot.ActionTime.IsZero() {
		return nil, nil, auth.ErrNativeSignin
	}
	body := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: legacy.TextFromString(strconv.FormatInt(selected, 10)), UserID: legacy.TextFromString(strconv.FormatInt(user, 10))}, Site: &auth.WAPUserModel{Version: legacy.TextFromString(site.Version), SiteMoneyName: legacy.TextFromString(site.SiteMoneyName)}, Nickname: nickname, IP: ip}
	page := &auth.WAPReferenceUserInfoState{WAPLoadBodyState: body}
	viewer := auth.NewWAPReferenceUserInfoUser()
	viewer.ActionTime = snapshot.ActionTime
	viewer.ActionState = legacy.TextFromString(snapshot.ActionState)
	record := func(receipt auth.NativeSigninReceipt, e error) error {
		receipts = append(receipts, receipt)
		if e != nil {
			return e
		}
		if !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified {
			return auth.ErrNativeSignin
		}
		return nil
	}
	err = auth.RunWAPReferenceUserInfoAction(page, viewer, 13, auth.WAPReferenceUserInfoActionSteps{
		Now: func() (legacy.CLRDateTimeValue, error) {
			return legacy.CLRBusinessDateTime(now().In(legacy.Shanghai()), 2)
		},
		Progress: func(action int32) error {
			if action != 13 {
				return auth.ErrNativeSignin
			}
			receipt, e := r.mutate(ctx, "wap_action", "action13-progress", "SELECT `id`,`numFinish`,`num`,`state` FROM `wap_action` WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=13 ORDER BY `id`", referenceUserInfoActionSQL, []any{selected, user, int32(13)}, []any{selected, user}, func(row []sql.NullString) ([]sql.NullString, error) {
				if e := nativeSigninIncrement(row, 1, 1); e != nil {
					return row, e
				}
				state := int64(0)
				if row[1].Valid && row[2].Valid {
					a, e := nativeSigninNumber(row[1])
					if e != nil {
						return row, e
					}
					b, e := nativeSigninNumber(row[2])
					if e != nil {
						return row, e
					}
					if a > 2147483647 || a < -2147483648 {
						return row, legacy.ErrCLROverflow
					}
					if a >= b {
						state = 1
					}
				}
				row[3] = nativeSigninValue(state)
				return row, nil
			})
			return record(receipt, e)
		},
		Count: func() (count int64, e error) {
			e = r.run(ctx, "wap_action", "", func(ctx context.Context, c *sql.Conn) error {
				return c.QueryRowContext(ctx, referenceUserInfoActionCountSQL, selected, user).Scan(&count)
			})
			return
		},
		Reward: func(money, exp legacy.Text) error {
			m, e := legacy.ParseCLRInt64ZhCN(money)
			if e != nil {
				return e
			}
			x, e := legacy.ParseCLRInt64ZhCN(exp)
			if e != nil {
				return e
			}
			receipt, e := r.mutate(ctx, "user", "action13-reward", "SELECT `siteid`,`money`,`expR`,`actionstate` FROM `user` WHERE `siteid`=? AND `userid`=?", referenceUserInfoRewardSQL, []any{m, x, selected, user}, []any{selected, user}, func(row []sql.NullString) ([]sql.NullString, error) {
				if e := nativeSigninIncrement(row, 1, m); e != nil {
					return row, e
				}
				if e := nativeSigninIncrement(row, 2, x); e != nil {
					return row, e
				}
				row[3] = nativeSigninValue(int64(1))
				return row, nil
			})
			return record(receipt, e)
		},
		BankLog: func(action, money, remark legacy.Text) error {
			receipt, e := r.BankLog(ctx, selected, user, action, money, nickname, remark, ip)
			return record(receipt, e)
		},
		ShowTip: func(text, back legacy.Text) error { message = append(legacy.Text{}, text...); return nil },
	})
	return
}
