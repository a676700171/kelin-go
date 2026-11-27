package repository

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPLinkAdminListWritePending = fmt.Errorf("%w: ordinary Link admin state UPDATE storage acceptance", auth.ErrWAPLinkPending)

type wapLinkAdminListWriteScope struct {
	siteID, classID int64
}

func planWAPLinkAdminListWrite(source legacy.Text) (userVisitWritePlan, error) {
	return planWAPLinkAdminListWriteForScope(source, nil)
}

func planWAPLinkAdminListWriteForScope(source legacy.Text, scope *wapLinkAdminListWriteScope) (userVisitWritePlan, error) {
	fail := func(stage string) (userVisitWritePlan, error) {
		return userVisitWritePlan{}, fmt.Errorf("%w: %s", ErrWAPLinkAdminListWritePending, stage)
	}
	if scope != nil && (scope.siteID <= 0 || scope.classID < 0) {
		return fail("missing authorized review scope")
	}
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "(),=<>+-")
	if err != nil {
		return fail("token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "wap_link" || !p.take("set") {
		return fail("original UPDATE table")
	}
	column := p.ident()
	if column != "ishidden" && column != "book_top" && column != "book_good" || !p.take("=") {
		return fail("original state column")
	}
	state, err := linkReturnNumber(&p)
	if err != nil || !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return fail("state/site equality")
	}
	value, err := strconv.ParseInt(state, 10, 64)
	if err != nil || column == "ishidden" && (value < math.MinInt16 || value > math.MaxInt16) || column != "ishidden" && (value < math.MinInt32 || value > math.MaxInt32) {
		return fail("native destination overflow exception")
	}
	site, err := linkReturnNumber(&p)
	if err != nil || !p.take("and") {
		return fail("site literal/conjunction")
	}
	if scope != nil {
		commandSite, err := strconv.ParseInt(site, 10, 64)
		if err != nil || commandSite != scope.siteID {
			return fail("command site does not match authorized site")
		}
	}
	query := "UPDATE `wap_link` SET `" + column + "`=CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND "
	field := p.ident()
	if field == "id" && p.take("=") {
		query += "`id`=CAST(? AS DECIMAL(38,0))"
	} else if column == "ishidden" && field == "ishidden" && p.take("<") && p.take(">") {
		query += "`ishidden`<>CAST(? AS DECIMAL(38,0))"
	} else {
		return fail("single-id or site-wide hidden predicate")
	}
	operand, err := linkReturnNumber(&p)
	if err != nil || p.pos != len(tokens) || field == "ishidden" && state != operand {
		return fail("predicate literal/trailing SQL")
	}
	args := []any{state, site, operand}
	if scope != nil && scope.classID != 0 {
		query += " AND `book_classid`=?"
		args = append(args, scope.classID)
	}
	return userVisitWritePlan{table: "wap_link", query: query, args: args}, nil
}

// The ordinary HTTP path retains saved MainBLL traversal but is not activated
// by source/sqlmock evidence. Its separate owned acceptance is still required.
func (b *WAPUserBLL) UpdateWAPLinkAdminListSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, func(*WAPBLLConnection, context.Context, legacy.Text) (int32, error) {
		return 0, ErrWAPLinkAdminListWritePending
	}, ErrWAPLinkAdminListWritePending)
}

func (b *WAPUserBLL) UpdateWAPLinkAdminListSQLCandidate(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).executeWAPLinkAdminListQuery, ErrWAPLinkAdminListWritePending)
}

// UpdateWAPLinkAdminListSQLForScopeCandidate binds the legacy command to the
// independently authorized page scope. Only site administrators may pass classID 0.
func (b *WAPUserBLL) UpdateWAPLinkAdminListSQLForScopeCandidate(ctx context.Context, source legacy.Text, siteID, classID int64) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, func(c *WAPBLLConnection, ctx context.Context, source legacy.Text) (int32, error) {
		return c.executeWAPLinkReview(ctx, source, func(source legacy.Text) (userVisitWritePlan, error) {
			return planWAPLinkAdminListWriteForScope(source, &wapLinkAdminListWriteScope{siteID: siteID, classID: classID})
		}, ErrWAPLinkAdminListWritePending)
	}, ErrWAPLinkAdminListWritePending)
}

func (c *WAPBLLConnection) executeWAPLinkAdminListQuery(ctx context.Context, source legacy.Text) (int32, error) {
	return c.executeWAPLinkReview(ctx, source, planWAPLinkAdminListWrite, ErrWAPLinkAdminListWritePending)
}

func (c *WAPBLLConnection) executeWAPLinkReview(ctx context.Context, source legacy.Text, compile func(legacy.Text) (userVisitWritePlan, error), pending error) (int32, error) {
	fail := func(stage string) (int32, error) {
		return 0, fmt.Errorf("%w: %s", pending, stage)
	}
	if c == nil || c.CommandDB == nil {
		return fail("saved MainBLL command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	// user_DAL.UpdateSQL uses ExecuteQuery's default SqlCommand timeout, not
	// the parameterized DbHelperSQL path's configured 120 seconds.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if len(source) == 0 {
		return 0, &WAPUserVisitEmptyCommand{}
	}
	if !c.userVisitWriteFoundRows {
		return fail("CLIENT_FOUND_ROWS proof")
	}
	plan, err := compile(source)
	if err != nil {
		return 0, err
	}
	if err := guardLinkViewWrite(ctx, conn, plan); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > math.MaxInt32 {
		return fail("ExecuteQuery Int32 row count")
	}
	return int32(count), nil
}
