package repository

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPBBSAdminListWritePending = errors.New("original mobile forum management UPDATE storage is pending")

// These four commands do not have the front-end management pages' reasons,
// rewards, notifications or column predicate. Keep their own SQL grammar.
func planWAPBBSAdminListWrite(source legacy.Text) (userVisitWritePlan, error) {
	fail := func(domain string) (userVisitWritePlan, error) {
		return userVisitWritePlan{}, fmt.Errorf("%w: %s", ErrWAPBBSAdminListWritePending, domain)
	}
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "(),=<>+-")
	if err != nil {
		return fail("original token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "wap_bbs" || !p.take("set") {
		return fail("original management UPDATE")
	}
	field := p.ident()
	if field != "book_top" && field != "book_good" && field != "ischeck" || !p.take("=") {
		return fail("original management field")
	}
	state, err := chargeMoneyInteger(&p)
	if err != nil || !p.take("where") {
		return fail("original numeric assignment")
	}
	query := "UPDATE `wap_bbs` SET `" + field + "`=CAST(? AS DECIMAL(38,0)) WHERE "
	var args []any
	if field == "book_top" || field == "book_good" {
		if p.ident() != "userid" || !p.take("=") {
			return fail("original top/good site predicate")
		}
		site, err := chargeMoneyInteger(&p)
		if err != nil || !p.take("and") || p.ident() != "id" || !p.take("=") {
			return fail("original top/good post predicate")
		}
		id, err := chargeMoneyInteger(&p)
		if err != nil {
			return fail("original top/good post literal")
		}
		query += "`userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))"
		args = []any{state, site, id}
	} else {
		predicate := p.ident()
		switch predicate {
		case "id":
			if !p.take("=") {
				return fail("original single audit equality")
			}
			query += "`id`=CAST(? AS DECIMAL(38,0))"
		case "ischeck":
			if !p.take("<") || !p.take(">") {
				return fail("original all-site audit inequality")
			}
			query += "`ischeck`<>CAST(? AS DECIMAL(38,0))"
		default:
			return fail("original audit predicate")
		}
		value, err := chargeMoneyInteger(&p)
		if err != nil || !p.take("and") || p.ident() != "userid" || !p.take("=") {
			return fail("original audit site predicate")
		}
		site, err := chargeMoneyInteger(&p)
		if err != nil {
			return fail("original audit site literal")
		}
		query += " AND `userid`=CAST(? AS DECIMAL(38,0))"
		args = []any{state, value, site}
	}
	if p.pos != len(tokens) {
		return fail("trailing management expression")
	}
	return userVisitWritePlan{table: "wap_bbs", query: query, args: args}, nil
}

// Preserve the saved MainBLL/DAL traversal while unverified storage stays closed.
func (b *WAPUserBLL) UpdateWAPBBSAdminListSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, func(*WAPBLLConnection, context.Context, legacy.Text) (int32, error) {
		return 0, ErrWAPBBSAdminListWritePending
	}, ErrWAPBBSAdminListWritePending)
}

// Explicit candidate for isolated acceptance only; normal HTTP never calls it.
func (b *WAPUserBLL) UpdateWAPBBSAdminListSQLCandidate(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, func(c *WAPBLLConnection, ctx context.Context, source legacy.Text) (int32, error) {
		return c.executeBookManagementQuery(ctx, source, planWAPBBSAdminListWrite, ErrWAPBBSAdminListWritePending)
	}, ErrWAPBBSAdminListWritePending)
}
