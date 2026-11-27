// Staged implementation: package repository, not compiled or registered.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var ErrNativeAdminDirectForum = errors.New("native admin forum read is unavailable or unconfirmed")

// The native controller must supply a proven, freshly authorized site/filter.
// Parameters are not authorization. No moderation/write interface is exposed.
type NativeAdminDirectForumRepository struct{ Pool NativeAdminDirectPool }

func nativeAdminDirectForumFailure(stage string, cause error) error {
	if cause == nil {
		return fmt.Errorf("%w: %s", ErrNativeAdminDirectForum, stage)
	}
	return fmt.Errorf("%w: %s: %w", ErrNativeAdminDirectForum, stage, cause)
}

func (r NativeAdminDirectForumRepository) open(ctx context.Context, systype bool) (*sql.Conn, context.Context, context.CancelFunc, error) {
	conn, ctx, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return nil, ctx, cancel, err
	}
	tables := []struct {
		name   string
		proven func(string) bool
	}{{"wap_bbs", onlineBBSViewDDLProven}, {"class", linkReturnClassDDLProven}}
	if systype {
		tables = append(tables, struct {
			name   string
			proven func(string) bool
		}{"systype", linkClassConfigAllSystypeDDLProven})
	}
	for _, expected := range tables {
		var table, ddl string
		if err = conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+expected.name+"`").Scan(&table, &ddl); err != nil {
			break
		}
		if table != expected.name || !expected.proven(ddl) {
			err = nativeAdminDirectForumFailure("complete "+expected.name+" read DDL", nil)
			break
		}
	}
	if err != nil {
		err = errors.Join(err, conn.Close())
		cancel()
		return nil, ctx, cancel, err
	}
	return conn, ctx, cancel, nil
}

// typepath is the existing database module identity, not an ASPX route alias.
const nativeAdminDirectForumClassesSQL = "SELECT c.`classid` AS `classid`,COALESCE(c.`classname`,'') AS `classname`,COALESCE(c.`adminusername`,'') AS `adminusername`,c.`userid` AS `userid` FROM `class` c INNER JOIN `systype` s ON c.`typeid`=s.`typeid` WHERE c.`userid`=? AND LOWER(s.`typepath`)='bbs/index.aspx' ORDER BY c.`classid`"

// Classes is the server-internal candidate list. The controller must apply its
// freshly proven class permissions before publishing a restricted user's menu.
func (r NativeAdminDirectForumRepository) Classes(ctx context.Context, siteID int64) (out []AdminForumClass, err error) {
	if siteID <= 0 {
		return nil, ErrAdminForumInput
	}
	conn, ctx, cancel, err := r.open(ctx, true)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, conn.Close())
		if err != nil {
			out = nil
		}
	}()
	rows, err := conn.QueryContext(ctx, nativeAdminDirectForumClassesSQL, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"classid", "classname", "adminusername", "userid"}) {
		return nil, nativeAdminDirectForumFailure("complete class projection", err)
	}
	var previous int64
	for rows.Next() {
		var item AdminForumClass
		var owner int64
		if err := rows.Scan(&item.ID, &item.Name, &item.Admin, &owner); err != nil {
			return nil, err
		}
		if owner != siteID || item.ID <= previous || !utf8.ValidString(item.Name) || !utf8.ValidString(item.Admin) {
			return nil, nativeAdminDirectForumFailure("class site/ordered unique ID/Unicode", nil)
		}
		previous = item.ID
		out = append(out, item)
	}
	if err := errors.Join(rows.Err(), rows.Close(), ctx.Err()); err != nil {
		return nil, err
	}
	return out, nil
}

func nativeAdminDirectForumFilter(siteID int64, filter AdminForumFilter) (AdminForumFilter, string, []any, error) {
	if !utf8.ValidString(filter.Keyword) || len(legacy.TextFromString(filter.Keyword)) > 200 {
		return filter, "", nil, ErrAdminForumInput
	}
	filter.AllowedClasses = slices.Clone(filter.AllowedClasses)
	if filter.StorageKeyword != nil {
		value := *filter.StorageKeyword
		if !utf8.ValidString(value) {
			return filter, "", nil, ErrAdminForumInput
		}
		// Keep the real storage-normalized spelling, including SQL LIKE wildcards
		// and possible entity expansion. Do not impose the raw 200-unit UI limit
		// on the separately normalized storage keyword or mutate caller input.
		filter.StorageKeyword = &value
	}
	where, args, err := adminForumWhere(siteID, filter)
	return filter, where, args, err
}

var nativeAdminDirectForumColumns = strings.Split("id,userid,book_classid,book_title,book_author,book_pub,classname,adminusername,book_date,whylock,book_re,book_click,book_top,book_good,ischeck,islock", ",")

