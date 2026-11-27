package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeForumPublic = errors.New("native forum public query unavailable or unconfirmed")

type NativeForumPublicQuery struct {
	SiteID, ClassID, Page, Size, TotalHint int64
	Search, Latest                         bool
	SubType                                string
	LatestTotal                            *int64
	LatestWindow                           bool
	LatestOffset                           int64
	Type, Key                              string
	NumericKey                             *int64
	NoMatch                                bool
}
type NativeForumPublicPost struct {
	ID, SiteID, ClassID, Views, Replies, Top, Good, Topic, Lock, Bounty, Vote, Down, Gift int64
	Title, Author, AuthorID, Date                                                         string
}
type NativeForumPublicList struct {
	Posts, Pinned            []NativeForumPublicPost
	Total, Page, Pages, Size int64
}
type NativeForumPublicRepository struct {
	DB, CommandDB *sql.DB
	Timeout       time.Duration
	Binding       NativeMemberCommonEffectsBinding
}

func nativeForumPredicate(q NativeForumPublicQuery) (string, []any, error) {
	if q.SiteID <= 0 || q.ClassID < 0 || q.Search && q.Latest {
		return "", nil, ErrNativeForumPublic
	}
	where := "b.`userid`=? AND COALESCE(b.`ischeck`,0)=0"
	if q.Latest {
		where = "b.`ischeck`=0 AND b.`userid`=?"
	}
	args := []any{q.SiteID}
	if !q.Search {
		if q.ClassID == 0 && !q.Latest {
			return "", nil, ErrNativeForumPublic
		}
		if q.Latest && q.ClassID != 0 {
			where += " AND b.`book_classid` IN (SELECT c.`classid` FROM `class` c WHERE c.`childid`=? UNION SELECT ?)"
			args = append(args, q.ClassID, q.ClassID)
		} else if !q.Latest {
			where += " AND b.`book_classid`=?"
			args = append(args, q.ClassID)
		}
	} else if q.ClassID != 0 {
		where += " AND (b.`book_classid`=? OR b.`book_classid` IN (SELECT c.`classid` FROM `class` c WHERE c.`childid`=?))"
		args = append(args, q.ClassID, q.ClassID)
	}
	if q.NoMatch {
		where += " AND 1=0"
		return where, args, nil
	}
	if q.Search && strings.TrimSpace(q.Key) != "" {
		switch q.Type {
		case "title", "author":
			column := "book_title"
			if q.Type == "author" {
				column = "book_author"
			}
			where += " AND b.`" + column + "` LIKE ? ESCAPE '!'"
			literal := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(q.Key)
			args = append(args, "%"+literal+"%")
		case "days":
			if q.NumericKey == nil {
				return "", nil, ErrNativeForumPublic
			}
			where += " AND DATEDIFF(CURRENT_DATE(),DATE(b.`book_date`)) < ?"
			args = append(args, *q.NumericKey)
		case "pub":
			if q.NumericKey == nil {
				return "", nil, ErrNativeForumPublic
			}
			where += " AND CAST(b.`book_pub` AS SIGNED)=?"
			args = append(args, *q.NumericKey)
		case "", "content":
		default:
			return "", nil, ErrNativeForumPublic
		}
	}
	return where, args, nil
}
func (r NativeForumPublicRepository) open(ctx context.Context) (*sql.Conn, context.Context, func(), error) {
	if ctx == nil || r.DB == nil || r.Timeout <= 0 || r.Binding.ServerUUID == "" || r.Binding.Schema == "" || r.Binding.Actor == "" {
		return nil, ctx, func() {}, ErrNativeForumPublic
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		cancel()
		return nil, ctx, func() {}, err
	}
	close := func() { _ = conn.Close(); cancel() }
	var server, catalog, actor, client, connection, results, zone, roles, mode string
	var auto int
	err = conn.QueryRowContext(ctx, nativeMemberOnlineBindingSQL).Scan(&server, &catalog, &actor, &auto, &client, &connection, &results, &zone, &roles, &mode)
	strict := slices.Contains(strings.Split(mode, ","), "STRICT_TRANS_TABLES") || slices.Contains(strings.Split(mode, ","), "STRICT_ALL_TABLES")
	if err == nil && (server != r.Binding.ServerUUID || catalog != r.Binding.Schema || actor != r.Binding.Actor || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || zone != "+08:00" || roles != "NONE" || !strict) {
		err = ErrNativeForumPublic
	}
	if err == nil {
		for _, table := range []string{"wap_bbs", "class"} {
			var name, ddl string
			if err = conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
				break
			}
			// These tables are read-only here. Preserve both complete restored
			// witnesses without widening any shared writer's schema contract.
			if name != table || table == "wap_bbs" && !wapBBSXiNuHanDDLProven(ddl) && !onlineBBSViewDDLProven(ddl) || table == "class" && !linkReturnClassDDLProven(ddl) {
				err = ErrNativeForumPublic
				break
			}
		}
	}
	if err != nil {
		close()
		return nil, ctx, func() {}, err
	}
	return conn, ctx, close, nil
}

