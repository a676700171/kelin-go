package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"kelin-go/internal/auth"
)

// Reproduce the captured original UserVO_View fields explicitly, without a
// permission-dependent SELECT from an unproven currently installed SQL VIEW.
// Every constituent table is qualified and verified on the same read lease.
// The original userid-only account join is additionally scoped to this site.
func (r NativeForumReplyRepository) replyProfile(ctx context.Context, conn *sql.Conn, site, user int64) (*auth.UserInfo, error) {
	if site <= 0 || user < 0 || conn == nil {
		return nil, auth.ErrNativeForumReply
	}
	users, err := r.table("user")
	if err != nil {
		return nil, err
	}
	types, err := r.table("wap2_smalltype")
	if err != nil {
		return nil, err
	}
	online, err := r.table("fcount")
	if err != nil {
		return nil, err
	}
	query := "SELECT u.`userid`,u.`siteid`,u.`sex`,u.`city`,u.`money`,u.`expR`,u.`headimg`,IFNULL(s.`subclassName`,''),CASE WHEN EXISTS(SELECT 1 FROM " + online + " f WHERE f.`userid`=u.`userid` AND f.`fuserid`=u.`siteid`) THEN '1' ELSE '0' END,DATE_FORMAT(u.`endTime`,'%Y-%m-%d %H:%i:%s.%f') FROM " + users + " u LEFT OUTER JOIN " + types + " s ON u.`SessionTimeout`=s.`id` WHERE u.`siteid`=? AND u.`userid`=? LIMIT 2"
	rows, err := conn.QueryContext(ctx, query, site, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var cells [10]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	if err := rows.Scan(dest...); err != nil {
		return nil, err
	}
	if rows.Next() {
		return nil, auth.ErrNativeForumReply
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return nativeReplyProfileCells(cells, site, user)
}

func nativeReplyProfileCells(cells [10]sql.NullString, site, user int64) (*auth.UserInfo, error) {
	out := &auth.UserInfo{EndTime: time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)}
	for _, field := range []struct {
		index  int
		target *int64
	}{{0, &out.UserID}, {1, &out.SiteID}, {2, &out.Sex}, {4, &out.Money}, {5, &out.Expr}} {
		if cells[field.index].Valid && cells[field.index].String != "" {
			n, err := strconv.ParseInt(cells[field.index].String, 10, 64)
			if err != nil {
				return nil, err
			}
			*field.target = n
		}
	}
	if out.SiteID != site || out.UserID != user {
		return nil, auth.ErrNativeForumReply
	}
	out.City, out.HeadImg, out.IDName, out.IsOnline = cells[3].String, cells[6].String, cells[7].String, cells[8].String
	if cells[9].Valid && cells[9].String != "" {
		date, err := time.Parse("2006-01-02 15:04:05.999999", cells[9].String)
		if err != nil {
			return nil, err
		}
		out.EndTime = date
	}
	return out, nil
}
