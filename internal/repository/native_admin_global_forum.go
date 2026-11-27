package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var ErrNativeAdminGlobalForum = errors.New("native global WEB forum list is unavailable or unconfirmed")

// Parameters are list inputs, not authority. The caller owns fresh global00 admission.
type NativeAdminGlobalForumFilter struct {
	Check *int64
	ClassID, SiteID *int64
	Keyword string
	SearchEvent bool
	OrderField string
	OrderType int
	Page, PageSize int
}

type NativeAdminGlobalForumRow struct {
	Cells [31]sql.NullString
}

type NativeAdminGlobalForumPage struct {
	Filter NativeAdminGlobalForumFilter
	List AdminForumList
	Rows []NativeAdminGlobalForumRow
}

type NativeAdminGlobalForumRepository struct{ Pool NativeAdminDirectPool }

func cloneNativeAdminGlobalForumFilter(filter NativeAdminGlobalForumFilter) NativeAdminGlobalForumFilter {
	if filter.Check != nil { value := *filter.Check; filter.Check = &value }
	if filter.ClassID != nil { value := *filter.ClassID; filter.ClassID = &value }
	if filter.SiteID != nil { value := *filter.SiteID; filter.SiteID = &value }
	return filter
}

// Cells is a value array; cloning Rows therefore also copies every nullable cell.
func CloneNativeAdminGlobalForumPage(page NativeAdminGlobalForumPage) NativeAdminGlobalForumPage {
	page.Filter = cloneNativeAdminGlobalForumFilter(page.Filter)
	page.List.Posts = slices.Clone(page.List.Posts)
	page.Rows = slices.Clone(page.Rows)
	return page
}

var nativeAdminGlobalForumColumns = strings.Split("id,userid,book_classid,book_title,book_author,book_pub,book_content,book_good,book_top,book_re,book_click,book_date,topic,sysid,islock,ischeck,reDate,reShow,suport,oppose,HangBiaoShi,isVote,isdown,sendMoney,classname,freeMoney,freeLeftMoney,freeRule,book_img,MarkSixBetID,MarkSixWin", ",")

func NativeAdminGlobalForumColumns() []string { return slices.Clone(nativeAdminGlobalForumColumns) }

func (row NativeAdminGlobalForumRow) Column(name string) (sql.NullString, bool) {
	i := slices.Index(nativeAdminGlobalForumColumns, name)
	if i < 0 { return sql.NullString{}, false }
	return row.Cells[i], true
}

type nativeAdminGlobalForumColumnMetadata struct {
	name, kind, nullable, defaultText string
	defaultValid, text bool
}

// Exact 31-column metadata from 930462; NULL default and empty default are distinct.
var nativeAdminGlobalForumMetadata = [...]nativeAdminGlobalForumColumnMetadata{
	{"id", "bigint", "NO", "0", true, false},
	{"userid", "bigint", "YES", "0", true, false},
	{"book_classid", "bigint", "YES", "0", true, false},
	{"book_title", "varchar(200)", "YES", "", false, true},
	{"book_author", "varchar(50)", "YES", "", false, true},
	{"book_pub", "varchar(50)", "YES", "", false, true},
	{"book_content", "longtext", "YES", "", false, true},
	{"book_good", "int", "YES", "0", true, false},
	{"book_top", "int", "YES", "0", true, false},
	{"book_re", "bigint", "YES", "0", true, false},
	{"book_click", "bigint", "YES", "0", true, false},
	{"book_date", "datetime", "YES", "", false, false},
	{"topic", "bigint", "NO", "0", true, false},
	{"sysid", "bigint", "YES", "0", true, false},
	{"islock", "bigint", "NO", "0", true, false},
	{"ischeck", "bigint", "NO", "0", true, false},
	{"reDate", "datetime(3)", "YES", "", false, false},
	{"reShow", "int", "YES", "0", true, false},
	{"suport", "bigint", "YES", "0", true, false},
	{"oppose", "bigint", "YES", "0", true, false},
	{"HangBiaoShi", "int", "YES", "", false, false},
	{"isVote", "bigint", "NO", "0", true, false},
	{"isdown", "bigint", "NO", "0", true, false},
	{"sendMoney", "bigint", "NO", "0", true, false},
	{"classname", "varchar(50)", "YES", "", false, true},
	{"freeMoney", "bigint", "YES", "0", true, false},
	{"freeLeftMoney", "bigint", "YES", "0", true, false},
	{"freeRule", "longtext", "YES", "", false, true},
	{"book_img", "varchar(200)", "YES", "", false, true},
	{"MarkSixBetID", "bigint", "YES", "", false, false},
	{"MarkSixWin", "int", "YES", "", false, false},
}

