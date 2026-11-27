package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var ErrNativeAdminForumReplies = errors.New("native admin forum replies are unavailable or unconfirmed")

// These are already-normalized original control values, not authority. SiteID
// comes from the freshly admitted page, never from the scoped form's tositeid.
type NativeAdminForumRepliesFilter struct {
	Global          bool
	SiteID          int64
	Check           *int64
	DevID           *string
	ClassID, BookID *int64
	Keyword         string
	SearchEvent     bool
	OrderField      string
	OrderType       int
	Page, PageSize  int
}

// The original admin GetList returns a DataSet over wap_bbsre, not GetListVo
// over wap_bbsre_VIEW. Preserve every real table cell and its NULL distinction.
type NativeAdminForumReplyRow struct{ Cells [14]sql.NullString }

type NativeAdminForumRepliesPage struct {
	Filter                NativeAdminForumRepliesFilter
	Total                 int64
	Page, PageSize, Pages int
	Rows                  []NativeAdminForumReplyRow
}

type NativeAdminForumRepliesRepository struct{ Pool NativeAdminDirectPool }

var nativeAdminForumReplyColumns = strings.Split("id,devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,isCheck,HangBiaoShi,isdown,reply", ",")

func NativeAdminForumReplyColumns() []string { return slices.Clone(nativeAdminForumReplyColumns) }

func (r NativeAdminForumReplyRow) Column(name string) (sql.NullString, bool) {
	for i, column := range nativeAdminForumReplyColumns {
		if strings.EqualFold(column, name) {
			return r.Cells[i], true
		}
	}
	return sql.NullString{}, false
}

func cloneNativeAdminForumRepliesFilter(f NativeAdminForumRepliesFilter) NativeAdminForumRepliesFilter {
	if f.Check != nil {
		v := *f.Check
		f.Check = &v
	}
	if f.DevID != nil {
		v := *f.DevID
		f.DevID = &v
	}
	if f.ClassID != nil {
		v := *f.ClassID
		f.ClassID = &v
	}
	if f.BookID != nil {
		v := *f.BookID
		f.BookID = &v
	}
	return f
}

func CloneNativeAdminForumRepliesPage(p NativeAdminForumRepliesPage) NativeAdminForumRepliesPage {
	p.Filter = cloneNativeAdminForumRepliesFilter(p.Filter)
	p.Rows = slices.Clone(p.Rows)
	return p
}

type nativeAdminForumRepliesPlan struct {
	filter       NativeAdminForumRepliesFilter
	where, order string
	args         []any
}

func nativeAdminForumRepliesQueryPlan(f NativeAdminForumRepliesFilter) (nativeAdminForumRepliesPlan, error) {
	f = cloneNativeAdminForumRepliesFilter(f)
	if !utf8.ValidString(f.Keyword) || f.DevID != nil && !utf8.ValidString(*f.DevID) ||
		f.Check != nil && *f.Check != 0 && *f.Check != 1 || !f.Global && (f.SiteID <= 0 || f.DevID != nil) ||
		f.Page < 1 || int64(f.Page) > math.MaxInt32 || f.PageSize < 1 || int64(f.PageSize) > math.MaxInt32 ||
		f.OrderType != 0 && f.OrderType != 1 {
		return nativeAdminForumRepliesPlan{}, ErrAdminForumInput
	}
	if f.OrderField == "" {
		f.OrderField = "id"
	}
	allowed := []string{"id", "ischeck", "classid", "bookid", "nickname", "redate"}
	if f.Global {
		allowed = append(allowed, "devid")
	}
	if !slices.Contains(allowed, f.OrderField) {
		return nativeAdminForumRepliesPlan{}, ErrAdminForumInput
	}
	p := nativeAdminForumRepliesPlan{filter: f, where: "1=1"}
	if !f.Global {
		p.where = "`devid`=?"
		p.args = append(p.args, strconv.FormatInt(f.SiteID, 10))
	}
	add := func(column string, value any) { p.where += " AND `" + column + "`=?"; p.args = append(p.args, value) }
	if f.Check != nil {
		add("ischeck", *f.Check)
	}
	if f.Global && f.DevID != nil {
		add("devid", *f.DevID)
	}
	if f.ClassID != nil {
		add("classid", *f.ClassID)
	}
	if f.BookID != nil {
		add("bookid", *f.BookID)
	}
	if f.Keyword != "" && (f.Global || f.SearchEvent) {
		// Both original Search handlers omit parentheses. The suffix-only LIKE
		// and that precedence are observable; neither is silently repaired here.
		if f.SearchEvent {
			p.where += " AND `nickname` LIKE ? OR `content` LIKE ?"
		} else {
			p.where += " AND (`nickname` LIKE ? OR `content` LIKE ?)"
		}
		p.args = append(p.args, "%"+f.Keyword, "%"+f.Keyword)
	}
	direction := "ASC"
	if f.OrderType == 1 {
		direction = "DESC"
	}
	p.order = "`" + f.OrderField + "` " + direction
	return p, nil
}

