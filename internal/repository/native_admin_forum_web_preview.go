package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
)

var ErrNativeAdminForumWebPreview = errors.New("native WEB forum preview is unavailable or unconfirmed")

const NativeAdminForumWebPreviewPageSize = 30

// These nullable database strings are the original Repeater values. They are
// not BookView/UBB output and must not be run through the public WAP converter.
type NativeAdminForumWebPreviewPost struct {
	ID, SiteID                                                                      int64
	Title, Author, Publisher, Date, ReplyCount, SignInPoints, RewardPoints, Content sql.NullString
}

type NativeAdminForumWebPreviewReply struct {
	ID, BookID                       int64
	Floor                            int64
	Nickname, Date, IsCheck, Content sql.NullString
}

type NativeAdminForumWebPreviewPage struct {
	BookID                int64
	Post                  *NativeAdminForumWebPreviewPost
	Replies               []NativeAdminForumWebPreviewReply
	Total                 int64
	Page, Pages, PageSize int
}

func CloneNativeAdminForumWebPreviewPage(page NativeAdminForumWebPreviewPage) NativeAdminForumWebPreviewPage {
	if page.Post != nil {
		post := *page.Post
		page.Post = &post
	}
	page.Replies = slices.Clone(page.Replies)
	return page
}

// Role00 reads the original global ID. Other admitted WEB roles scope only the
// top post to SiteID. Replies and click retain the original bookid predicate.
type NativeAdminForumWebPreviewScope struct {
	SiteID, ActorID, BookID int64
	Role                    string
	Page                    int
	Initial                 bool
}

func NativeAdminForumWebPreviewScopeValid(scope NativeAdminForumWebPreviewScope) bool {
	return scope.SiteID > 0 && scope.ActorID > 0 && scope.BookID > 0 && scope.Page >= 1 &&
		int64(scope.Page) <= math.MaxInt32 && (scope.Role == "00" || scope.Role == "01" || scope.Role == "03" || scope.Role == "04")
}

type NativeAdminForumWebPreviewRepository struct{ Pool NativeAdminDirectPool }

const nativeAdminForumWebPreviewTopSQL = "SELECT `id`,`userid`,CAST(`book_title` AS CHAR),CAST(`book_author` AS CHAR),CAST(`book_pub` AS CHAR),CAST(`book_date` AS CHAR),CAST(`book_re` AS CHAR),CAST(`reShow` AS CHAR),CAST(`sendMoney` AS CHAR),CAST(`book_content` AS CHAR) FROM `wap_bbs` WHERE `id`=?"
const nativeAdminForumWebPreviewCountSQL = "SELECT COUNT(*) FROM `wap_bbsre` WHERE `bookid`=?"
const nativeAdminForumWebPreviewRepliesSQL = "SELECT `id`,`bookid`,CAST(`nickname` AS CHAR),CAST(`redate` AS CHAR),CAST(`ischeck` AS CHAR),CAST(`content` AS CHAR) FROM `wap_bbsre` WHERE `bookid`=? ORDER BY `id` DESC LIMIT ? OFFSET ?"
const nativeAdminForumWebPreviewClickSQL = "UPDATE `wap_bbs` SET `book_click`=`book_click`+1 WHERE `id`=?"

func nativeAdminForumWebPreviewSchema(ctx context.Context, conn *sql.Conn) error {
	for _, item := range []struct {
		name  string
		valid func(string) bool
	}{{"wap_bbs", onlineBBSViewDDLProven}, {"wap_bbsre", bookReplyAddDDLProven}} {
		var name, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+item.name+"`").Scan(&name, &ddl); err != nil {
			return err
		}
		if name != item.name || !item.valid(ddl) {
			return ErrNativeAdminForumWebPreview
		}
	}
	return nil
}