var nativeAdminGlobalForumMetadataColumns = strings.Split("TABLE_NAME,ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION", ",")
const nativeAdminGlobalForumMetadataSQL = "SELECT TABLE_NAME,ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=? AND TABLE_NAME=? ORDER BY ORDINAL_POSITION"
const nativeAdminGlobalForumViewKindSQL = "SELECT TABLE_NAME,TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME=?"
const nativeAdminGlobalForumBBSHash = "629BF98174DA92351481147245BC680ED6495A4FC75E27A45C49504D81D2109E"
var nativeAdminGlobalForumAllocator = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)

func nativeAdminGlobalForumBBSProven(ddl string) bool {
	ddl = strings.ReplaceAll(ddl, "\r\n", "\n")
	lines := strings.Split(ddl, "\n")
	last := len(lines)-1
	if last < 1 || !strings.HasPrefix(lines[last], ") ENGINE=") || len(nativeAdminGlobalForumAllocator.FindAllString(lines[last], -1)) > 1 { return false }
	// Omit the allocator only in table options, never a column default/body literal.
	lines[last] = nativeAdminGlobalForumAllocator.ReplaceAllString(lines[last], "")
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == nativeAdminGlobalForumBBSHash
}

func nativeAdminGlobalForumExpectedMetadata(index int) [10]sql.NullString {
	column := nativeAdminGlobalForumMetadata[index]
	v := func(s string) sql.NullString { return sql.NullString{String:s, Valid:true} }
	row := [10]sql.NullString{v("wap_bbs_view"), v(strconv.Itoa(index+1)), v(column.name), v(column.kind), v(column.nullable), {String:column.defaultText, Valid:column.defaultValid}, v(""), {}, {}, v("")}
	if column.text { row[7], row[8] = v("utf8mb4"), v("utf8mb4_bin") }
	return row
}

func nativeAdminGlobalForumFailure(stage string, cause error) error {
	if cause == nil { return fmt.Errorf("%w: %s", ErrNativeAdminGlobalForum, stage) }
	return fmt.Errorf("%w: %s: %w", ErrNativeAdminGlobalForum, stage, cause)
}

func nativeAdminGlobalForumGuard(ctx context.Context, conn *sql.Conn, binding NativeMemberCommonEffectsBinding) (err error) {
	if err := guardNativeAdminDirectBinding(ctx, conn, binding); err != nil { return err }
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `wap_bbs`").Scan(&name, &ddl); err != nil { return err }
	if name != "wap_bbs" || !nativeAdminGlobalForumBBSProven(ddl) { return nativeAdminGlobalForumFailure("complete base DDL", nil) }
	var view, kind string
	if err := conn.QueryRowContext(ctx, nativeAdminGlobalForumViewKindSQL, binding.Schema, "wap_bbs_view").Scan(&view, &kind); err != nil { return err }
	if view != "wap_bbs_view" || kind != "VIEW" { return nativeAdminGlobalForumFailure("current view identity/kind", nil) }
	rows, err := conn.QueryContext(ctx, nativeAdminGlobalForumMetadataSQL, binding.Schema, "wap_bbs_view")
	if err != nil { return err }
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminGlobalForumMetadataColumns) { return nativeAdminGlobalForumFailure("view metadata projection", err) }
	i := 0
	for rows.Next() {
		if i >= len(nativeAdminGlobalForumMetadata) { return nativeAdminGlobalForumFailure("extra view column", nil) }
		var row [10]sql.NullString
		dest := make([]any, len(row)); for j := range row { dest[j] = &row[j] }
		if err := rows.Scan(dest...); err != nil { return err }
		if row != nativeAdminGlobalForumExpectedMetadata(i) { return nativeAdminGlobalForumFailure("current complete view columns", nil) }
		i++
	}
	if i != len(nativeAdminGlobalForumMetadata) { return nativeAdminGlobalForumFailure("missing view column", nil) }
	return errors.Join(rows.Err(), ctx.Err())
}

type nativeAdminGlobalForumPlan struct {
	filter NativeAdminGlobalForumFilter
	where, order string
	args []any
}

