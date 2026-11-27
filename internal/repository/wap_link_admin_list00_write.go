package repository

import (
	"context"
	"fmt"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var errWAPLinkAdminList00Write = fmt.Errorf("%w: super-admin link review", auth.ErrWAPLinkPending)

func planWAPLinkAdminList00Write(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "=<>+-")
	if err != nil || len(literals) != 0 {
		return userVisitWritePlan{}, errWAPLinkAdminList00Write
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}}
	if !p.take("update") || p.ident() != "wap_link" || !p.take("set") || p.ident() != "ishidden" || !p.take("=") {
		return userVisitWritePlan{}, errWAPLinkAdminList00Write
	}
	state, err := linkReturnNumber(&p)
	if err != nil || !p.take("where") {
		return userVisitWritePlan{}, errWAPLinkAdminList00Write
	}
	if _, err := strconv.ParseInt(state, 10, 16); err != nil {
		return userVisitWritePlan{}, errWAPLinkAdminList00Write
	}
	var predicate string
	field := p.ident()
	switch field {
	case "id":
		if !p.take("=") {
			return userVisitWritePlan{}, errWAPLinkAdminList00Write
		}
		predicate = "`id`=CAST(? AS DECIMAL(38,0))"
	case "ishidden":
		if !p.take("<") || !p.take(">") {
			return userVisitWritePlan{}, errWAPLinkAdminList00Write
		}
		predicate = "`ishidden`<>CAST(? AS DECIMAL(38,0))"
	default:
		return userVisitWritePlan{}, errWAPLinkAdminList00Write
	}
	operand, err := linkReturnNumber(&p)
	if err != nil || p.pos != len(tokens) || (field == "ishidden" && operand != state) {
		return userVisitWritePlan{}, errWAPLinkAdminList00Write
	}
	return userVisitWritePlan{
		table: "wap_link",
		query: "UPDATE `wap_link` SET `ishidden`=CAST(? AS DECIMAL(38,0)) WHERE " + predicate,
		args:  []any{state, operand},
	}, nil
}

// Callers must pass the site-wide super-admin gate before invoking this writer.
func (b *WAPUserBLL) UpdateWAPLinkAdminList00SQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, func(c *WAPBLLConnection, ctx context.Context, source legacy.Text) (int32, error) {
		return c.executeWAPLinkReview(ctx, source, planWAPLinkAdminList00Write, errWAPLinkAdminList00Write)
	}, errWAPLinkAdminList00Write)
}
