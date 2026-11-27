package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

var ErrWAPBBSListStoragePending = errors.New("original forum list storage adapter pending")

type WAPBBSListSQLError struct{ Number int }

func (e *WAPBBSListSQLError) Error() string {
	return "original forum list SQL failed (values suppressed)"
}

type WAPBBSListParameterError struct {
	Parameter string
	Cause     error
}

func (e *WAPBBSListParameterError) Error() string {
	return "original forum list parameter conversion failed at " + e.Parameter
}
func (e *WAPBBSListParameterError) Unwrap() error { return e.Cause }

type WAPBBSPageQuery struct {
	Fields, OrderField, Where       legacy.Text
	TotalCount, PageSize, PageIndex int64
	OrderType                       int32
}

type wapBBSListPlan struct {
	query     string
	args      []any
	columns   []string
	view      bool
	tie       bool
	dateClock bool
	pub       *bbsPubCandidatePlan
	classPage *bbsListClassnamePage
	cell      func(string, sql.NullString) (any, error)
}

const wapBBSListTopColumns = "book_classid,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,redate,isdown,hangbiaoshi,freeMoney,freeLeftMoney,freeRule"

func bbsListPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPBBSListStoragePending, stage)
}

type bbsListPredicateParser struct {
	userVisitWriteParser
	args      []any
	dateClock bool
}

func bbsListTokens(source legacy.Text) ([]visitToken, []legacy.Text, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "(),=+-<")
	if err != nil {
		return nil, nil, err
	}
	var expanded []visitToken
	for _, token := range tokens {
		// The original reader accepts a numeric literal immediately followed
		// by AND. Do not change the shared Visit-write lexer or quoted text.
		if token.kind == "integer" && len(token.text) > 3 && strings.EqualFold(token.text[len(token.text)-3:], "AND") {
			number := token.text[:len(token.text)-3]
			digits := true
			for _, unit := range number {
				if unit < '0' || unit > '9' {
					digits = false
					break
				}
			}
			if digits {
				expanded = append(expanded, visitToken{"integer", number}, visitToken{"identifier", "AND"})
				continue
			}
		}
		expanded = append(expanded, token)
	}
	return expanded, literals, nil
}

func bbsListNumberColumn(name string) bool {
	return slices.Contains(strings.Split("id,userid,book_classid,book_re,book_click,book_good,book_top,sysid,topic,islock,ischeck,isvote,sendmoney,isdown,hangbiaoshi,freemoney,freeleftmoney", ","), name)
}

func (p *bbsListPredicateParser) value() (string, error) {
	sign := ""
	if p.take("-") {
		sign = "-"
	} else if p.take("+") {
		sign = "+"
	}
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "integer" {
		return "", bbsListPending("SQL integer literal domain")
	}
	n, err := strconv.ParseInt(sign+p.tokens[p.pos].text, 10, 64)
	p.pos++
	if err != nil {
		return "", bbsListPending("SQL numeric literal outside signed64 comparison domain")
	}
	p.args = append(p.args, strconv.FormatInt(n, 10))
	return "CAST(? AS DECIMAL(38,0))", nil
}