func nativeAdminGlobalForumQueryPlan(filter NativeAdminGlobalForumFilter) (nativeAdminGlobalForumPlan, error) {
	filter = cloneNativeAdminGlobalForumFilter(filter)
	if !utf8.ValidString(filter.Keyword) || filter.Check != nil && *filter.Check != 0 && *filter.Check != 1 || filter.Page < 1 || int64(filter.Page) > math.MaxInt32 || filter.PageSize < 1 || int64(filter.PageSize) > math.MaxInt32 || filter.OrderType != 0 && filter.OrderType != 1 { return nativeAdminGlobalForumPlan{}, ErrAdminForumInput }
	if filter.OrderField == "" { filter.OrderField = "id" }
	if !slices.Contains([]string{"id", "ischeck", "userid", "book_classid", "classname", "book_re", "book_click", "book_date"}, filter.OrderField) { return nativeAdminGlobalForumPlan{}, ErrAdminForumInput }
	plan := nativeAdminGlobalForumPlan{filter:filter, where:"1=1"}
	appendEqual := func(column string, value *int64) { if value != nil { plan.where += " AND `"+column+"`=?"; plan.args = append(plan.args, *value) } }
	appendEqual("ischeck", filter.Check)
	if filter.SearchEvent { appendEqual("userid", filter.SiteID); appendEqual("book_classid", filter.ClassID) } else { appendEqual("book_classid", filter.ClassID); appendEqual("userid", filter.SiteID) }
	if filter.Keyword != "" {
		if filter.SearchEvent { plan.where += " AND `book_title` LIKE ? OR `book_content` LIKE ?" } else { plan.where += " AND (`book_title` LIKE ? OR `book_content` LIKE ?)" }
		plan.args = append(plan.args, "%"+filter.Keyword, "%"+filter.Keyword)
	}
	direction := "ASC"; if filter.OrderType == 1 { direction = "DESC" }
	plan.order = "`"+filter.OrderField+"` "+direction
	// No invented ID tiebreaker; current MySQL decides ties under this one sort key.
	return plan, nil
}

func nativeAdminGlobalForumPager(total int64, filter NativeAdminGlobalForumFilter) (AdminForumList, int64, error) {
	if total < 0 || total > math.MaxInt32 || filter.Page < 1 || filter.PageSize < 1 || int64(filter.Page) > math.MaxInt32 || int64(filter.PageSize) > math.MaxInt32 { return AdminForumList{}, 0, ErrAdminForumInput }
	pages := total/int64(filter.PageSize); if total%int64(filter.PageSize) != 0 { pages++ }; if pages < 1 { pages = 1 }
	page := int64(filter.Page); if page > pages { page = pages }
	offset := (page-1)*int64(filter.PageSize)
	return AdminForumList{Total:total, Page:int(page), PageSize:filter.PageSize, Pages:int(pages)}, offset, nil
}

func nativeAdminGlobalForumProjection() string {
	parts := make([]string, len(nativeAdminGlobalForumColumns))
	for i, name := range nativeAdminGlobalForumColumns { parts[i] = "CAST(`"+name+"` AS BINARY) AS `"+name+"`" }
	return strings.Join(parts, ",")
}

func nativeAdminGlobalForumDecode(row NativeAdminGlobalForumRow) (AdminForumPost, error) {
	var integers [31]int64
	for i, cell := range row.Cells {
		meta := nativeAdminGlobalForumMetadata[i]
		if !cell.Valid {
			if meta.nullable != "YES" || cell.String != "" { return AdminForumPost{}, nativeAdminGlobalForumFailure("nonnullable/invalid NULL cell", nil) }
			continue
		}
		if !utf8.ValidString(cell.String) { return AdminForumPost{}, nativeAdminGlobalForumFailure("storage UTF8", nil) }
		if meta.kind == "bigint" || meta.kind == "int" {
			bits := 64; if meta.kind == "int" { bits = 32 }
			value, err := strconv.ParseInt(cell.String, 10, bits)
			if err != nil || strconv.FormatInt(value, 10) != cell.String { return AdminForumPost{}, nativeAdminGlobalForumFailure("integer storage cell", err) }
			integers[i] = value
		} else if strings.HasPrefix(meta.kind, "datetime") {
			if _, err := nativeAdminDirectRawDate(cell.String); err != nil { return AdminForumPost{}, err }
		}
	}
	maxInt, minInt := int64(int(^uint(0)>>1)), -int64(int(^uint(0)>>1))-1
	for _, i := range []int{7,8,14,15} { if integers[i] > maxInt || integers[i] < minInt { return AdminForumPost{}, nativeAdminGlobalForumFailure("display integer domain", nil) } }
	post := AdminForumPost{ID:integers[0], SiteID:integers[1], ClassID:integers[2], Title:row.Cells[3].String, Author:row.Cells[4].String, AuthorID:row.Cells[5].String, ClassName:row.Cells[24].String, Replies:integers[9], Clicks:integers[10], Top:int(integers[8]), Good:int(integers[7]), Check:int(integers[15]), Lock:int(integers[14])}
	if row.Cells[11].Valid {
		var err error; post.Date, err = nativeAdminDirectDisplayDate(row.Cells[11].String); if err != nil { return AdminForumPost{}, err }
	}
	return post, nil
}

