package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (r NativeMemberRelationsRepository) FriendToday(ctx context.Context, owner *auth.NativeMemberRelationOwner) (out int64, err error) {
	err = r.run(ctx, owner, "wap_friends", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		return conn.QueryRowContext(ctx, referenceFriendTodaySQL(), site, user).Scan(&out)
	})
	return out, err
}

func (r NativeMemberRelationsRepository) FriendLocked(ctx context.Context, owner *auth.NativeMemberRelationOwner) (out int64, err error) {
	out = -1
	err = r.run(ctx, owner, "user_lock", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		data, err := queryWAPReplyGuardPlan(ctx, conn, replyGuardReadPlan{kind: "lock", site: site, user: user, class: 0})
		if err != nil {
			return err
		}
		if data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || data.Tables.Values[0] == nil || data.Tables.Values[0].Rows == nil {
			return auth.ErrNativeMemberRelations
		}
		rows := data.Tables.Values[0].Rows.Values
		if len(rows) == 0 {
			return nil
		}
		if len(rows) != 1 || rows[0] == nil {
			return auth.ErrNativeMemberRelations
		}
		lock, ok := rows[0].Cells["lockdate"].(*auth.WAPCountInt64)
		dd, ok2 := rows[0].Cells["dd"].(*auth.WAPCounterInt32)
		if !ok || !ok2 || lock == nil || dd == nil {
			return auth.ErrNativeMemberRelations
		}
		if lock.Value == 0 {
			out = 0
		} else if dd.Value != 0 {
			out = int64(dd.Value)
		}
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) FriendExists(ctx context.Context, owner *auth.NativeMemberRelationOwner, target, kind int64) (out bool, err error) {
	err = r.run(ctx, owner, "wap_friends", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		var count int64
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_friends` WHERE `siteid`=? AND `userid`=? AND `frienduserid`=? AND `friendtype`=?", site, user, target, kind).Scan(&count); err != nil {
			return err
		}
		out = count > 0
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) AddFriend(ctx context.Context, owner *auth.NativeMemberRelationOwner, target, kind int64, nickname legacy.Text) (out NativeMemberRelationReceipt, err error) {
	out.Operation = "addfriend"
	// Source INSERT is raw, non-N text: retain its CP936 transport domain.
	nickname, err = legacy.SQLVarCharCP936(nickname)
	if err != nil {
		return out, err
	}
	if nickname == nil || len(nickname) > 50 || !replyAddWellFormed(nickname) {
		return out, auth.ErrNativeMemberRelations
	}
	if err := referenceFriendInt32(kind); err != nil {
		return out, err
	}
	err = r.run(ctx, owner, "wap_friends", "INSERT", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		query := "INSERT INTO `wap_friends` (`siteid`,`userid`,`frienduserid`,`friendusername`,`friendnickname`,`friendtype`,`addtime`) VALUES (?,?,?,'',?,?," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ")"
		// No invented IF/INSERT transaction or unique-key promise.
		out.Attempted = true
		if _, err := conn.ExecContext(ctx, query, site, user, target, nickname.String(), kind); err != nil {
			return err
		}
		out.Committed = true
		if err := conn.QueryRowContext(ctx, "SELECT LAST_INSERT_ID()").Scan(&out.RecordID); err != nil {
			return err
		}
		rows, err := relationFriendRows(ctx, conn, referenceFriendGetSQL, out.RecordID)
		if err != nil || out.RecordID <= 0 || len(rows) != 1 {
			return errors.Join(auth.ErrNativeMemberRelations, err)
		}
		row := rows[0]
		if !owner.Owns(row.SiteID, row.UserID) || row.FriendUserID != target || row.FriendType != kind || !slices.Equal(row.FriendNickname, nickname) {
			return auth.ErrNativeMemberRelations
		}
		out.ReadBackVerified = true
		return nil
	})
	return out, err
}

func (r NativeMemberRelationsRepository) NotifyFriend(ctx context.Context, owner *auth.NativeMemberRelationOwner, target int64, nickname, title, content legacy.Text) (err error) {
	values := make([]any, 3)
	for i, value := range []legacy.Text{nickname, title, content} {
		converted, err := legacy.SQLVarCharCP936(value)
		if err != nil {
			return err
		}
		if converted == nil || !replyAddWellFormed(converted) || i == 0 && len(converted) > 50 {
			return auth.ErrNativeMemberRelations
		}
		values[i] = converted.String()
	}
	return r.run(ctx, owner, "wap_message", "INSERT", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
		query := "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`,`addtime`) VALUES (?,?,?,?,?,?,1," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ")"
		_, err := conn.ExecContext(ctx, query, site, user, values[0], values[1], values[2], target)
		return err
	})
}

