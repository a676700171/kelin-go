package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"
)

var ErrNativeAdminForumWebContent = errors.New("original WEB forum content dependency or receipt is unavailable")

// Reuses the actual native direct pool and existing complete raw31 storage
// guards/readers. It never invokes the old generic /admin/forum.html handler.
type NativeAdminForumWebContentRepository struct{ Pool NativeAdminDirectPool }

func NativeAdminForumWebContentOrder(global bool, field string) bool {
	if global {
		return slices.Contains([]string{"id", "ischeck", "userid", "book_classid", "classname", "book_re", "book_click", "book_date"}, field)
	}
	return slices.Contains([]string{"id", "ischeck", "book_classid", "book_img", "book_author", "book_re", "book_click", "book_good", "book_top", "topic", "islock", "book_date"}, field)
}

func nativeAdminForumWebContentPlan(f NativeAdminForumWebContentFilter) (nativeAdminGlobalForumPlan, error) {
	f = CloneNativeAdminForumWebContentFilter(f)
	if f.OrderField == "" {
		f.OrderField = "id"
	}
	if !utf8.ValidString(f.Keyword) || f.Page < 1 || int64(f.Page) > math.MaxInt32 || f.PageSize < 1 || int64(f.PageSize) > math.MaxInt32 || f.OrderType != 0 && f.OrderType != 1 || !NativeAdminForumWebContentOrder(f.Global, f.OrderField) {
		return nativeAdminGlobalForumPlan{}, ErrAdminForumInput
	}
	if f.Global {
		if f.TopicID != nil {
			return nativeAdminGlobalForumPlan{}, ErrAdminForumInput
		}
		return nativeAdminGlobalForumQueryPlan(NativeAdminGlobalForumFilter{Check: f.Check, ClassID: f.ClassID, SiteID: f.SiteID, Keyword: f.Keyword, SearchEvent: f.SearchEvent, OrderField: f.OrderField, OrderType: f.OrderType, Page: f.Page, PageSize: f.PageSize})
	}
	if f.ScopeSiteID <= 0 || f.SiteID != nil || f.Check != nil && (*f.Check < 0 || *f.Check > 2) {
		return nativeAdminGlobalForumPlan{}, ErrAdminForumInput
	}
	plan := nativeAdminGlobalForumPlan{filter: NativeAdminGlobalForumFilter{Page: f.Page, PageSize: f.PageSize}, where: "1=1 AND `userid`=?", args: []any{f.ScopeSiteID}}
	appendEqual := func(name string, value *int64) {
		if value != nil {
			plan.where += " AND `" + name + "`=?"
			plan.args = append(plan.args, *value)
		}
	}
	appendEqual("ischeck", f.Check)
	appendEqual("book_classid", f.ClassID)
	appendEqual("topic", f.TopicID)
	if f.Keyword != "" {
		plan.where += " AND (`book_title` LIKE ? OR `book_content` LIKE ?)"
		plan.args = append(plan.args, "%"+f.Keyword+"%", "%"+f.Keyword+"%")
	}
	direction := "ASC"
	if f.OrderType == 1 {
		direction = "DESC"
	}
	plan.order = "`" + f.OrderField + "` " + direction
	return plan, nil
}

func (r NativeAdminForumWebContentRepository) List(ctx context.Context, filter NativeAdminForumWebContentFilter) (out NativeAdminForumWebContentPage, err error) {
	filter = CloneNativeAdminForumWebContentFilter(filter)
	if filter.OrderField == "" {
		filter.OrderField = "id"
	}
	plan, err := nativeAdminForumWebContentPlan(filter)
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
			out = NativeAdminForumWebContentPage{}
		}
	}()
	if err := nativeAdminGlobalForumGuard(leased, conn, r.Pool.Binding); err != nil {
		return out, err
	}
	total, err := nativeAdminGlobalForumReadCount(leased, conn, plan)
	if err != nil {
		return out, err
	}
	list, offset, err := nativeAdminGlobalForumPager(total, plan.filter)
	if err != nil {
		return out, err
	}
	posts, rows, err := nativeAdminGlobalForumReadRows(leased, conn, plan, list, offset)
	if err != nil {
		return out, err
	}
	if !filter.Global {
		for _, row := range rows {
			if row.Cells[1] != (sql.NullString{String: strconv.FormatInt(filter.ScopeSiteID, 10), Valid: true}) {
				return out, ErrNativeAdminForumWebContent
			}
		}
	}
	if err := nativeAdminGlobalForumGuard(leased, conn, r.Pool.Binding); err != nil {
		return out, err
	}
	list.Posts, filter.Page, filter.PageSize = posts, list.Page, list.PageSize
	return NativeAdminForumWebContentPage{Filter: filter, List: list, Rows: rows}, nil
}

