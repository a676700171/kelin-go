package repository

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var (
	ErrWAPBookTopWritePending  = errors.New("original top continuation storage is pending")
	ErrWAPBookGoodWritePending = errors.New("original good continuation storage is pending")
)

func planWAPBookTopWrite(source legacy.Text) (userVisitWritePlan, error) {
	return planBookRewardWrite(source, "book_top", ErrWAPBookTopWritePending)
}

func planWAPBookGoodWrite(source legacy.Text) (userVisitWritePlan, error) {
	return planBookRewardWrite(source, "book_good", ErrWAPBookGoodWritePending)
}

// Rewards use two signed sums without the reply/post money parentheses. Their
// author predicate has no siteid; fcount replaces the full flag, not an append.
func planBookRewardWrite(source legacy.Text, field string, pending error) (userVisitWritePlan, error) {
	fail := func(domain string) (userVisitWritePlan, error) {
		return userVisitWritePlan{}, fmt.Errorf("%w: %s", pending, domain)
	}
	tokens, literals, err := chargeBanklogSQLTokens(source)
	if err != nil {
		return fail("original token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if p.take("insert") {
		return planBookManagementStateWrite(source, field, "1", pending)
	}
	if !p.take("update") {
		return fail("original management statement")
	}
	switch p.ident() {
	case "wap_bbs":
		return planBookManagementStateWrite(source, field, "1", pending)
	case "fcount":
		plan, err := planFcountPasswordFlagWrite(source)
		if err != nil {
			return fail("original full-flag assignment/predicates")
		}
		return plan, nil
	case "user":
		if !p.take("set") || p.ident() != "money" || !p.take("=") || p.ident() != "money" || !p.take("+") {
			return fail("original reward money sum")
		}
		money, err := chargeMoneyInteger(&p)
		if err != nil || !p.take(",") || p.ident() != "expr" || !p.take("=") || p.ident() != "expr" || !p.take("+") {
			return fail("original experience sum/order")
		}
		expr, err := chargeMoneyInteger(&p)
		if err != nil || !p.take("where") || p.ident() != "userid" || !p.take("=") {
			return fail("original author-only predicate")
		}
		id, err := chargeMoneyInteger(&p)
		if err != nil || p.pos != len(tokens) {
			return fail("author predicate/trailing expression")
		}
		query := "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))"
		return userVisitWritePlan{table: "user", query: query, args: []any{money, expr, id}}, nil
	}
	return fail("original management table")
}

func (c *WAPBLLConnection) ExecuteWAPBookTopQuery(ctx context.Context, source legacy.Text) (int32, error) {
	return c.executeBookManagementQuery(ctx, source, planWAPBookTopWrite, ErrWAPBookTopWritePending)
}

func (c *WAPBLLConnection) ExecuteWAPBookGoodQuery(ctx context.Context, source legacy.Text) (int32, error) {
	return c.executeBookManagementQuery(ctx, source, planWAPBookGoodWrite, ErrWAPBookGoodWritePending)
}

func (b *WAPUserBLL) UpdateWAPBookTopSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPBookTopQuery, ErrWAPBookTopWritePending)
}

func (b *WAPUserBLL) UpdateWAPBookGoodSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPBookGoodQuery, ErrWAPBookGoodWritePending)
}