func (p *bbsListPredicateParser) atom() (string, error) {
	if p.pos < len(p.tokens) && p.tokens[p.pos].kind == "identifier" && strings.EqualFold(p.tokens[p.pos].text, "datediff") {
		return p.searchDaysAtom()
	}
	if p.take("(") {
		value, err := p.or()
		if err != nil || !p.take(")") {
			return "", bbsListPending("predicate parentheses")
		}
		return "(" + value + ")", nil
	}
	// Search's invalid pub branch emits this fixed predicate. Keep it in SQL:
	// false must not bypass the original Open, binding or paging failure order.
	if p.pos+2 < len(p.tokens) &&
		p.tokens[p.pos].kind == "integer" && p.tokens[p.pos].text == "1" &&
		p.tokens[p.pos+1].text == "=" &&
		p.tokens[p.pos+2].kind == "integer" && p.tokens[p.pos+2].text == "2" {
		p.pos += 3
		return "1=2", nil
	}
	name := p.ident()
	if !bbsListNumberColumn(name) {
		return "", bbsListPending("forum predicate column/comparison")
	}
	if p.take("=") {
		value, err := p.value()
		return "`" + name + "`=" + value, err
	}
	if p.take("is") {
		not := p.take("not")
		if !p.take("null") {
			return "", bbsListPending("IS NULL predicate")
		}
		if not {
			return "`" + name + "` IS NOT NULL", nil
		}
		return "`" + name + "` IS NULL", nil
	}
	if !p.take("in") || !p.take("(") {
		return "", bbsListPending("forum predicate operator")
	}
	if p.take("select") {
		if name != "book_classid" || p.ident() != "classid" || !p.take("from") || p.ident() != "class" || !p.take("where") || p.ident() != "childid" || !p.take("=") {
			return "", bbsListPending("child class subquery shape")
		}
		parent, err := p.value()
		if err != nil || !p.take("union") || !p.take("select") || p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "string" {
			return "", bbsListPending("child class UNION shape")
		}
		i, _ := strconv.Atoi(p.tokens[p.pos].text)
		p.pos++
		text, err := legacy.SQLVarCharCP936(p.literals[i])
		if err != nil {
			return "", bbsListPending("UNION non-N literal conversion")
		}
		n, err := legacy.CoerceSQLBigInt(text)
		if err != nil || n == nil || !p.take(")") {
			return "", bbsListPending("UNION bigint conversion")
		}
		p.args = append(p.args, strconv.FormatInt(*n, 10))
		return "`book_classid` IN (SELECT `classid` FROM `class` WHERE `childid`=" + parent + " UNION SELECT CAST(? AS DECIMAL(38,0)))", nil
	}
	var values []string
	for {
		value, err := p.value()
		if err != nil {
			return "", err
		}
		values = append(values, value)
		if !p.take(",") {
			break
		}
	}
	if !p.take(")") {
		return "", bbsListPending("IN predicate terminator")
	}
	return "`" + name + "` IN (" + strings.Join(values, ",") + ")", nil
}

func (p *bbsListPredicateParser) and() (string, error) {
	var terms []string
	for {
		value, err := p.atom()
		if err != nil {
			return "", err
		}
		terms = append(terms, value)
		if !p.take("and") {
			return strings.Join(terms, " AND "), nil
		}
	}
}

func (p *bbsListPredicateParser) or() (string, error) {
	var terms []string
	for {
		value, err := p.and()
		if err != nil {
			return "", err
		}
		terms = append(terms, value)
		if !p.take("or") {
			return strings.Join(terms, " OR "), nil
		}
	}
}

func (p *bbsListPredicateParser) renderPredicate() (string, []any, error) {
	root, err := bbsParsePredicate(p, nil)
	if err != nil {
		return "", nil, err
	}
	return bbsRenderPredicate(root)
}

func bbsListWhere(source legacy.Text) (string, []any, error) {
	where, args, _, err := bbsListWhereClock(source)
	return where, args, err
}

func bbsListWhereClock(source legacy.Text) (string, []any, bool, error) {
	where, args, clock, _, err := bbsListWhereClockWithPub(source, nil)
	return where, args, clock, err
}

func bbsListWhereClockWithPub(source legacy.Text, bundle *sql80resources.Bundle) (string, []any, bool, *bbsPubEvaluationPlan, error) {
	return bbsListWhereClockWithPubResource(source, bbsPubResourceSource{bundle: bundle})
}