const nativeAdminForumWebContentClassesSQL = "SELECT b.`classid` AS `classid`,b.`classname` AS `classname` FROM `systype` a,`class` b WHERE a.`typeid`=b.`typeid` AND b.`userid`=? AND a.`typepath`='bbs/index.aspx'"
const nativeAdminForumWebContentTopicsSQL = "SELECT `id` AS `id`,CONCAT(CAST(`id` AS CHAR),'_',`subclassName`) AS `subclassname` FROM `wap2_smalltype` WHERE `siteid`=? AND `systype`=? ORDER BY `rank` ASC"

func nativeAdminForumWebContentChoiceRows(ctx context.Context, conn *sql.Conn, query string, columns []string, makeClassLabel bool, args ...any) (out []NativeAdminForumWebContentOption, err error) {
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
	actual, err := rows.Columns()
	if err != nil || !slices.Equal(actual, columns) {
		return nil, errors.Join(err, ErrNativeAdminForumWebContent)
	}
	seen := make(map[string]bool)
	for rows.Next() {
		var id, text sql.NullString
		if err := rows.Scan(&id, &text); err != nil {
			return nil, err
		}
		n, err := strconv.ParseInt(id.String, 10, 64)
		if err != nil || !id.Valid || n <= 0 || strconv.FormatInt(n, 10) != id.String || seen[id.String] || text.Valid && !utf8.ValidString(text.String) {
			return nil, ErrNativeAdminForumWebContent
		}
		seen[id.String] = true
		label := text.String
		if makeClassLabel && text.Valid {
			label = id.String + "_" + text.String
		}
		out = append(out, NativeAdminForumWebContentOption{Value: id.String, Text: label})
	}
	return out, errors.Join(rows.Err(), ctx.Err())
}

func (r NativeAdminForumWebContentRepository) Choices(ctx context.Context, siteID int64, requestClassID string) (out NativeAdminForumWebContentChoices, err error) {
	if siteID <= 0 || !utf8.ValidString(requestClassID) {
		return out, ErrAdminForumInput
	}
	conn, leased, cancel, err := (NativeAdminDirectForumRepository{Pool: r.Pool}).open(ctx, true)
	defer cancel()
	if err != nil {
		return out, err
	}
	defer func() {
		err = errors.Join(err, conn.Close(), leased.Err())
		if err != nil {
			out = NativeAdminForumWebContentChoices{}
		}
	}()
	out.Classes, err = nativeAdminForumWebContentChoiceRows(leased, conn, nativeAdminForumWebContentClassesSQL, []string{"classid", "classname"}, true, siteID)
	if err != nil {
		return out, err
	}
	if len(out.Classes) == 0 {
		out.Classes = []NativeAdminForumWebContentOption{{Value: "", Text: "\u8fd8\u6ca1\u6709\u6211\u7684\u680f\u76ee"}}
	}
	var table, ddl string
	if err := conn.QueryRowContext(leased, "SHOW CREATE TABLE `wap2_smalltype`").Scan(&table, &ddl); err != nil {
		return out, err
	}
	if table != "wap2_smalltype" || !smallTypeListDDLProven(ddl) {
		return out, ErrNativeAdminForumWebContent
	}
	out.Topics, err = nativeAdminForumWebContentChoiceRows(leased, conn, nativeAdminForumWebContentTopicsSQL, []string{"id", "subclassname"}, false, siteID, "bbs"+requestClassID)
	if err != nil {
		return out, err
	}
	if len(out.Topics) == 0 {
		out.Topics = []NativeAdminForumWebContentOption{{Value: "", Text: "\u8fd8\u6ca1\u6709\u8bba\u575b\u4e13\u9898"}}
	} else {
		out.Topics = append([]NativeAdminForumWebContentOption{{Value: "0", Text: "0_\u53d6\u6d88\u4e13\u9898"}}, out.Topics...)
	}
	return out, nil
}