// Existing list display expressions, with explicit aliases for scan integrity.
const nativeAdminDirectForumProjection = "b.`id` AS `id`,b.`userid` AS `userid`,COALESCE(b.`book_classid`,0) AS `book_classid`,COALESCE(b.`book_title`,'') AS `book_title`,COALESCE(b.`book_author`,'') AS `book_author`,COALESCE(b.`book_pub`,'') AS `book_pub`,COALESCE(c.`classname`,'') AS `classname`,COALESCE(c.`adminusername`,'') AS `adminusername`,COALESCE(CAST(b.`book_date` AS CHAR),'') AS `book_date`,COALESCE(b.`whylock`,'') AS `whylock`,COALESCE(b.`book_re`,0) AS `book_re`,COALESCE(b.`book_click`,0) AS `book_click`,COALESCE(b.`book_top`,0) AS `book_top`,COALESCE(b.`book_good`,0) AS `book_good`,COALESCE(b.`ischeck`,0) AS `ischeck`,COALESCE(b.`islock`,0) AS `islock`"

func nativeAdminDirectForumPostValid(post AdminForumPost, siteID int64, filter AdminForumFilter) bool {
	if post.ID <= 0 || post.SiteID != siteID || post.ClassID < 0 || filter.ClassID > 0 && post.ClassID != filter.ClassID || filter.Restricted && !slices.Contains(filter.AllowedClasses, post.ClassID) {
		return false
	}
	for _, value := range []string{post.Title, post.Author, post.AuthorID, post.ClassName, post.ClassAdmin, post.Date, post.WhyLock} {
		if !utf8.ValidString(value) {
			return false
		}
	}
	switch filter.Status {
	case "", "active":
		return post.Check != 2
	case "pending":
		return post.Check == 1
	case "published":
		return post.Check == 0
	case "locked":
		return post.Lock == 1 && post.Check != 2
	case "top":
		return post.Top != 0 && post.Check != 2
	case "good":
		return post.Good != 0 && post.Check != 2
	case "deleted":
		return post.Check == 2
	default:
		return false
	}
}

func (r NativeAdminDirectForumRepository) List(ctx context.Context, siteID int64, filter AdminForumFilter) (out AdminForumList, err error) {
	filter, where, args, err := nativeAdminDirectForumFilter(siteID, filter)
	if err != nil {
		return out, err
	}
	conn, ctx, cancel, err := r.open(ctx, false)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() {
		err = errors.Join(err, conn.Close())
		if err != nil {
			out = AdminForumList{}
		}
	}()
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*)"+adminForumJoin+" WHERE "+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	if out.Total < 0 {
		return out, nativeAdminDirectForumFailure("negative observed count", nil)
	}
	out.PageSize = filter.PageSize
	if out.PageSize <= 0 {
		out.PageSize = 20
	}
	if out.PageSize > 100 {
		out.PageSize = 100
	}
	// Preserve ceil/clamp behavior without overflowing Total+PageSize-1.
	pages := out.Total / int64(out.PageSize)
	if out.Total%int64(out.PageSize) != 0 {
		pages++
	}
	if pages < 1 {
		pages = 1
	}
	if pages > int64(int(^uint(0)>>1)) {
		return out, nativeAdminDirectForumFailure("page count integer domain", nil)
	}
	out.Pages = int(pages)
	out.Page = filter.Page
	if out.Page < 1 {
		out.Page = 1
	}
	if out.Page > out.Pages {
		out.Page = out.Pages
	}
	query := "SELECT " + nativeAdminDirectForumProjection + adminForumJoin + " WHERE " + where + " ORDER BY b.`id` DESC LIMIT ? OFFSET ?"
	values := append(slices.Clone(args), out.PageSize, (int64(out.Page)-1)*int64(out.PageSize))
	rows, err := conn.QueryContext(ctx, query, values...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminDirectForumColumns) {
		return out, nativeAdminDirectForumFailure("complete post projection", err)
	}
	var previous int64
	for rows.Next() {
		post, err := adminForumScan(rows.Scan)
		if err != nil {
			return out, err
		}
		if !nativeAdminDirectForumPostValid(post, siteID, filter) || len(out.Posts) >= out.PageSize || len(out.Posts) != 0 && post.ID >= previous {
			return out, nativeAdminDirectForumFailure("post site/class/status/ordered unique ID/Unicode", nil)
		}
		if post.Date != "" {
			// Latest model/template uses CLR DateTime.ToString display seconds;
			// keep NULL's existing empty display, never manufacture a date.
			post.Date, err = nativeAdminDirectDisplayDate(post.Date)
			if err != nil {
				return out, err
			}
		}
		previous = post.ID
		out.Posts = append(out.Posts, post)
	}
	if err := errors.Join(rows.Err(), rows.Close(), ctx.Err()); err != nil {
		return out, err
	}
	return out, nil
}
