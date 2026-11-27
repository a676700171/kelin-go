package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

var ErrNativeMyFileCountsUnavailable = errors.New("native MyFile statistics unavailable")

const nativeMyFileUserCountsSQL = "SELECT `userid`,`siteid`,`bbsCount`,`bbsReCount` FROM `user` WHERE `siteid`=? AND `userid`=?"
const nativeMyFileMessageCountsSQL = "SELECT COUNT(`id`) AS `unread`,(SELECT COUNT(`id`) FROM `wap_message` WHERE `siteid`=? AND `touserid`=? AND `isnew`<>2) AS `total` FROM `wap_message` WHERE `siteid`=? AND `touserid`=? AND `isnew`=1"
const nativeMyFileFriendCountSQL = "SELECT COUNT(`id`) AS `friends` FROM `wap_friends` WHERE `userid`=? AND `friendtype`=0"

// Cache NULL remains distinguishable from a real zero. The page must not use
// an invalid cache cell as a fabricated post/reply count.
type NativeMyFileCounts struct {
	SiteID, UserID                int64
	UnreadMessages, TotalMessages int32
	Friends                       int32
	PostCount, ReplyCount         sql.NullInt64
}

// DB is the resolved site's native MySQL pool, not a raw-SQL/BLL adapter.
// SiteID and UserID must come from the authenticated member context.
type NativeMyFileCountsRepository struct {
	DB      *sql.DB
	Timeout time.Duration
}

func nativeMyFileCountsError(stage string, cause error) error {
	if cause != nil {
		return fmt.Errorf("%w: %s: %w", ErrNativeMyFileCountsUnavailable, stage, cause)
	}
	return fmt.Errorf("%w: %s", ErrNativeMyFileCountsUnavailable, stage)
}

func (r NativeMyFileCountsRepository) Load(ctx context.Context, siteID, userID int64) (result *NativeMyFileCounts, err error) {
	if r.DB == nil {
		return nil, nativeMyFileCountsError("native database pool", nil)
	}
	if r.Timeout < 0 {
		return nil, nativeMyFileCountsError("negative timeout", nil)
	}
	timeout := r.Timeout
	if timeout == 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return nil, nativeMyFileCountsError("open native connection", err)
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil && err == nil {
			result = nil
			err = nativeMyFileCountsError("close native connection", closeErr)
		}
	}()

	var user [4]sql.NullInt64
	if err = nativeMyFileCountRow(ctx, conn, nativeMyFileUserCountsSQL,
		[]string{"userid", "siteid", "bbsCount", "bbsReCount"},
		[]any{&user[0], &user[1], &user[2], &user[3]}, siteID, userID); err != nil {
		return nil, nativeMyFileCountsError("read real user cache columns", err)
	}
	if !user[0].Valid || !user[1].Valid || user[0].Int64 != userID || user[1].Int64 != siteID {
		return nil, nativeMyFileCountsError("user cache scope mismatch", nil)
	}

	var messages [2]sql.NullInt64
	if err = nativeMyFileCountRow(ctx, conn, nativeMyFileMessageCountsSQL,
		[]string{"unread", "total"}, []any{&messages[0], &messages[1]}, siteID, userID, siteID, userID); err != nil {
		return nil, nativeMyFileCountsError("read message counts", err)
	}
	unread, err := nativeMyFileCountInt32(messages[0])
	if err != nil {
		return nil, nativeMyFileCountsError("unread count", err)
	}
	total, err := nativeMyFileCountInt32(messages[1])
	if err != nil {
		return nil, nativeMyFileCountsError("total count", err)
	}

	var friends sql.NullInt64
	// The original friend list is scoped by userid only, not siteid.
	if err = nativeMyFileCountRow(ctx, conn, nativeMyFileFriendCountSQL,
		[]string{"friends"}, []any{&friends}, userID); err != nil {
		return nil, nativeMyFileCountsError("read friend count", err)
	}
	friendCount, err := nativeMyFileCountInt32(friends)
	if err != nil {
		return nil, nativeMyFileCountsError("friend count", err)
	}
	return &NativeMyFileCounts{
		SiteID: siteID, UserID: userID,
		UnreadMessages: unread, TotalMessages: total, Friends: friendCount,
		PostCount: user[2], ReplyCount: user[3],
	}, nil
}

func nativeMyFileCountInt32(value sql.NullInt64) (int32, error) {
	if !value.Valid {
		return 0, errors.New("COUNT returned NULL")
	}
	if value.Int64 < 0 || value.Int64 > math.MaxInt32 {
		return 0, errors.New("SQL Server COUNT Int32 domain exceeded")
	}
	return int32(value.Int64), nil
}

func nativeMyFileCountRow(ctx context.Context, conn *sql.Conn, query string, columns []string, dest []any, args ...any) error {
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
		return errors.New("unexpected statistics projection")
	}
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return errors.New("statistics row missing")
	}
	if err := rows.Scan(dest...); err != nil {
		return err
	}
	if rows.Next() {
		return errors.New("statistics row ambiguous")
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return rows.Close()
}
