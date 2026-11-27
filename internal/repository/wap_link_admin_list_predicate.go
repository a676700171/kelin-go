package repository

import "kelin-go/internal/legacy"

// The ordinary administrator page is neither the public hidden=0 list nor
// the public checking list. Count uses the base column; Page uses the view.
func compileLinkAdminListPredicate(tokens []visitToken, literals []legacy.Text) (linkListPredicate, error) {
	var plan linkListPredicate
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if p.ident() != "userid" || !p.take("=") {
		return plan, linkListStoragePending("Admin site prefix")
	}
	site, err := linkReturnNumber(&p)
	if err != nil {
		return plan, linkListStoragePending("Admin site literal")
	}
	plan.clause = "`userid`=CAST(? AS DECIMAL(38,0))"
	plan.args = []any{site}
	return completeLinkAdminListPredicate(&p, plan, false)
}

func compileLinkAdminList00Predicate(tokens []visitToken, literals []legacy.Text) (linkListPredicate, error) {
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("1") || !p.take("=") || !p.take("1") {
		return linkListPredicate{}, linkListStoragePending("Super admin fixed list prefix")
	}
	return completeLinkAdminListPredicate(&p, linkListPredicate{clause: "1=1"}, true)
}

func completeLinkAdminListPredicate(p *userVisitWriteParser, plan linkListPredicate, optionalSite bool) (linkListPredicate, error) {
	if p.pos == len(p.tokens) {
		return plan, nil
	}
	if !p.take("and") {
		return linkListPredicate{}, linkListStoragePending("Admin conjunction")
	}
	column := p.ident()
	if optionalSite && column == "userid" {
		if !p.take("=") {
			return linkListPredicate{}, linkListStoragePending("Super admin site comparison")
		}
		site, err := linkReturnNumber(p)
		if err != nil {
			return linkListPredicate{}, linkListStoragePending("Super admin site literal")
		}
		plan.clause += " AND `userid`=CAST(? AS DECIMAL(38,0))"
		plan.args = append(plan.args, site)
		if p.pos == len(p.tokens) {
			return plan, nil
		}
		if !p.take("and") {
			return linkListPredicate{}, linkListStoragePending("Super admin post-site conjunction")
		}
		column = p.ident()
	}
	if column == "book_classid" {
		if !p.take("=") {
			return linkListPredicate{}, linkListStoragePending("Admin class comparison")
		}
		class, err := linkReturnNumber(p)
		if err != nil {
			return linkListPredicate{}, linkListStoragePending("Admin class literal")
		}
		plan.clause += " AND `book_classid`=CAST(? AS DECIMAL(38,0))"
		plan.args = append(plan.args, class)
		if p.pos == len(p.tokens) {
			return plan, nil
		}
		if !p.take("and") {
			return linkListPredicate{}, linkListStoragePending("Admin post-class conjunction")
		}
		column = p.ident()
	}
	if column == "book_title" {
		search, err := parseLinkListSearch(p, column)
		if err != nil {
			return linkListPredicate{}, err
		}
		plan.search = search
		if p.pos == len(p.tokens) {
			return plan, nil
		}
		if !p.take("and") {
			return linkListPredicate{}, linkListStoragePending("Admin post-title conjunction")
		}
		column = p.ident()
	}
	if column != "ishidden" || !p.take("=") {
		return linkListPredicate{}, linkListStoragePending("Admin optional hidden comparison")
	}
	hidden, err := linkReturnNumber(p)
	if err != nil || p.pos != len(p.tokens) {
		return linkListPredicate{}, linkListStoragePending("Admin hidden literal/trailing SQL")
	}
	plan.clause += " AND `ishidden`=CAST(? AS DECIMAL(38,0))"
	plan.args = append(plan.args, hidden)
	return plan, nil
}

func planLinkAdminListPredicate(source legacy.Text) (linkListPredicate, error) {
	return planLinkAdminListPredicateForScope(source, compileLinkAdminListPredicate)
}

func planLinkAdminList00Predicate(source legacy.Text) (linkListPredicate, error) {
	return planLinkAdminListPredicateForScope(source, compileLinkAdminList00Predicate)
}

func planLinkAdminListPredicateForScope(source legacy.Text, compile func([]visitToken, []legacy.Text) (linkListPredicate, error)) (linkListPredicate, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "(),=+-<")
	if err != nil {
		return linkListPredicate{}, linkListStoragePending("Admin predicate token domain")
	}
	return compile(tokens, literals)
}

func planWAPLinkAdminListCount(source legacy.Text) (wapLinkListPlan, error) {
	return planWAPLinkAdminListCountForScope(source, compileLinkAdminListPredicate, true)
}

func planWAPLinkAdminList00Count(source legacy.Text) (wapLinkListPlan, error) {
	return planWAPLinkAdminListCountForScope(source, compileLinkAdminList00Predicate, false)
}

func planWAPLinkAdminListCountForScope(source legacy.Text, compile func([]visitToken, []legacy.Text) (linkListPredicate, error), allowBareCount bool) (wapLinkListPlan, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "(),=+-<*")
	if err != nil {
		return wapLinkListPlan{}, linkListStoragePending("Admin Count token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("select") || !p.take("count") || !p.take("(") || !p.take("*") || !p.take(")") || !p.take("from") || p.ident() != "wap_link" {
		return wapLinkListPlan{}, linkListStoragePending("Admin base Count command")
	}
	if allowBareCount && p.pos == len(tokens) {
		return wapLinkListPlan{query: "SELECT COUNT(*) FROM `wap_link`"}, nil
	}
	if !p.take("where") {
		return wapLinkListPlan{}, linkListStoragePending("Admin Count WHERE")
	}
	// Preserve the Count command's UTF16 tokens and literal identities.
	predicate, err := compile(tokens[p.pos:], literals)
	if err != nil {
		return wapLinkListPlan{}, err
	}
	projection := "COUNT(*)"
	if predicate.search != nil {
		projection = "`book_title`"
	}
	return wapLinkListPlan{query: "SELECT " + projection + " FROM `wap_link` WHERE " + predicate.clause, args: predicate.args, search: predicate.search}, nil
}
