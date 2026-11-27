package repository

import (
	"context"
	"database/sql"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const WAPBBSReColumns = auth.WAPBBSReListFields

// This profile admits only showRE's two source predicates. In particular its
// numeric UNION does not expand the original forum parser's quoted-UNION domain.
func bbsReWhere(source legacy.Text) (string, []any, error) {
	if source == nil {
		return "", nil, bbsListPending("reply-list null WHERE")
	}
	tokens, literals, err := bbsListTokens(source)
	if err != nil {
		return "", nil, bbsListPending("reply-list predicate tokens")
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	if p.ident() != "ischeck" || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "integer" || tokens[p.pos].text != "0" {
		return "", nil, bbsListPending("reply-list approval predicate")
	}
	p.pos++
	if !p.take("and") || p.ident() != "userid" || !p.take("=") {
		return "", nil, bbsListPending("reply-list site predicate")
	}
	site, err := p.value()
	if err != nil {
		return "", nil, err
	}
	where := " WHERE `ischeck`=0 AND `userid`=" + site
	if p.pos == len(tokens) {
		return where, p.args, nil
	}
	if !p.take("and") || p.ident() != "book_classid" || !p.take("in") || !p.take("(") || !p.take("select") || p.ident() != "classid" || !p.take("from") || p.ident() != "class" || !p.take("where") || p.ident() != "childid" || !p.take("=") {
		return "", nil, bbsListPending("reply-list child predicate")
	}
	parent, err := p.value()
	if err != nil {
		return "", nil, err
	}
	if !p.take("union") || !p.take("select") {
		return "", nil, bbsListPending("reply-list numeric UNION")
	}
	self, err := p.value()
	if err != nil {
		return "", nil, err
	}
	if !p.take(")") || p.pos != len(tokens) {
		return "", nil, bbsListPending("reply-list complete predicate")
	}
	return where + " AND `book_classid` IN (SELECT `classid` FROM `class` WHERE `childid`=" + parent + " UNION SELECT " + self + ")", p.args, nil
}

func bbsReViewSource(columns []string) string {
	var fields []string
	for _, column := range append(slices.Clone(columns), "userid") {
		switch column {
		case "classname":
			fields = append(fields, "IFNULL(b.`classname`,CONCAT('\u5df2\u5220\u9664ID=',CAST(a.`book_classid` AS CHAR))) AS `classname`")
		case "topic", "islock", "ischeck", "isvote", "isdown", "sendmoney":
			fields = append(fields, "IFNULL(a.`"+column+"`,0) AS `"+column+"`")
		default:
			fields = append(fields, "a.`"+column+"`")
		}
	}
	fields = append(fields, "a.`book_classid` AS `__title_source_classid`", "(b.`classname` IS NULL) AS `__title_missing_classname`")
	return "(SELECT " + strings.Join(fields, ",") + " FROM `wap_bbs` a LEFT JOIN `class` b ON a.`book_classid`=b.`classid`) q"
}

func planWAPBBSRePage(input WAPBBSPageQuery) (wapBBSListPlan, error) {
	plan := wapBBSListPlan{view: true, cell: bbsReCell}
	total, err := bbsListIntParameter("@TotalCount", input.TotalCount)
	if err != nil {
		return plan, err
	}
	size, err := bbsListIntParameter("@PageSize", input.PageSize)
	if err != nil {
		return plan, err
	}
	index, err := bbsListIntParameter("@PageIndex", input.PageIndex)
	if err != nil {
		return plan, err
	}
	first, last, err := bbsListPageWindow(total, size, index)
	if err != nil {
		return plan, err
	}
	columns := strings.Split(strings.ToLower(WAPBBSReColumns), ",")
	if input.Fields == nil || !strings.EqualFold(input.Fields.String(), WAPBBSReColumns) {
		return plan, bbsListPending("reply-list 24-field projection")
	}
	if input.OrderField == nil || !strings.EqualFold(input.OrderField.String(), "book_re") {
		return plan, bbsListPending("reply-list order field")
	}
	if len(input.Fields) > 255 || len(input.OrderField) > 255 || len(input.Where) > 1000 {
		return plan, bbsListPending("procedure varchar truncation")
	}
	where, args, err := bbsReWhere(input.Where)
	if err != nil {
		return plan, err
	}
	var projection []string
	for _, column := range columns {
		projection = append(projection, "`"+column+"` AS `"+column+"`")
	}
	projection = append(projection, "`__title_source_classid`", "`__title_missing_classname`")
	order := "`book_re` ASC,`hangbiaoshi` ASC"
	if input.OrderType != 0 {
		order = "`book_re` DESC,`hangbiaoshi` ASC"
	}
	limit := first
	if last == 0 {
		limit = 0
	}
	// Reuse the qualified three-TOP window and CAST16 checks, not OFFSET or an
	// invented ID tiebreaker. The user explicitly accepts unspecified tied-row
	// order/page membership for re only; old list plans retain their tie guards.
	plan.query = "SELECT " + strings.Join(projection, ",") + " FROM " + bbsReViewSource(columns) + where + " ORDER BY " + order + " LIMIT ?"
	plan.args, plan.columns = append(args, limit), columns
	plan.classPage = &bbsListClassnamePage{first: first, last: last}
	return plan, nil
}

func bbsReCell(column string, value sql.NullString) (any, error) {
	if value.Valid && column == "book_img" {
		if !utf8.ValidString(value.String) {
			return nil, bbsListPending("reply-list image UTF-16 mapping")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
	}
	if value.Valid && column == "marksixwin" {
		n, err := strconv.ParseInt(value.String, 10, 32)
		if err != nil || strconv.FormatInt(n, 10) != value.String {
			return nil, bbsListPending("reply-list MarkSixWin INT mapping")
		}
		return &auth.WAPCounterInt32{Value: int32(n)}, nil
	}
	return bbsListCell(column, value)
}

func (c *WAPBLLConnection) QueryWAPBBSRePage(ctx context.Context, input WAPBBSPageQuery) (*auth.WAPCounterDataset, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPBBSRePage(input)
	if err != nil {
		return nil, err
	}
	return queryWAPBBSListDataset(ctx, conn, plan)
}

func (c *WAPBLLConnection) QueryWAPBBSReCount(ctx context.Context, where legacy.Text) (int32, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	predicate, args, err := bbsReWhere(where)
	if err != nil {
		return 0, err
	}
	var count int64
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(`id`) FROM `wap_bbs`"+predicate, args...).Scan(&count); err != nil {
		return 0, bbsListQueryError(err)
	}
	if count < 0 || count > 2147483647 {
		return 0, &WAPBBSListSQLError{Number: 8115}
	}
	return int32(count), nil
}

type WAPBBSReBLL struct{ base *WAPBBSListBLL }

func (r *WAPBLLRuntime) NewBBSReBLL(ctx context.Context, instance legacy.Text) (*WAPBBSReBLL, error) {
	base, err := r.NewBBSListBLL(ctx, instance)
	if err != nil {
		return nil, err
	}
	return &WAPBBSReBLL{base: base}, nil
}

func (b *WAPBBSReBLL) connection() (*WAPBLLConnection, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	return b.base.connection()
}

func (b *WAPBBSReBLL) GetListCount(where legacy.Text) (int32, error) {
	connection, err := b.connection()
	if err != nil {
		return 0, err
	}
	if where == nil {
		return 0, legacy.ErrCLRNullString
	}
	return connection.QueryWAPBBSReCount(b.base.ctx, where)
}

func (b *WAPBBSReBLL) GetListVo(size, index int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPBBSReModel, error) {
	connection, err := b.connection()
	if err != nil {
		return nil, err
	}
	dataset, err := connection.QueryWAPBBSRePage(b.base.ctx, WAPBBSPageQuery{Fields: fields, OrderField: order, Where: where, TotalCount: total, PageSize: size, PageIndex: index, OrderType: direction})
	if err != nil {
		return nil, err
	}
	return auth.MapWAPBBSReList(dataset)
}
