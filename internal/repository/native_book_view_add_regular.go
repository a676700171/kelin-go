package repository

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func CaptureNativeBookViewAddSchema(ctx context.Context, pool NativeAdminDirectPool, userDDL string) (out NativeBookViewAddSchema, err error) {
	if userDDL == "" {
		return out, ErrNativeBookViewAddStorage
	}
	conn, held, cancel, err := pool.OpenRead(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	defer func() {
		err = errors.Join(err, conn.Close())
		if err != nil {
			out = NativeBookViewAddSchema{}
		}
	}()
	var userName, className, userActual, classActual string
	if err = conn.QueryRowContext(held, "SHOW CREATE TABLE `user`").Scan(&userName, &userActual); err != nil {
		return out, err
	}
	if err = conn.QueryRowContext(held, "SHOW CREATE TABLE `class`").Scan(&className, &classActual); err != nil {
		return out, err
	}
	if userName != "user" || className != "class" ||
		!nativeAdminUserBulkDDLMatches(strings.ReplaceAll(userDDL, "\r\n", "\n"), strings.ReplaceAll(userActual, "\r\n", "\n")) ||
		!linkReturnClassDDLProven(classActual) {
		return out, ErrNativeBookViewAddStorage
	}
	out = NativeBookViewAddSchema{UserDDL: userActual, ClassDDL: classActual}
	store := NativeBookViewAddRepository{Pool: pool, Schema: out}
	if err = store.witness(held, conn, "user"); err != nil {
		return out, err
	}
	if err = store.witness(held, conn, "class"); err != nil {
		return out, err
	}
	return out, nil
}

// Only the existing original daily-post/lock SELECT plans are enabled.
// CodeWEB is not part of this ordinary-post owner.
type NativeBookViewAddCacheConnection struct{ Store NativeBookViewAddRepository }

func (c NativeBookViewAddCacheConnection) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	return nil, ErrNativeBookViewAddStorage
}
func (c NativeBookViewAddCacheConnection) QueryWAPReplyGuard(ctx context.Context, command int32, source legacy.Text) (out *auth.WAPCounterDataset, err error) {
	if command != 1 {
		return nil, ErrNativeBookViewAddStorage
	}
	plan, err := planWAPReplyGuard(source)
	if err != nil || plan.kind != "daily-bbs" && plan.kind != "lock" {
		return nil, errors.Join(ErrNativeBookViewAddStorage, err)
	}
	conn, held, cancel, err := c.Store.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer func() {
		err = errors.Join(err, conn.Close())
		if err != nil {
			out = nil
		}
	}()
	if plan.kind == "lock" {
		if err = guardNativeBookViewAddLockRead(held, conn, c.Store.Pool); err != nil {
			return nil, err
		}
	} else if err = guardWAPWriteTableMetadata(held, conn, "wap_bbs", nativeAdminForumReviewBBSProven, c.Store.Pool.Binding.Schema); err != nil {
		return nil, err
	}
	return queryWAPReplyGuardPlan(held, conn, plan)
}

// The shared write-table guard deliberately does not admit user_lock. Keep
// this ordinary-post read private and use the existing exact relations proof.
func guardNativeBookViewAddLockRead(ctx context.Context, conn *sql.Conn, pool NativeAdminDirectPool) error {
	relations := NativeMemberRelationsRepository{Pool: pool, Schema: NativeMemberRelationsWitnessSchema()}
	if err := relations.guard(ctx, conn, "user_lock", ""); err != nil {
		return err
	}
	if err := nativeRelationsPrivilege(ctx, conn, pool.Binding.Schema, "user_lock", "SELECT"); err != nil {
		return err
	}
	var triggers int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?", "user_lock").Scan(&triggers); err != nil {
		return err
	}
	if triggers != 0 {
		return ErrNativeBookViewAddStorage
	}
	return nil
}

func (r NativeMemberUserInfoRepository) PreflightBookViewAddTaskStore(ctx context.Context) error {
	return r.with(ctx, true, []string{"wap_action", "user", "wap_banklog"}, func(ctx context.Context, conn *sql.Conn) error {
		for _, permission := range [][2]string{{"wap_action", "UPDATE"}, {"user", "UPDATE"}, {"wap_banklog", "INSERT"}} {
			if err := checkMyBankCandidatePrivilege(ctx, conn, permission[0], permission[1]); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r NativeMemberUserInfoRepository) AdvanceBookViewAddAction1(ctx context.Context, site, user int64) (receipt NativeMemberUserInfoReceipt, err error) {
	receipt.Stage = "action1-progress"
	if site <= 0 || user <= 0 {
		return receipt, ErrNativeMemberUserInfo
	}
	err = r.with(ctx, true, []string{"wap_action"}, func(ctx context.Context, conn *sql.Conn) error {
		const query = "SELECT * FROM `wap_action` WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=1 ORDER BY `id`"
		before, e := readReferenceUserInfoRows(ctx, conn, query, site, user)
		if e != nil {
			return e
		}
		want := make([]referenceUserInfoRow, len(before))
		for i, row := range before {
			want[i] = maps.Clone(row)
			old, e := nativeUserInfoRowInt(row, "numFinish")
			if e != nil {
				return e
			}
			next, e := nativeUserInfoAdd(old, 1)
			if e != nil || next > 2147483647 || next < -2147483648 {
				return errors.Join(e, legacy.ErrCLROverflow)
			}
			threshold, e := nativeUserInfoRowInt(row, "num")
			if e != nil {
				return e
			}
			state := "0"
			if next >= threshold {
				state = "1"
			}
			want[i]["numfinish"] = sql.NullString{String: strconv.FormatInt(next, 10), Valid: true}
			want[i]["state"] = sql.NullString{String: state, Valid: true}
		}
		if e := nativeUserInfoExec(ctx, conn, &receipt, referenceUserInfoActionSQL, site, user, int32(1)); e != nil {
			return e
		}
		after, e := readReferenceUserInfoRows(ctx, conn, query, site, user)
		if e != nil {
			return e
		}
		if receipt.Affected != int64(len(before)) || !nativeUserInfoRowsEqual(want, after) {
			return ErrNativeMemberUserInfo
		}
		receipt.ReadBackVerified = true
		return nil
	})
	return receipt, err
}