func nativeAdminGlobalForumReadCount(ctx context.Context, conn *sql.Conn, plan nativeAdminGlobalForumPlan) (total int64, err error) {
	rows, err := conn.QueryContext(ctx, "SELECT COUNT(`id`) AS `total` FROM `wap_bbs` WHERE "+plan.where, plan.args...)
	if err != nil { return 0, err }
	defer func() { err = errors.Join(err, rows.Close()) }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, []string{"total"}) || !rows.Next() { return 0, nativeAdminGlobalForumFailure("count projection/row", errors.Join(err, rows.Err())) }
	if err := rows.Scan(&total); err != nil { return 0, err }
	if rows.Next() { return 0, nativeAdminGlobalForumFailure("duplicate count row", nil) }
	return total, errors.Join(rows.Err(), ctx.Err())
}

func nativeAdminGlobalForumReadRows(ctx context.Context, conn *sql.Conn, plan nativeAdminGlobalForumPlan, list AdminForumList, offset int64) (posts []AdminForumPost, raw []NativeAdminGlobalForumRow, err error) {
	query := "SELECT "+nativeAdminGlobalForumProjection()+" FROM `wap_bbs_view` WHERE "+plan.where+" ORDER BY "+plan.order+" LIMIT ? OFFSET ?"
	args := append(slices.Clone(plan.args), list.PageSize, offset)
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil { return nil, nil, err }
	defer func() { err = errors.Join(err, rows.Close()); if err != nil { posts, raw = nil, nil } }()
	columns, err := rows.Columns()
	if err != nil || !slices.Equal(columns, nativeAdminGlobalForumColumns) { return nil, nil, nativeAdminGlobalForumFailure("complete view data projection", err) }
	for rows.Next() {
		if len(raw) >= list.PageSize || int64(len(raw)) >= list.Total { return nil, nil, nativeAdminGlobalForumFailure("view rows exceed observed base-count/page domain", nil) }
		var row NativeAdminGlobalForumRow
		dest := make([]any, len(row.Cells)); for i := range row.Cells { dest[i] = &row.Cells[i] }
		if err := rows.Scan(dest...); err != nil { return nil, nil, err }
		post, err := nativeAdminGlobalForumDecode(row); if err != nil { return nil, nil, err }
		posts, raw = append(posts, post), append(raw, row)
	}
	return posts, raw, errors.Join(rows.Err(), ctx.Err())
}

func (r NativeAdminGlobalForumRepository) List(ctx context.Context, filter NativeAdminGlobalForumFilter) (out NativeAdminGlobalForumPage, err error) {
	plan, err := nativeAdminGlobalForumQueryPlan(filter)
	if err != nil { return out, err }
	conn, leased, cancel, err := r.Pool.OpenRead(ctx)
	defer cancel()
	if err != nil { return out, err }
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil { out = NativeAdminGlobalForumPage{} }
	}()
	if err := nativeAdminGlobalForumGuard(leased, conn, r.Pool.Binding); err != nil { return out, err }
	total, err := nativeAdminGlobalForumReadCount(leased, conn, plan)
	if err != nil { return out, err }
	list, offset, err := nativeAdminGlobalForumPager(total, plan.filter)
	if err != nil { return out, err }
	posts, raw, err := nativeAdminGlobalForumReadRows(leased, conn, plan, list, offset)
	if err != nil { return out, err }
	if err := nativeAdminGlobalForumGuard(leased, conn, r.Pool.Binding); err != nil { return out, err }
	list.Posts = posts
	plan.filter.Page, plan.filter.PageSize = list.Page, list.PageSize
	out = NativeAdminGlobalForumPage{Filter:plan.filter, List:list, Rows:raw}
	return out, nil
}