func nativeAdminForumRepliesGuard(ctx context.Context, conn *sql.Conn, binding NativeMemberCommonEffectsBinding) error {
	if err := guardNativeAdminDirectBinding(ctx, conn, binding); err != nil {
		return err
	}
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `wap_bbsre`").Scan(&name, &ddl); err != nil {
		return err
	}
	if name != "wap_bbsre" || !bookReplyAddDDLProven(strings.ReplaceAll(ddl, "\r\n", "\n")) {
		return ErrNativeAdminForumReplies
	}
	return ctx.Err()
}

func nativeAdminForumRepliesProjection() string {
	parts := make([]string, len(nativeAdminForumReplyColumns))
	for i, name := range nativeAdminForumReplyColumns {
		parts[i] = "CAST(`" + name + "` AS BINARY) AS `" + name + "`"
	}
	return strings.Join(parts, ",")
}

func nativeAdminForumReplyValidate(row NativeAdminForumReplyRow) error {
	for i, cell := range row.Cells {
		if !cell.Valid {
			if cell.String != "" || i == 0 || i == 9 {
				return ErrNativeAdminForumReplies
			}
			continue
		}
		if !utf8.ValidString(cell.String) {
			return ErrNativeAdminForumReplies
		}
		switch i {
		case 1, 3, 6:
		case 7:
			if _, err := nativeAdminDirectRawDate(cell.String); err != nil {
				return err
			}
		default:
			bits := 64
			if i == 8 || i == 11 {
				bits = 32
			}
			if i == 9 {
				bits = 16
			}
			n, err := strconv.ParseInt(cell.String, 10, bits)
			if err != nil || strconv.FormatInt(n, 10) != cell.String {
				return errors.Join(ErrNativeAdminForumReplies, err)
			}
		}
	}
	return nil
}

func nativeAdminForumRepliesCount(ctx context.Context, conn *sql.Conn, p nativeAdminForumRepliesPlan) (total int64, err error) {
	rows, err := conn.QueryContext(ctx, "SELECT COUNT(`id`) AS `total` FROM `wap_bbsre` WHERE "+p.where, p.args...)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"total"}) || !rows.Next() {
		return 0, errors.Join(ErrNativeAdminForumReplies, err, rows.Err())
	}
	if err := rows.Scan(&total); err != nil {
		return 0, err
	}
	if total < 0 || total > math.MaxInt32 || rows.Next() {
		return 0, ErrNativeAdminForumReplies
	}
	return total, errors.Join(rows.Err(), ctx.Err())
}

func nativeAdminForumRepliesRows(ctx context.Context, conn *sql.Conn, p nativeAdminForumRepliesPlan, total, offset int64) (out []NativeAdminForumReplyRow, err error) {
	query := "SELECT " + nativeAdminForumRepliesProjection() + " FROM `wap_bbsre` WHERE " + p.where + " ORDER BY " + p.order + " LIMIT ? OFFSET ?"
	args := append(slices.Clone(p.args), p.filter.PageSize, offset)
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, rows.Close())
		if err != nil {
			out = nil
		}
	}()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminForumReplyColumns) {
		return nil, errors.Join(ErrNativeAdminForumReplies, err)
	}
	for rows.Next() {
		if len(out) >= p.filter.PageSize || int64(len(out)) >= total {
			return nil, ErrNativeAdminForumReplies
		}
		var row NativeAdminForumReplyRow
		dest := make([]any, len(row.Cells))
		for i := range row.Cells {
			dest[i] = &row.Cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if err := nativeAdminForumReplyValidate(row); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, errors.Join(rows.Err(), ctx.Err())
}

// The page consumer must perform original bbs function/license admission,
// fresh role/password checks before this read, and fresh revalidation before
// exposing it. This repository never guesses a manager role from the filter.
func (r NativeAdminForumRepliesRepository) List(ctx context.Context, f NativeAdminForumRepliesFilter) (out NativeAdminForumRepliesPage, err error) {
	p, err := nativeAdminForumRepliesQueryPlan(f)
	if err != nil {
		return out, err
	}
	conn, leased, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil {
			out = NativeAdminForumRepliesPage{}
		}
	}()
	if err := nativeAdminForumRepliesGuard(leased, conn, r.Pool.Binding); err != nil {
		return out, err
	}
	total, err := nativeAdminForumRepliesCount(leased, conn, p)
	if err != nil {
		return out, err
	}
	list, offset, err := nativeAdminGlobalForumPager(total, NativeAdminGlobalForumFilter{Page: f.Page, PageSize: f.PageSize})
	if err != nil {
		return out, err
	}
	rows, err := nativeAdminForumRepliesRows(leased, conn, p, total, offset)
	if err != nil {
		return out, err
	}
	if err := nativeAdminForumRepliesGuard(leased, conn, r.Pool.Binding); err != nil {
		return out, err
	}
	p.filter.Page = list.Page
	return NativeAdminForumRepliesPage{Filter: p.filter, Total: total, Page: list.Page, PageSize: list.PageSize, Pages: list.Pages, Rows: rows}, nil
}
