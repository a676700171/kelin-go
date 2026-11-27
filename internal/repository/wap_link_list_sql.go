package repository

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkListParameterError struct {
	Parameter string
	Cause     error
}

func (e *WAPLinkListParameterError) Error() string {
	return "Link list parameter conversion failed at " + e.Parameter
}
func (e *WAPLinkListParameterError) Unwrap() error { return e.Cause }

type WAPLinkListSQLError struct{ Number int }

func (*WAPLinkListSQLError) Error() string {
	return "Link list SQL failed (native exception details pending)"
}

func linkListStoragePending(stage string) error {
	return fmt.Errorf("%w: Link list storage %s", auth.ErrWAPLinkPending, stage)
}

type wapLinkListPlan struct {
	query       string
	args        []any
	first, last int32
	readClass   bool
	search      *linkListSearch
}

var linkListColumns = []string{"id", "userid", "book_classid", "book_title", "book_author", "book_pub", "book_content", "book_re", "book_good", "book_top", "book_click", "book_date", "ishidden", "HangBiaoShi", "classname", "Expr1", "last_time", "smalltype", "MakerID", "redirectURL", "book_img", "PV", "UV", "IP", "VV", "everyDate"}

func linkListProjection() string {
	parts := make([]string, len(linkListColumns))
	for i, name := range linkListColumns {
		parts[i] = "`" + name + "`"
	}
	return strings.Join(parts, ",")
}

func linkListViewSQL() string {
	// Explicit original projection, including both hidden expressions. The
	// second LEFT JOIN has no site filter; neither join may remove duplicates.
	projection := "a.`id`,a.`userid`,a.`book_classid`,a.`book_title`,a.`book_author`,a.`book_pub`,a.`book_content`,a.`book_re`,a.`book_good`,a.`book_top`,a.`book_click`,a.`book_date`,COALESCE(a.`ishidden`,1) AS `ishidden`,a.`HangBiaoShi`," +
		"COALESCE(b.`classname`,CASE WHEN CHAR_LENGTH(CAST(a.`book_classid` AS CHAR))<=16 THEN CONCAT('\u5df2\u5220\u9664ID=',CAST(a.`book_classid` AS CHAR)) ELSE NULL END) AS `classname`," +
		"a.`ishidden` AS `Expr1`,a.`last_time`,a.`smalltype`,a.`MakerID`,a.`redirectURL`,a.`book_img`,v.`PV`,v.`UV`,v.`IP`,v.`VV`,v.`everyDate`"
	return "SELECT " + projection + " FROM `wap_link` a LEFT JOIN `wap_vcount_everydate` v ON a.`userid`=v.`siteid` AND a.`id`=v.`types` AND DATE(v.`everyDate`)=DATE(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ") LEFT JOIN `class` b ON a.`book_classid`=b.`classid`"
}

