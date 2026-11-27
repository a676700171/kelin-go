package repository

import (
	"context"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// This is the complete recovered view, not the 33-column base table or the
// smaller subset consumed by GetListVo's original mapper.
const wapBBSAdminListColumns = "id,userid,book_classid,book_title,book_author,book_pub,book_content,book_good,book_top,book_re,book_click,book_date,topic,sysid,islock,ischeck,redate,hangbiaoshi,isvote,isdown,sendmoney,classname,freemoney,freeleftmoney,freerule"

func bbsAdminListWhere(source legacy.Text) (string, []any, error) {
	tokens, literals, err := bbsListTokens(source)
	if err != nil || len(literals) != 0 {
		return "", nil, bbsListPending("management empty-key numeric predicate")
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}}}
	if p.ident() != "userid" || !p.take("=") {
		return "", nil, bbsListPending("management site predicate")
	}
	site, err := p.value()
	if err != nil {
		return "", nil, err
	}
	where := " WHERE `userid`=" + site
	if p.take("and") {
		if p.ident() != "book_classid" || !p.take("=") {
			return "", nil, bbsListPending("management class predicate")
		}
		class, err := p.value()
		if err != nil {
			return "", nil, err
		}
		where += " AND `book_classid`=" + class
	}
	if p.pos != len(tokens) {
		return "", nil, bbsListPending("management title LIKE or trailing predicate")
	}
	return where, p.args, nil
}

func planWAPBBSAdminListPage(input WAPBBSPageQuery) (wapBBSListPlan, error) {
	plan := wapBBSListPlan{view: true}
	// Retain SqlClient collection order, then the procedure's checked arithmetic.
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
	if input.Fields == nil || input.Fields.String() != "*" {
		return plan, bbsListPending("management original star projection")
	}
	if input.OrderField == nil || input.OrderField.String() != "id" || input.OrderType != 1 {
		return plan, bbsListPending("management original id descending order")
	}
	// Check the actual proc parameters. Expanding '*' must not replace @fldName
	// with a different string for its varchar(255) conversion/truncation domain.
	if len(input.Fields) > 255 || len(input.OrderField) > 255 || len(input.Where) > 1000 {
		return plan, bbsListPending("procedure varchar truncation")
	}
	columns, projection, err := bbsListColumns(legacy.TextFromString(wapBBSAdminListColumns))
	if err != nil {
		return plan, err
	}
	where, args, err := bbsAdminListWhere(input.Where)
	if err != nil {
		return plan, err
	}
	source, _, err := titleTableSource("wap_bbs_view")
	if err != nil {
		return plan, err
	}
	projection += ",`__title_source_classid`,`__title_missing_classname`,COUNT(*) OVER (PARTITION BY `id`,`hangbiaoshi`) AS `_bbs_tie_count`"
	const forward = "`id` DESC,`hangbiaoshi` ASC"
	const reverse = "`id` ASC,`hangbiaoshi` DESC"
	plan.query = "SELECT * FROM (SELECT * FROM (SELECT " + projection + " FROM " + source + where + " ORDER BY " + forward + " LIMIT ?) AS `_bbs_first` ORDER BY " + reverse + " LIMIT ?) AS `_bbs_last` ORDER BY " + forward
	plan.args, plan.columns, plan.tie = append(args, first, last), columns, true
	return plan, nil
}

// Normal HTTP stays closed until independent full-view/procedure acceptance.
func (b *WAPBBSListBLL) GetAdminListVo(size, index int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPBBSModel, error) {
	if _, err := b.connection(); err != nil {
		return nil, err
	}
	return nil, bbsListPending("management full-view reader acceptance")
}

// Candidate is an explicit acceptance seam, never an automatic HTTP fallback.
func (b *WAPBBSListBLL) GetAdminListVoCandidate(size, index int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPBBSModel, error) {
	connection, err := b.connection()
	if err != nil {
		return nil, err
	}
	dataset, err := connection.QueryWAPBBSAdminListPageCandidate(b.ctx, WAPBBSPageQuery{
		Fields: fields, OrderField: order, Where: where,
		TotalCount: total, PageSize: size, PageIndex: index, OrderType: direction,
	})
	if err != nil {
		return nil, err
	}
	return auth.MapWAPBBSList(dataset)
}

func (c *WAPBLLConnection) QueryWAPBBSAdminListPageCandidate(ctx context.Context, input WAPBBSPageQuery) (*auth.WAPCounterDataset, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPBBSAdminListPage(input)
	if err != nil {
		return nil, err
	}
	return queryWAPBBSListDataset(ctx, conn, plan)
}