const nativeForumPostColumns = "id,userid,book_classid,book_title,book_author,book_pub,book_date,book_re,book_click,book_top,book_good,topic,islock,sendMoney,isvote,isdown,freeMoney"
const nativeForumPostProjection = "b.`id`,b.`userid`,b.`book_classid`,b.`book_title`,b.`book_author`,b.`book_pub`,DATE_FORMAT(b.`book_date`,'%Y-%m-%d %H:%i:%s') AS `book_date`,COALESCE(b.`book_re`,0) AS `book_re`,COALESCE(b.`book_click`,0) AS `book_click`,COALESCE(b.`book_top`,0) AS `book_top`,COALESCE(b.`book_good`,0) AS `book_good`,COALESCE(b.`topic`,0) AS `topic`,COALESCE(b.`islock`,0) AS `islock`,COALESCE(b.`sendMoney`,0) AS `sendMoney`,COALESCE(b.`isvote`,0) AS `isvote`,COALESCE(b.`isdown`,0) AS `isdown`,COALESCE(b.`freeMoney`,0) AS `freeMoney`"

func nativeForumReadPosts(ctx context.Context, conn *sql.Conn, q NativeForumPublicQuery, where string, args []any, order string, limit bool) ([]NativeForumPublicPost, error) {
	query := "SELECT " + nativeForumPostProjection + " FROM `wap_bbs` b WHERE " + where + " ORDER BY " + order
	if limit {
		query += " LIMIT ? OFFSET ?"
		offset := int64(0)
		if q.LatestWindow {
			offset = q.LatestOffset
		} else if q.Page > 0 {
			offset = (q.Page - 1) * q.Size
		}
		args = append(slices.Clone(args), q.Size, offset)
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, strings.Split(nativeForumPostColumns, ",")) {
		return nil, errors.Join(ErrNativeForumPublic, err)
	}
	var out []NativeForumPublicPost
	for rows.Next() {
		var post NativeForumPublicPost
		var title, author, pub sql.NullString
		if err := rows.Scan(&post.ID, &post.SiteID, &post.ClassID, &title, &author, &pub, &post.Date, &post.Replies, &post.Views, &post.Top, &post.Good, &post.Topic, &post.Lock, &post.Bounty, &post.Vote, &post.Down, &post.Gift); err != nil {
			return nil, err
		}
		if post.ID <= 0 || post.SiteID != q.SiteID || post.ClassID < 0 || !title.Valid || !author.Valid || !pub.Valid {
			return nil, ErrNativeForumPublic
		}
		post.Title, post.Author, post.AuthorID = title.String, author.String, pub.String
		if _, err := time.Parse("2006-01-02 15:04:05", post.Date); err != nil {
			return nil, ErrNativeForumPublic
		}
		out = append(out, post)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

// Ordinary/search queries observe a real count. Latest preserves shownew's
// caller-supplied total and nested TOP window; it never mutates author counts.
func (r NativeForumPublicRepository) Query(ctx context.Context, q NativeForumPublicQuery) (out NativeForumPublicList, err error) {
	if q.Size < 1 || q.Latest && q.Size > math.MaxInt32 || !q.Latest && q.Size > 100 || q.Latest && (q.Page < math.MinInt32 || q.Page > math.MaxInt32) || !q.Latest && (q.Page < 1 || q.Page > 1000) || q.Latest && q.LatestTotal != nil && (*q.LatestTotal < math.MinInt32 || *q.LatestTotal > math.MaxInt32) {
		return out, ErrNativeForumPublic
	}
	where, args, err := nativeForumPredicate(q)
	if err != nil {
		return out, err
	}
	conn, ctx, close, err := r.open(ctx)
	if err != nil {
		return out, err
	}
	defer close()
	if q.Search && q.Type == "pub" && q.NumericKey != nil && !q.NoMatch {
		base := q
		base.Type = "content"
		baseWhere, baseArgs, err := nativeForumPredicate(base)
		if err != nil {
			return out, err
		}
		rows, err := conn.QueryContext(ctx, "SELECT b.`book_pub` FROM `wap_bbs` b WHERE "+baseWhere, baseArgs...)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var pub sql.NullString
			if err := rows.Scan(&pub); err != nil {
				rows.Close()
				return out, err
			}
			if pub.Valid {
				if _, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(pub.String)); err != nil {
					rows.Close()
					return out, ErrNativeForumPublic
				}
			}
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return out, err
		}
	}
	if q.Latest && q.LatestTotal != nil {
		out.Total = *q.LatestTotal
	} else if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_bbs` b WHERE "+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	if out.Total < 0 || q.Latest && out.Total > math.MaxInt32 {
		return out, ErrNativeForumPublic
	}
	out.Size = q.Size
	out.Pages = out.Total / q.Size
	if out.Total%q.Size != 0 {
		out.Pages++
	}
	out.Page = q.Page
	if q.Latest {
		out.Page, err = auth.WAPCheckCurrentPage(out.Total, out.Size, out.Page)
		if err != nil {
			return out, err
		}
	} else if out.Total == 0 {
		out.Page = 0
	} else if out.Page > out.Pages {
		out.Page = out.Pages
	}
	q.Page = out.Page
	if !q.Search && !q.Latest && out.Page == 1 {
		pinWhere := "b.`userid`=? AND COALESCE(b.`ischeck`,0)=0 AND ((b.`book_classid`=? AND b.`book_top`=1) OR b.`book_top`=2)"
		out.Pinned, err = nativeForumReadPosts(ctx, conn, q, pinWhere, []any{q.SiteID, q.ClassID}, "b.`book_top` DESC", false)
		if err != nil {
			return out, err
		}
	}
	order := "b.`id` DESC,b.`HangBiaoShi` ASC"
	if !q.Search && !q.Latest {
		where += " AND b.`book_top`=0"
		order = "b.`redate` DESC,b.`HangBiaoShi` ASC"
	}
	if q.Latest {
		if out.Page == 0 {
			q.LatestWindow, q.LatestOffset, q.Size, q.Page = true, 0, 0, 1
		} else {
			first, last, err := bbsListPageWindow(int32(out.Total), int32(out.Size), int32(out.Page-1))
			if err != nil {
				return out, err
			}
			q.LatestWindow, q.LatestOffset, q.Size, q.Page = true, int64(first), int64(last), 1
		}
	} else if out.Page == 0 {
		q.Size = 0
	}
	out.Posts, err = nativeForumReadPosts(ctx, conn, q, where, args, order, true)
	return out, err
}

func (r NativeForumPublicRepository) UpdateAuthorCount(ctx context.Context, site, user, total int64) (receipt NativeMemberCommonEffectsReceipt, err error) {
	receipt.Stage = "forum-author-count"
	if site <= 0 || user < 0 || total < 0 {
		return receipt, ErrNativeForumPublic
	}
	common := NativeMemberCommonEffectsRepository{DB: r.CommandDB, Timeout: r.Timeout, Binding: r.Binding}
	conn, ctx, close, err := common.open(ctx, r.Binding, "user")
	if err != nil {
		return receipt, err
	}
	defer close()
	query := "SELECT * FROM `user` WHERE `siteid`=? AND `userid`=? LIMIT 2"
	before, err := nativeCommonRead(ctx, conn, query, site, user)
	if err != nil || len(before) > 1 {
		return receipt, errors.Join(ErrNativeForumPublic, err)
	}
	if len(before) == 0 {
		receipt.Attempted = true
		result, err := conn.ExecContext(ctx, "UPDATE `user` SET `bbsCount`=? WHERE `siteid`=? AND `userid`=?", total, site, user)
		if err != nil {
			return receipt, err
		}
		receipt.Affected, err = result.RowsAffected()
		if err != nil || receipt.Affected != 0 {
			return receipt, errors.Join(ErrNativeForumPublic, err)
		}
		after, err := nativeCommonRead(ctx, conn, query, site, user)
		if err != nil || len(after) != 0 {
			return receipt, errors.Join(ErrNativeForumPublic, err)
		}
		receipt.Confirmed = true
		return receipt, nil
	}
	column, err := nativeCommonColumn(before[0], "bbsCount")
	if err != nil {
		return receipt, err
	}
	stored := before[0].values[column]
	var old any
	if stored.Valid {
		old = stored.String
	}
	receipt.Attempted = true
	result, err := conn.ExecContext(ctx, "UPDATE `user` SET `bbsCount`=? WHERE `siteid`=? AND `userid`=? AND `bbsCount` <=> ?", total, site, user, old)
	if err != nil {
		return receipt, err
	}
	receipt.Affected, err = result.RowsAffected()
	if err != nil || receipt.Affected < 0 || receipt.Affected > 1 {
		return receipt, errors.Join(ErrNativeForumPublic, err)
	}
	expected := before[0]
	expected.values = slices.Clone(expected.values)
	expected.values[column] = sql.NullString{String: strconv.FormatInt(total, 10), Valid: true}
	after, err := nativeCommonRead(ctx, conn, query, site, user)
	if err != nil || len(after) != 1 || !nativeCommonSame(expected, after[0]) {
		return receipt, errors.Join(ErrNativeForumPublic, err)
	}
	receipt.Confirmed = true
	return receipt, nil
}