func bbsListWhereClockWithPubResource(source legacy.Text, resource bbsPubResourceSource) (string, []any, bool, *bbsPubEvaluationPlan, error) {
	if source == nil {
		return "", nil, false, nil, bbsListPending("null WHERE parameter not witnessed")
	}
	tokens, literals, err := bbsListTokens(source)
	if err != nil {
		return "", nil, false, nil, bbsListPending("forum predicate tokens")
	}
	if len(tokens) == 0 {
		for _, unit := range source {
			if unit != ' ' {
				return "", nil, false, nil, bbsListPending("procedure empty-varchar comparison")
			}
		}
		return "", nil, false, nil, nil
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	where, args, pub, err := bbsRenderPredicateWithPubResource(&p, resource)
	if err != nil || p.pos != len(tokens) {
		return "", nil, false, nil, bbsListPending("complete forum predicate")
	}
	if where != "" {
		where = " WHERE " + where
	}
	return where, args, p.dateClock, pub, nil
}

func bbsListColumns(source legacy.Text) ([]string, string, error) {
	if source == nil {
		return nil, "", bbsListPending("null field parameter")
	}
	var names, quoted []string
	for _, name := range strings.Split(source.String(), ",") {
		name = strings.ToLower(strings.TrimSpace(name))
		if !slices.Contains(strings.Split(strings.ToLower(titleViewFields["wap_bbs_view"]), ","), name) {
			// Constant/default view expressions have their declared output names.
			if !slices.Contains([]string{"topic", "islock", "ischeck", "isvote", "isdown", "sendmoney"}, name) {
				return nil, "", bbsListPending("page projection expression")
			}
		}
		if slices.Contains(names, name) {
			return nil, "", bbsListPending("duplicate derived projection")
		}
		names, quoted = append(names, name), append(quoted, "`"+name+"` AS `"+name+"`")
	}
	return names, strings.Join(quoted, ","), nil
}

func bbsListIntParameter(name string, value int64) (int32, error) {
	if value < math.MinInt32 || value > math.MaxInt32 {
		return 0, &WAPBBSListParameterError{Parameter: name, Cause: legacy.ErrCLROverflow}
	}
	return int32(value), nil
}

// Keep the procedure's checked SQL Int arithmetic and caller-supplied total.
// A stale/forged total is not repaired, and pinned rows are not subtracted.
func bbsListPageWindow(total, size, index int32) (int32, int32, error) {
	first := int64(size) * int64(index)
	if first < math.MinInt32 || first > math.MaxInt32 {
		return 0, 0, &WAPBBSListSQLError{Number: 8115}
	}
	delta := first - int64(total)
	if delta < math.MinInt32 || delta > math.MaxInt32 {
		return 0, 0, &WAPBBSListSQLError{Number: 8115}
	}
	last := int64(size)
	if delta > 0 {
		last -= delta
	}
	if last < math.MinInt32 || last > math.MaxInt32 {
		return 0, 0, &WAPBBSListSQLError{Number: 8115}
	}
	if first < 0 || last < 0 {
		return 0, 0, &WAPBBSListSQLError{Number: 102}
	}
	return int32(first), int32(last), nil
}

func planWAPBBSListPage(input WAPBBSPageQuery) (wapBBSListPlan, error) {
	return planWAPBBSListPageWithPub(input, nil)
}

func planWAPBBSListPageWithPub(input WAPBBSPageQuery, bundle *sql80resources.Bundle) (wapBBSListPlan, error) {
	return planWAPBBSListPageWithPubResource(input, bbsPubResourceSource{bundle: bundle})
}

func planWAPBBSListPageWithPubResource(input WAPBBSPageQuery, resource bbsPubResourceSource) (wapBBSListPlan, error) {
	return planWAPBBSListPageProjectionWithPubResource(input, resource, nil)
}

type wapBBSListPageProjection struct {
	columns func(legacy.Text) ([]string, string, error)
	source  func() (string, error)
	cell    func(string, sql.NullString) (any, error)
}

func planWAPBBSListPageProjectionWithPubResource(input WAPBBSPageQuery, resource bbsPubResourceSource, profile *wapBBSListPageProjection) (wapBBSListPlan, error) {
	plan := wapBBSListPlan{view: true}
	// SqlClient coerces parameters only after Open, in collection order.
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
	columnPlan := bbsListColumns
	if profile != nil {
		columnPlan = profile.columns
		plan.cell = profile.cell
	}
	columns, projection, err := columnPlan(input.Fields)
	if err != nil {
		return plan, err
	}
	if input.OrderField == nil {
		return plan, bbsListPending("null order parameter not witnessed")
	}
	order := strings.ToLower(input.OrderField.String())
	if !slices.Contains([]string{"id", "book_click", "book_date", "redate", "hangbiaoshi"}, order) {
		return plan, bbsListPending("page order field")
	}
	if !slices.Contains(columns, order) || order != "hangbiaoshi" && !slices.Contains(columns, "hangbiaoshi") {
		return plan, &WAPBBSListSQLError{Number: 207}
	}
	if len(input.Fields) > 255 || len(input.OrderField) > 255 || len(input.Where) > 1000 {
		return plan, bbsListPending("procedure varchar truncation")
	}
	where, args, dateClock, pub, err := bbsListWhereClockWithPubResource(input.Where, resource)
	if err != nil {
		return plan, err
	}
	sourcePlan := func() (string, error) {
		source, _, err := titleTableSource("wap_bbs_view")
		return source, err
	}
	if profile != nil {
		sourcePlan = profile.source
	}
	source, err := sourcePlan()
	if err != nil {
		return plan, err
	}
	forward, reverse := "`"+order+"` ASC", "`"+order+"` DESC"
	if input.OrderType != 0 {
		forward, reverse = reverse, forward
	}
	if order != "hangbiaoshi" {
		forward += ",`hangbiaoshi` ASC"
		reverse += ",`hangbiaoshi` DESC"
	}
	if slices.Contains(columns, "classname") {
		projection += ",`__title_source_classid`,`__title_missing_classname`"
	}
	if pub != nil {
		keys := []string{order}
		if order != "hangbiaoshi" {
			keys = append(keys, "hangbiaoshi")
		}
		projection = bbsPubCandidateProjection(projection, pub, keys)
		plan.query = "SELECT " + projection + " FROM " + source + where + " ORDER BY " + forward
		if first == 0 || last == 0 {
			// Original nested TOP 0 returns no data, but still binds the SELECT.
			plan.query += " LIMIT 0"
		}
		plan.args, plan.columns = append(append([]any(nil), pub.args...), args...), columns
		plan.tie, plan.dateClock = true, dateClock
		plan.pub = &bbsPubCandidatePlan{evaluation: pub, order: keys, page: true, first: first, last: last}
		return plan, nil
	}
	// Witness complete ties in the same SELECT/snapshot, without adding an
	// ordering key or another query that could observe different rows.
	partition := "`" + order + "`"
	if order != "hangbiaoshi" {
		partition += ",`hangbiaoshi`"
	}
	projection += ",COUNT(*) OVER (PARTITION BY " + partition + ") AS `_bbs_tie_count`"
	plan.tie = true
	if slices.Contains(columns, "classname") {
		// The native paging plan evaluates CAST16 inside the first TOP, even
		// for matched classnames and rows discarded by the reverse TOP.
		limit := first
		if last == 0 {
			limit = 0
		}
		plan.query = "SELECT " + projection + " FROM " + source + where + " ORDER BY " + forward + " LIMIT ?"
		plan.args, plan.columns = append(args, limit), columns
		plan.classPage = &bbsListClassnamePage{first: first, last: last}
		plan.dateClock = dateClock
		return plan, nil
	}
	plan.query = "SELECT * FROM (SELECT * FROM (SELECT " + projection + " FROM " + source + where + " ORDER BY " + forward + " LIMIT ?) AS `_bbs_first` ORDER BY " + reverse + " LIMIT ?) AS `_bbs_last` ORDER BY " + forward
	plan.args, plan.columns = append(args, first, last), columns
	plan.dateClock = dateClock
	return plan, nil
}
