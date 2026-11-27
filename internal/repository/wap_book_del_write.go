package repository

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPBookDelWritePending = errors.New("original delete continuation storage is pending")

func planWAPBookDelWrite(source legacy.Text) (userVisitWritePlan, error) {
	fail := func(domain string) (userVisitWritePlan, error) {
		return userVisitWritePlan{}, fmt.Errorf("%w: %s", ErrWAPBookDelWritePending, domain)
	}
	tokens, literals, err := chargeBanklogSQLTokens(source)
	if err != nil {
		return fail("original token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if p.take("insert") {
		plan, err := planWAPBookLockWrite(source)
		if err != nil {
			return fail("original notification/oper_type0 log INSERT shape")
		}
		return plan, nil
	}
	if !p.take("update") {
		return fail("original delete statement")
	}
	switch p.ident() {
	case "wap_bbs":
		if !p.take("set") || p.ident() != "ischeck" || !p.take("=") {
			return fail("original soft delete assignment")
		}
		state, err := chargeMoneyInteger(&p)
		if err != nil || state != "2" || !p.take("where") || p.ident() != "userid" || !p.take("=") {
			return fail("original soft delete state/site predicate")
		}
		site, err := chargeMoneyInteger(&p)
		if err != nil || !p.take("and") || p.ident() != "id" || !p.take("=") {
			return fail("original soft delete post predicate")
		}
		id, err := chargeMoneyInteger(&p)
		if err != nil || p.pos != len(tokens) {
			return fail("soft delete predicate/trailing expression")
		}
		return userVisitWritePlan{table: "wap_bbs", query: "UPDATE `wap_bbs` SET `ischeck`=CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))", args: []any{state, site, id}}, nil
	case "class":
		if !p.take("set") || p.ident() != "total" || !p.take("=") || p.ident() != "total" || !p.take("-") {
			return fail("original class total decrement")
		}
		one, err := chargeMoneyInteger(&p)
		if err != nil || one != "1" || !p.take("where") || p.ident() != "classid" || !p.take("=") {
			return fail("original class-only predicate")
		}
		id, err := chargeMoneyInteger(&p)
		if err != nil || p.pos != len(tokens) {
			return fail("class predicate/trailing expression")
		}
		return userVisitWritePlan{table: "class", query: "UPDATE `class` SET `total`=CAST(`total` AS DECIMAL(38,0))-1 WHERE `classid`=CAST(? AS DECIMAL(38,0))", args: []any{id}}, nil
	case "user":
		if !p.take("set") || p.ident() != "money" || !p.take("=") || p.ident() != "money" || !p.take("-") {
			return fail("original money subtraction")
		}
		money, err := chargeMoneyInteger(&p)
		if err != nil || !p.take(",") || p.ident() != "expr" || !p.take("=") || p.ident() != "expr" || !p.take("-") {
			return fail("original experience subtraction/order")
		}
		expr, err := chargeMoneyInteger(&p)
		if err != nil || !p.take("where") || p.ident() != "siteid" || !p.take("=") {
			return fail("original member site predicate")
		}
		// Negative rule values generate the original SQL's -- comment, not a
		// mathematical subtraction of a negative operand. That native domain is pending.
		if money[0] == '-' || expr[0] == '-' {
			return fail("original negative-literal comment behavior")
		}
		site, err := chargeMoneyInteger(&p)
		if err != nil || !p.take("and") || p.ident() != "userid" || !p.take("=") {
			return fail("original member author predicate")
		}
		id, err := chargeMoneyInteger(&p)
		if err != nil || p.pos != len(tokens) {
			return fail("member predicate/trailing expression")
		}
		query := "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)),`expR`=CAST(`expR` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0)) WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
		return userVisitWritePlan{table: "user", query: query, args: []any{money, expr, site, id}}, nil
	}
	return fail("original delete table")
}

func (c *WAPBLLConnection) ExecuteWAPBookDelQuery(ctx context.Context, source legacy.Text) (int32, error) {
	return c.executeBookManagementQuery(ctx, source, planWAPBookDelWrite, ErrWAPBookDelWritePending)
}

func (b *WAPUserBLL) UpdateWAPBookDelSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPBookDelQuery, ErrWAPBookDelWritePending)
}
