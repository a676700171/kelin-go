package repository

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type linkListPredicate struct {
	clause    string
	args      []any
	readClass bool
	search    *linkListSearch
}

func linkListTakeInteger(p *userVisitWriteParser, value string) bool {
	return p.pos < len(p.tokens) && p.tokens[p.pos].kind == "integer" && p.take(value)
}

func linkListTailColumn(p *userVisitWriteParser) string {
	if p.take("(") {
		return "("
	}
	return p.ident()
}

// Admit the finite Book_List predicates. LIKE/days dispatch to their separate
// SQL80/raw-candidate path, never to MySQL LIKE or duration arithmetic.
func compileLinkListPredicate(tokens []visitToken, literals []legacy.Text) (linkListPredicate, error) {
	var plan linkListPredicate
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	firstColumn := p.ident()
	checking := firstColumn == "userid"
	hidden := "0"
	if checking {
		hidden = "1"
	} else if firstColumn != "ishidden" || !p.take("=") || !linkListTakeInteger(&p, "0") || !p.take("and") || p.ident() != "userid" {
		return plan, linkListStoragePending("numeric hidden/site prefix")
	}
	if !p.take("=") {
		return plan, linkListStoragePending("numeric site predicate")
	}
	site, err := linkReturnNumber(&p)
	if err != nil {
		return plan, linkListStoragePending("numeric site literal")
	}
	plan.clause = "`ishidden`=" + hidden + " AND `userid`=CAST(? AS DECIMAL(38,0))"
	plan.args = []any{site}
	sawCheckingTail := false
	if p.pos < len(tokens) && p.take("and") {
		column := linkListTailColumn(&p)
		if column == "" {
			return linkListPredicate{}, linkListStoragePending("missing predicate after AND")
		}
		if column == "book_classid" {
			if p.take("=") {
				class, err := linkReturnNumber(&p)
				if err != nil {
					return linkListPredicate{}, linkListStoragePending("class literal")
				}
				plan.clause += " AND `book_classid`=CAST(? AS DECIMAL(38,0))"
				plan.args = append(plan.args, class)
			} else {
				if !p.take("in") || !p.take("(") || !p.take("select") || p.ident() != "classid" || !p.take("from") || p.ident() != "class" || !p.take("where") || p.ident() != "childid" || !p.take("=") {
					return linkListPredicate{}, linkListStoragePending("direct child IN grammar")
				}
				child, err := linkReturnNumber(&p)
				if err != nil || !p.take("union") || !p.take("select") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
					return linkListPredicate{}, linkListStoragePending("direct child UNION literal")
				}
				i, err := strconv.Atoi(tokens[p.pos].text)
				if err != nil || i < 0 || i >= len(literals) {
					return linkListPredicate{}, linkListStoragePending("UNION literal token identity")
				}
				p.pos++
				value, err := legacy.SQLVarCharCP936(literals[i])
				if err != nil {
					return linkListPredicate{}, err
				}
				own, err := strconv.ParseInt(value.String(), 10, 64)
				if err != nil || !p.take(")") {
					return linkListPredicate{}, linkListStoragePending("UNION SQL BIGINT conversion")
				}
				// The subquery has no site/type predicate and does not recurse.
				// IN/UNION is membership, not a JOIN that duplicates link rows.
				plan.clause += " AND `book_classid` IN (SELECT `classid` FROM `class` WHERE `childid`=CAST(? AS DECIMAL(38,0)) UNION SELECT CAST(? AS DECIMAL(38,0)))"
				plan.args = append(plan.args, child, strconv.FormatInt(own, 10))
				plan.readClass = true
			}
			if p.pos < len(tokens) {
				if !p.take("and") {
					return linkListPredicate{}, linkListStoragePending("post-class conjunction")
				}
				column = linkListTailColumn(&p)
				if column == "" {
					return linkListPredicate{}, linkListStoragePending("missing post-class predicate")
				}
			} else {
				column = ""
			}
		}
		if column != "" {
			if checking && column == "ishidden" && p.take("=") && linkListTakeInteger(&p, "1") {
				sawCheckingTail = true
			} else if !checking && column == "book_good" && p.take("=") && linkListTakeInteger(&p, "1") {
				plan.clause += " AND `book_good`=1"
			} else if !checking && (column == "book_title" || column == "book_author" || column == "(") {
				plan.search, err = parseLinkListSearch(&p, column)
				if err != nil {
					return linkListPredicate{}, err
				}
			} else {
				return linkListPredicate{}, linkListStoragePending("non-numeric search/additional predicate")
			}
		}
	}
	if p.pos != len(tokens) || checking && !sawCheckingTail {
		return linkListPredicate{}, linkListStoragePending("numeric predicate trailing SQL")
	}
	return plan, nil
}

func planLinkListPredicate(source legacy.Text) (linkListPredicate, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "(),=+-<")
	if err != nil {
		return linkListPredicate{}, linkListStoragePending("predicate token domain")
	}
	return compileLinkListPredicate(tokens, literals)
}

func linkListOrders(order legacy.Text) (forward, reverse string, err error) {
	if order == nil {
		return "", "", linkListStoragePending("null order")
	}
	value := order.String()
	if value == "book_top desc,last_time" {
		return "`book_top` DESC,`last_time` DESC,`HangBiaoShi` ASC", "`book_top` DESC,`last_time` ASC,`HangBiaoShi` DESC", nil
	}
	if value != "id" && value != "book_click" && value != "book_re" && value != "smalltype" {
		return "", "", linkListStoragePending("original numeric order field")
	}
	return "`" + value + "` DESC,`HangBiaoShi` ASC", "`" + value + "` ASC,`HangBiaoShi` DESC", nil
}

func planLinkListNumericCount(source legacy.Text) (wapLinkListPlan, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "(),=+-<*")
	if err != nil {
		return wapLinkListPlan{}, linkListStoragePending("Unicode Count token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("select") || !p.take("count") || !p.take("(") || !p.take("*") || !p.take(")") || !p.take("from") || p.ident() != "wap_link" {
		return wapLinkListPlan{}, linkListStoragePending("base Count command")
	}
	if p.pos == len(tokens) {
		return wapLinkListPlan{query: "SELECT COUNT(*) FROM `wap_link`"}, nil
	}
	if !p.take("where") {
		return wapLinkListPlan{}, linkListStoragePending("Count WHERE")
	}
	// Consume the same UTF16 token/literal stream; never round-trip the whole
	// Count command through Go String to find WHERE or transcode it to CP936.
	where, err := compileLinkListPredicate(tokens[p.pos:], literals)
	if err != nil {
		return wapLinkListPlan{}, err
	}
	query := "SELECT COUNT(*) FROM `wap_link` WHERE " + where.clause
	if where.search != nil {
		projection := "`" + where.search.column + "`"
		if where.search.days {
			projection = "`book_date`," + linkListDaysProjection()
		}
		query = "SELECT " + projection + " FROM `wap_link` WHERE " + where.clause
	}
	return wapLinkListPlan{query: query, args: where.args, readClass: where.readClass, search: where.search}, nil
}
