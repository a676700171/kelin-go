package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

// Mode-zero GetTitle reads the base table, without child-class expansion.
type NativeForumTitleQuery struct {
	SiteID, ClassID, Count int64
	Sort                   string
}

const nativeForumTitleColumns = "userid,book_classid,id,book_title"

func nativeForumTitleSQL(q NativeForumTitleQuery) (string, []any, error) {
	if q.SiteID <= 0 || q.ClassID < 0 || q.Count < 0 || q.Count > 99 {
		return "", nil, ErrNativeForumPublic
	}
	where := "`ischeck`=0 AND `userid`=?"
	args := []any{q.SiteID}
	if q.ClassID != 0 {
		where += " AND `book_classid`=?"
		args = append(args, q.ClassID)
	}
	order := "`id` DESC"
	pool := int64(0)
	// The original switch compares strings: "05" is not the "5" branch.
	switch q.Sort {
	case "1":
	case "2":
		order = "`book_click` DESC"
	case "3":
		where += " AND `book_good`=1"
	case "4":
		where += " AND `book_top` IN (1,2)"
	case "5":
		pool = 100
	case "6":
		order = "`book_re` DESC"
	case "7":
		order = "`redate` DESC"
	case "8":
		where += " AND `book_recommend`=1"
	case "9":
		order = "`rank` ASC"
	default:
		pool = 20
	}
	query := "SELECT " + nativeForumTitleColumns + " FROM `wap_bbs` WHERE " + where + " ORDER BY " + order
	if pool != 0 {
		query = "SELECT " + nativeForumTitleColumns + " FROM (" + query + " LIMIT ?) AS `title_pool` ORDER BY RAND() LIMIT ?"
		args = append(args, pool, q.Count)
	} else {
		query += " LIMIT ?"
		args = append(args, q.Count)
	}
	return query, args, nil
}

// Titles shares the real public reader's bound connection and full schema gate.
// It has no count-update or command side effect; even an empty result is SQL-backed.
func (r NativeForumPublicRepository) Titles(ctx context.Context, q NativeForumTitleQuery) ([]NativeForumPublicPost, error) {
	query, args, err := nativeForumTitleSQL(q)
	if err != nil || ctx == nil {
		return nil, errors.Join(ErrNativeForumPublic, err)
	}
	conn, ctx, close, err := r.open(ctx)
	if err != nil {
		return nil, err
	}
	defer close()
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"userid", "book_classid", "id", "book_title"}) {
		return nil, errors.Join(ErrNativeForumPublic, err)
	}
	out := []NativeForumPublicPost{}
	seen := make(map[int64]bool)
	for rows.Next() {
		var post NativeForumPublicPost
		var title sql.NullString
		if err := rows.Scan(&post.SiteID, &post.ClassID, &post.ID, &title); err != nil {
			return nil, err
		}
		if post.SiteID != q.SiteID || post.ClassID < 0 || q.ClassID != 0 && post.ClassID != q.ClassID ||
			post.ID <= 0 || seen[post.ID] || int64(len(out)) >= q.Count {
			return nil, ErrNativeForumPublic
		}
		seen[post.ID] = true
		post.Title = title.String
		out = append(out, post)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return out, nil
}