func (r NativeMemberRelationsRepository) FriendActionSnapshot(ctx context.Context, owner *auth.NativeMemberRelationOwner) (NativeForumDetailActionState, error) {
	site, user, err := owner.IDs()
	if err != nil {
		return NativeForumDetailActionState{}, err
	}
	return (NativeForumDetailActionRepository{DB: r.Pool.ReadDB, Timeout: r.Pool.Timeout, Binding: r.Pool.Binding}).ReadActionState(ctx, site, user)
}

// Reuse the full action leaf with the request's pre-mutation snapshot, never
// reload it after friend/message INSERT or Progress/Reward.
func (r NativeMemberRelationsRepository) FriendAction6(ctx context.Context, owner *auth.NativeMemberRelationOwner, site *auth.SiteInfo, snapshot NativeForumDetailActionState, nickname, ip legacy.Text, now func() time.Time) (message legacy.Text, err error) {
	selected, user, err := owner.IDs()
	if err != nil || site == nil || site.UserID != selected || now == nil || r.Schema.ActionDDL == "" {
		return nil, auth.ErrNativeMemberRelations
	}
	if snapshot.SiteID != selected || snapshot.UserID != user || snapshot.ActionTime.IsZero() {
		return nil, auth.ErrNativeMemberRelations
	}
	body := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: legacy.TextFromString(strconv.FormatInt(selected, 10)), UserID: legacy.TextFromString(strconv.FormatInt(user, 10))}, Site: &auth.WAPUserModel{Version: legacy.TextFromString(site.Version), SiteMoneyName: legacy.TextFromString(site.SiteMoneyName)}, Nickname: nickname, IP: ip}
	page := &auth.WAPReferenceUserInfoState{WAPLoadBodyState: body}
	viewer := auth.NewWAPReferenceUserInfoUser()
	viewer.ActionTime, viewer.ActionState = snapshot.ActionTime, legacy.TextFromString(snapshot.ActionState)
	err = auth.RunWAPReferenceUserInfoAction(page, viewer, 6, auth.WAPReferenceUserInfoActionSteps{
		Now: func() (legacy.CLRDateTimeValue, error) {
			return legacy.CLRBusinessDateTime(now().In(legacy.Shanghai()), 2)
		},
		Progress: func(action int32) error {
			return r.run(ctx, owner, "wap_action", "UPDATE", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
				_, err := conn.ExecContext(ctx, referenceUserInfoActionSQL, site, user, action)
				return err
			})
		},
		Count: func() (count int64, err error) {
			err = r.run(ctx, owner, "wap_action", "", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
				return conn.QueryRowContext(ctx, referenceUserInfoActionCountSQL, site, user).Scan(&count)
			})
			return count, err
		},
		Reward: func(money, expr legacy.Text) error {
			m, err := legacy.ParseCLRInt64ZhCN(money)
			if err != nil {
				return err
			}
			e, err := legacy.ParseCLRInt64ZhCN(expr)
			if err != nil {
				return err
			}
			return r.run(ctx, owner, "user", "UPDATE", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
				_, err := conn.ExecContext(ctx, referenceUserInfoRewardSQL, m, e, site, user)
				return err
			})
		},
		BankLog: func(action, money, remark legacy.Text) error {
			action = action[:min(len(action), 10)]
			remark = remark[:min(len(remark), 200)]
			return r.run(ctx, owner, "wap_banklog", "INSERT", func(ctx context.Context, conn *sql.Conn, site, user int64) error {
				_, err := conn.ExecContext(ctx, referenceUserInfoBankSQL, site, user, referenceUserInfoParameterText(action, 20), referenceUserInfoParameterText(money, 50), user, referenceUserInfoParameterText(nickname, 100), referenceUserInfoParameterText(remark, 400), referenceUserInfoParameterText(ip, 80), user, site)
				return err
			})
		},
		ShowTip: func(text, back legacy.Text) error { message = slices.Clone(text); return nil },
	})
	return message, err
}