// Initial live consumer is showclass. Other caller grammars remain explicit
// pending until their dedicated SQL collation/LIKE and subquery adapters land.
func linkListClassPredicate(text legacy.Text) (string, []any, error) {
	tokens, literals, err := userVisitWriteTokens(text)
	if err != nil || len(literals) != 0 {
		return "", nil, linkListStoragePending("class predicate token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}}
	if p.ident() != "ishidden" || !p.take("=") || !p.take("0") || !p.take("and") || p.ident() != "userid" || !p.take("=") {
		return "", nil, linkListStoragePending("class hidden/site predicate")
	}
	site, err := linkReturnNumber(&p)
	if err != nil {
		return "", nil, err
	}
	if !p.take("and") || p.ident() != "book_classid" || !p.take("=") {
		return "", nil, linkListStoragePending("class predicate")
	}
	class, err := linkReturnNumber(&p)
	if err != nil || p.pos != len(tokens) {
		return "", nil, linkListStoragePending("class numeric expression/trailing SQL")
	}
	return "`ishidden`=0 AND `userid`=CAST(? AS DECIMAL(38,0)) AND `book_classid`=CAST(? AS DECIMAL(38,0))", []any{site, class}, nil
}

func linkListIntParameter(name string, value any) (int32, error) {
	v, ok := value.(*auth.WAPCountInt64)
	if !ok || v == nil {
		return 0, linkListStoragePending("Int64 parameter box " + name)
	}
	if v.Value < math.MinInt32 || v.Value > math.MaxInt32 {
		return 0, &WAPLinkListParameterError{Parameter: name, Cause: legacy.ErrCLROverflow}
	}
	return int32(v.Value), nil
}

func linkListWindow(total, size, index int32) (int32, int32, error) {
	first, last, err := bbsListPageWindow(total, size, index)
	var sqlError *WAPBBSListSQLError
	if errors.As(err, &sqlError) {
		return 0, 0, &WAPLinkListSQLError{Number: sqlError.Number}
	}
	return first, last, err
}

func planWAPLinkListPage(source legacy.Text, params []*auth.WAPLinkListParameter) (wapLinkListPlan, error) {
	var zero wapLinkListPlan
	if !slices.Equal(source, legacy.TextFromString(auth.WAPLinkListPageCommand)) || len(params) != 10 {
		return zero, linkListStoragePending("10-parameter Text command")
	}
	names := [10]string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := [10]int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	var numbers [3]int32
	var where legacy.Text
	var order legacy.Text
	for i, p := range params {
		if p == nil || !slices.Equal(p.Name, legacy.TextFromString(names[i])) || p.Type != types[i] {
			return zero, linkListStoragePending("parameter metadata " + names[i])
		}
		switch i {
		case 0, 1, 2, 3:
			raw, ok := p.Value.(legacy.Text)
			if !ok || raw == nil {
				return zero, linkListStoragePending("null/non-string VarChar " + names[i])
			}
			converted, err := legacy.SQLVarCharCP936(raw)
			if err != nil {
				return zero, err
			}
			want := [4]string{"wap_link_view", "*", "book_top desc,last_time", ""}
			if i == 2 {
				order = converted
			} else if !slices.Equal(converted, legacy.TextFromString(want[i])) {
				return zero, linkListStoragePending("class fixed VarChar " + names[i])
			}
		case 4, 5, 6:
			n, err := linkListIntParameter(names[i], p.Value)
			if err != nil {
				return zero, err
			}
			numbers[i-4] = n
		case 7, 8:
			n, ok := p.Value.(*auth.WAPCounterInt32)
			if !ok || n == nil || i == 7 && n.Value != 0 || i == 8 && n.Value != 1 {
				return zero, linkListStoragePending("class recount/direction box")
			}
		case 9:
			raw, ok := p.Value.(legacy.Text)
			if !ok || raw == nil {
				return zero, linkListStoragePending("null where binding")
			}
			wire, err := legacy.EncodeSQLVarCharCP936(raw)
			if err != nil {
				return zero, err
			}
			// Do not approximate server truncation, including a split DBCS byte.
			if len(wire) > 1000 {
				return zero, linkListStoragePending("procedure varchar(1000) truncation")
			}
			where, err = legacy.DecodeBytes(wire, "cp936")
			if err != nil {
				return zero, err
			}
		}
	}
	first, last, err := linkListWindow(numbers[0], numbers[1], numbers[2])
	if err != nil {
		return zero, err
	}
	predicate, err := planLinkListPredicate(where)
	if err != nil {
		return zero, err
	}
	forward, reverse, err := linkListOrders(order)
	if err != nil {
		return zero, err
	}
	if predicate.search != nil {
		if !slices.Equal(order, legacy.TextFromString("id")) {
			return zero, linkListStoragePending("search original id order")
		}
		projection := linkListProjection()
		if predicate.search.days {
			projection += "," + linkListDaysProjection()
		}
		query := "SELECT " + projection + " FROM (" + linkListViewSQL() + ") AS `wap_link_view` WHERE " + predicate.clause + " ORDER BY " + forward
		if first == 0 || last == 0 {
			query += " LIMIT 0"
		}
		return wapLinkListPlan{query: query, args: predicate.args, first: first, last: last, readClass: predicate.readClass, search: predicate.search}, nil
	}
	inner := "SELECT " + linkListProjection() + " FROM (" + linkListViewSQL() + ") AS `wap_link_view` WHERE " + predicate.clause + " ORDER BY " + forward + " LIMIT " + strconv.FormatInt(int64(first), 10)
	middle := "SELECT * FROM (" + inner + ") AS `link_first` ORDER BY " + reverse + " LIMIT " + strconv.FormatInt(int64(last), 10)
	query := "SELECT * FROM (" + middle + ") AS `link_last` ORDER BY " + forward
	return wapLinkListPlan{query: query, args: predicate.args, first: first, last: last, readClass: predicate.readClass}, nil
}

func planWAPLinkListCount(source legacy.Text) (wapLinkListPlan, error) {
	return planLinkListNumericCount(source)
}
