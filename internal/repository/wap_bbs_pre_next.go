package repository

import (
	"context"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapBBSPreNextColumns = "id,userid,book_classid,book_title"

func bbsPreNextTokens(source legacy.Text) ([]visitToken, []legacy.Text, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "(),=+-<>")
	if err != nil {
		return nil, nil, err
	}
	var expanded []visitToken
	for _, token := range tokens {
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

func bbsPreNextPredicateLeaf(p *bbsListPredicateParser) (*bbsPredicateNode, error) {
	if p.pos+1 >= len(p.tokens) || !strings.EqualFold(p.tokens[p.pos].text, "id") || p.tokens[p.pos+1].text != "<" && p.tokens[p.pos+1].text != ">" {
		return bbsPredicateReadAtom(p)
	}
	p.pos++
	operator := p.tokens[p.pos].text
	p.pos++
	start := len(p.args)
	value, err := p.value()
	if err != nil {
		return nil, err
	}
	return bbsPredicateSQLLeaf("`id`"+operator+value, p.args[start:], false), nil
}

func planWAPBBSPreNext(source legacy.Text) (wapBBSListPlan, error) {
	tokens, literals, err := bbsPreNextTokens(source)
	if err != nil {
		return wapBBSListPlan{}, bbsListPending("pre-next command tokens")
	}
	p := bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	if !p.take("select") || !p.take("top") || !p.take("1") {
		return wapBBSListPlan{}, bbsListPending("pre-next SELECT TOP 1")
	}
	var projection []string
	columns := strings.Split(wapBBSPreNextColumns, ",")
	for i, column := range columns {
		if i != 0 && !p.take(",") || p.ident() != column {
			return wapBBSListPlan{}, bbsListPending("pre-next four-column projection")
		}
		projection = append(projection, "`"+column+"`")
	}
	if !p.take("from") || p.ident() != "wap_bbs" || !p.take("where") {
		return wapBBSListPlan{}, bbsListPending("pre-next source")
	}
	root, err := bbsParsePredicate(&p, func() (*bbsPredicateNode, error) { return bbsPreNextPredicateLeaf(&p) })
	if err != nil {
		return wapBBSListPlan{}, err
	}
	where, args, err := bbsRenderPredicate(root)
	if err != nil {
		return wapBBSListPlan{}, err
	}
	if !p.take("order") || !p.take("by") || p.ident() != "book_top" || !p.take(",") || p.ident() != "redate" {
		return wapBBSListPlan{}, bbsListPending("pre-next native compound order")
	}
	direction := "ASC"
	if p.take("desc") {
		direction = "DESC"
	} else if !p.take("asc") {
		return wapBBSListPlan{}, bbsListPending("pre-next redate direction")
	}
	if p.pos != len(tokens) {
		return wapBBSListPlan{}, bbsListPending("complete pre-next command")
	}
	// Both engines sort NULL first for ASC and last for DESC. Equal native
	// order keys remain equal: the original TOP 1 has no id tie-breaker.
	return wapBBSListPlan{
		query:     "SELECT " + strings.Join(projection, ",") + " FROM `wap_bbs` WHERE " + where + " ORDER BY `book_top` ASC,`redate` " + direction + " LIMIT 1",
		args:      args,
		columns:   columns,
		dateClock: p.dateClock,
	}, nil
}

// The source is the already constructed original command; no URL input is
// reparsed here. Open uses the saved DAL CommandDB before SQL adaptation.
func (c *WAPBLLConnection) QueryWAPBBSPreNext(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPCounterParameter) (*auth.WAPCounterDataset, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 || parameters == nil || len(parameters) != 0 {
		return nil, bbsListPending("pre-next Text/empty SqlParameter array")
	}
	plan, err := planWAPBBSPreNext(source)
	if err != nil {
		return nil, err
	}
	return queryWAPBBSListDataset(ctx, conn, plan)
}
