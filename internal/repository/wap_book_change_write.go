package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPBookChangeWritePending = errors.New("original post transfer storage is pending")

func planWAPBookChangeWrite(source legacy.Text) (userVisitWritePlan, error) {
	fail := func(domain string) (userVisitWritePlan, error) {
		return userVisitWritePlan{}, fmt.Errorf("%w: %s", ErrWAPBookChangeWritePending, domain)
	}
	tokens, literals, err := chargeBanklogSQLTokens(source)
	if err != nil {
		return fail("original token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if p.take("insert") {
		plan, err := planWAPVisitInsertType(source, "0")
		if err != nil || plan.table != "wap_log" {
			return fail("original oper_type0 transfer log")
		}
		return plan, nil
	}
	if !p.take("update") || p.ident() != "wap_bbs" || !p.take("set") || p.ident() != "book_classid" || !p.take("=") {
		return fail("original transfer UPDATE")
	}
	target, err := p.literalWithByteLimit(8000)
	if err != nil {
		return fail("quoted target literal")
	}
	// A narrow SQL VARCHAR-to-BIGINT success domain, not a new Page_Load gate.
	// Exotic numeric strings and conversion errors await native compatibility.
	start := 0
	if len(target) > 0 && (target[0] == '+' || target[0] == '-') {
		start = 1
	}
	if start == len(target) {
		return fail("target VARCHAR-to-BIGINT conversion")
	}
	for _, ch := range target[start:] {
		if ch < '0' || ch > '9' {
			return fail("target VARCHAR-to-BIGINT conversion")
		}
	}
	if _, err := strconv.ParseInt(target, 10, 64); err != nil {
		return fail("target VARCHAR-to-BIGINT range")
	}
	if !p.take(",") || p.ident() != "whylock" || !p.take("=") {
		return fail("original reason assignment order")
	}
	reason, err := p.literalWithByteLimit(8000)
	if err != nil || !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return fail("original reason/site predicate")
	}
	site, err := chargeMoneyInteger(&p)
	if err != nil || !p.take("and") || p.ident() != "id" || !p.take("=") {
		return fail("original post predicate")
	}
	id, err := chargeMoneyInteger(&p)
	if err != nil || p.pos != len(tokens) {
		return fail("post predicate/trailing expression")
	}
	return userVisitWritePlan{table: "wap_bbs", query: "UPDATE `wap_bbs` SET `book_classid`=CAST(? AS DECIMAL(38,0)),`whylock`=? WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))", args: []any{target, reason, site, id}}, nil
}

func (c *WAPBLLConnection) ExecuteWAPBookChangeQuery(ctx context.Context, source legacy.Text) (int32, error) {
	return c.executeBookManagementQuery(ctx, source, planWAPBookChangeWrite, ErrWAPBookChangeWritePending)
}

func (b *WAPUserBLL) UpdateWAPBookChangeSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPBookChangeQuery, ErrWAPBookChangeWritePending)
}