func (r NativeAdminForumWebPreviewRepository) Read(ctx context.Context, scope NativeAdminForumWebPreviewScope) (out NativeAdminForumWebPreviewPage, err error) {
	if !NativeAdminForumWebPreviewScopeValid(scope) {
		return out, ErrNativeAdminForumWebPreview
	}
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() {
		err = errors.Join(err, conn.Close())
		if err != nil {
			out = NativeAdminForumWebPreviewPage{}
		}
	}()
	if err = nativeAdminForumWebPreviewSchema(ctx, conn); err != nil {
		return out, err
	}
	query, args := nativeAdminForumWebPreviewTopSQL, []any{scope.BookID}
	if scope.Role != "00" {
		query += " AND `userid`=?"
		args = append(args, scope.SiteID)
	}
	post := NativeAdminForumWebPreviewPost{}
	err = conn.QueryRowContext(ctx, query, args...).Scan(&post.ID, &post.SiteID, &post.Title, &post.Author, &post.Publisher, &post.Date, &post.ReplyCount, &post.SignInPoints, &post.RewardPoints, &post.Content)
	if err == nil {
		if post.ID != scope.BookID || post.SiteID <= 0 || scope.Role != "00" && post.SiteID != scope.SiteID {
			return out, ErrNativeAdminForumWebPreview
		}
		out.Post = &post
	} else if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	err = nil
	out.BookID, out.PageSize, out.Page, out.Pages = scope.BookID, NativeAdminForumWebPreviewPageSize, scope.Page, 1
	if err = conn.QueryRowContext(ctx, nativeAdminForumWebPreviewCountSQL, scope.BookID).Scan(&out.Total); err != nil {
		return out, err
	}
	if out.Total < 0 || out.Total > math.MaxInt32 {
		return out, ErrNativeAdminForumWebPreview
	}
	if out.Total > 0 {
		out.Pages = int((out.Total-1)/int64(out.PageSize) + 1)
	}
	if out.Page > out.Pages {
		out.Page = out.Pages
	}
	offset := int64(out.Page-1) * int64(out.PageSize)
	rows, err := conn.QueryContext(ctx, nativeAdminForumWebPreviewRepliesSQL, scope.BookID, out.PageSize, offset)
	if err != nil {
		return out, err
	}
	out.Replies = []NativeAdminForumWebPreviewReply{}
	var previous int64 = math.MaxInt64
	for rows.Next() {
		reply := NativeAdminForumWebPreviewReply{Floor: offset + int64(len(out.Replies)) + 1}
		if err = rows.Scan(&reply.ID, &reply.BookID, &reply.Nickname, &reply.Date, &reply.IsCheck, &reply.Content); err != nil {
			break
		}
		if reply.ID <= 0 || reply.BookID != scope.BookID || len(out.Replies) != 0 && reply.ID >= previous || len(out.Replies) >= out.PageSize {
			err = ErrNativeAdminForumWebPreview
			break
		}
		previous = reply.ID
		out.Replies = append(out.Replies, reply)
	}
	err = errors.Join(err, rows.Err(), rows.Close())
	if err != nil {
		return out, err
	}
	return out, nil
}

// Called after successful first-load binding only. Pager POST never increments.
// SQL NULL click stays NULL, exactly as book_click=book_click+1 in the original.
func (r NativeAdminForumWebPreviewRepository) IncrementInitialClick(ctx context.Context, scope NativeAdminForumWebPreviewScope) (err error) {
	if !NativeAdminForumWebPreviewScopeValid(scope) || !scope.Initial {
		return ErrNativeAdminForumWebPreview
	}
	conn, ctx, cancel, err := r.Pool.OpenCommand(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	var name, ddl string
	if err = conn.QueryRowContext(ctx, "SHOW CREATE TABLE `wap_bbs`").Scan(&name, &ddl); err != nil {
		return err
	}
	if name != "wap_bbs" || !onlineBBSViewDDLProven(ddl) {
		return ErrNativeAdminForumWebPreview
	}
	// The existing write metadata guard rejects temporary shadows, triggers,
	// generated cells and unsafe table effects before the single original SET.
	if err = guardWAPWriteTableMetadata(ctx, conn, "wap_bbs", onlineBBSViewDDLProven, r.Pool.Binding.Schema); err != nil {
		return err
	}
	var foreign int64
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbs') OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME='wap_bbs')").Scan(&foreign); err != nil {
		return err
	}
	if foreign != 0 {
		return ErrNativeAdminForumWebPreview
	}
	result, err := conn.ExecContext(ctx, nativeAdminForumWebPreviewClickSQL, scope.BookID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count < 0 || count > 1 {
		return ErrNativeAdminForumWebPreview
	}
	return nil
}
