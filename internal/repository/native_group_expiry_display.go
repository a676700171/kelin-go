package repository

import (
	"context"
	"database/sql"
	"errors"

	"kelin-go/internal/auth"
)

type NativeGroupExpiryRepository struct{ Pool NativeAdminDirectPool }

var _ auth.NativeGroupExpiryStore = NativeGroupExpiryRepository{}

const nativeGroupExpiryUpdateSQL = "UPDATE `user` SET `SessionTimeout`=0,`endTime`=NULL WHERE `userid`=? AND `siteid`=?"
const nativeGroupExpiryReadSQL = "SELECT `SessionTimeout`,DATE_FORMAT(`endTime`,'%Y-%m-%d %H:%i:%s') FROM `user` WHERE `userid`=? AND `siteid`=?"

type nativeGroupExpiryUser struct {
	Identity int64
	End      sql.NullString
}

func nativeGroupExpiryRead(ctx context.Context, conn *sql.Conn, site, user int64) (out *nativeGroupExpiryUser, err error) {
	rows, err := conn.QueryContext(ctx, nativeGroupExpiryReadSQL, user, site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		if out != nil {
			return nil, auth.ErrNativeGroupExpiryDisplay
		}
		v := nativeGroupExpiryUser{}
		if err = rows.Scan(&v.Identity, &v.End); err != nil {
			return nil, err
		}
		out = &v
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

// Called only after the command lease's complete binding/user guard. There is
// no transaction, optimistic expiry predicate, retry, or rollback in source.
func nativeGroupExpiryClearLease(ctx context.Context, conn *sql.Conn, site, user int64) (receipt auth.NativeGroupExpiryReceipt, err error) {
	defer func() {
		receipt.RetryForbidden = receipt.Attempted
		receipt.Partial = err != nil && receipt.Attempted
	}()
	if ctx == nil || conn == nil || site <= 0 || user <= 0 || site == user {
		return receipt, auth.ErrNativeGroupExpiryDisplay
	}
	before, err := nativeGroupExpiryRead(ctx, conn, site, user)
	if err != nil {
		return receipt, err
	}
	receipt.Attempted = true
	result, err := conn.ExecContext(ctx, nativeGroupExpiryUpdateSQL, user, site)
	if err != nil {
		return receipt, err
	}
	receipt.Committed = true
	receipt.Rows, err = result.RowsAffected()
	if err != nil {
		return receipt, err
	}
	after, err := nativeGroupExpiryRead(ctx, conn, site, user)
	if err != nil {
		return receipt, err
	}
	if before == nil && after == nil && receipt.Rows == 0 {
		receipt.NoOp, receipt.ReadBackVerified = true, true
		return receipt, nil
	}
	// The qualified command pool uses matched rows: a present actor matches
	// exactly one even when already cleared, without pretending it changed.
	if before == nil || after == nil || receipt.Rows != 1 || after.Identity != 0 || after.End.Valid {
		return receipt, auth.ErrNativeGroupExpiryDisplay
	}
	receipt.NoOp = before.Identity == 0 && !before.End.Valid
	receipt.ReadBackVerified = true
	return receipt, nil
}

func (r NativeGroupExpiryRepository) ClearGroupExpiredIdentity(ctx context.Context, owner *auth.NativeMemberRelationOwner) (receipt auth.NativeGroupExpiryReceipt, err error) {
	site, user, err := owner.IDs()
	if err != nil || site == user {
		return receipt, auth.ErrNativeGroupExpiryDisplay
	}
	conn, ctx, cancel, err := r.Pool.OpenCommand(ctx)
	if cancel != nil {
		defer cancel()
	}
	if err != nil {
		return receipt, err
	}
	defer func() {
		err = errors.Join(err, conn.Close())
		receipt.Partial = err != nil && receipt.Attempted
	}()
	guard := NativeMemberRelationsRepository{Pool: r.Pool}
	if err = guard.guard(ctx, conn, "user", "UPDATE"); err != nil {
		return receipt, err
	}
	return nativeGroupExpiryClearLease(ctx, conn, site, user)
}
