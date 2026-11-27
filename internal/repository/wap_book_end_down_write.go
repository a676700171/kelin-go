package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var (
	ErrWAPBookEndWritePending  = errors.New("original end continuation storage is pending")
	ErrWAPBookDownWritePending = errors.New("original down continuation storage is pending")
)

func planWAPBookEndWrite(source legacy.Text) (userVisitWritePlan, error) {
	return planBookEndDownWrite(source, "islock", ErrWAPBookEndWritePending)
}

func planWAPBookDownWrite(source legacy.Text) (userVisitWritePlan, error) {
	return planBookEndDownWrite(source, "isdown", ErrWAPBookDownWritePending)
}

// These pages share only command mechanics, not admission or mutation rules.
// Lock keeps its separate 0/1 scope; end and down accept only their own 0/2 field.
func planBookEndDownWrite(source legacy.Text, field string, pending error) (userVisitWritePlan, error) {
	return planBookManagementStateWrite(source, field, "2", pending)
}

func planBookManagementStateWrite(source legacy.Text, field, setting string, pending error) (userVisitWritePlan, error) {
	fail := func(domain string) (userVisitWritePlan, error) {
		return userVisitWritePlan{}, fmt.Errorf("%w: %s", pending, domain)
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
	if !p.take("update") || p.ident() != "wap_bbs" || !p.take("set") || p.ident() != field || !p.take("=") {
		return fail("original " + field + " UPDATE")
	}
	state, err := chargeMoneyInteger(&p)
	if err != nil || state != "0" && state != setting {
		return fail("original 0/" + setting + " assignment")
	}
	if !p.take(",") || p.ident() != "whylock" || !p.take("=") {
		return fail("original reason assignment order")
	}
	reason, err := p.literalWithByteLimit(8000)
	if err != nil {
		return fail("reason non-N literal")
	}
	if !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return fail("original site predicate")
	}
	site, err := chargeMoneyInteger(&p)
	if err != nil || !p.take("and") || p.ident() != "id" || !p.take("=") {
		return fail("original post predicate")
	}
	id, err := chargeMoneyInteger(&p)
	if err != nil || p.pos != len(tokens) {
		return fail("post predicate/trailing expression")
	}
	return userVisitWritePlan{table: "wap_bbs", query: "UPDATE `wap_bbs` SET `" + field + "`=CAST(? AS DECIMAL(38,0)),`whylock`=? WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))", args: []any{state, reason, site, id}}, nil
}

func (c *WAPBLLConnection) ExecuteWAPBookEndQuery(ctx context.Context, source legacy.Text) (int32, error) {
	return c.executeBookManagementQuery(ctx, source, planWAPBookEndWrite, ErrWAPBookEndWritePending)
}

func (c *WAPBLLConnection) ExecuteWAPBookDownQuery(ctx context.Context, source legacy.Text) (int32, error) {
	return c.executeBookManagementQuery(ctx, source, planWAPBookDownWrite, ErrWAPBookDownWritePending)
}

func (c *WAPBLLConnection) executeBookManagementQuery(ctx context.Context, source legacy.Text, planner func(legacy.Text) (userVisitWritePlan, error), pending error) (int32, error) {
	fail := func(domain string) (int32, error) { return 0, fmt.Errorf("%w: %s", pending, domain) }
	if c == nil || c.CommandDB == nil {
		return fail("saved MainBLL command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if len(source) == 0 {
		return 0, &WAPUserVisitEmptyCommand{}
	}
	if !c.userVisitWriteFoundRows {
		return fail("CLIENT_FOUND_ROWS proof")
	}
	plan, err := planner(source)
	if err != nil {
		return 0, err
	}
	switch plan.table {
	case "user":
		err = guardUserVisitWrite(ctx, conn)
	case "fcount":
		err = guardFcountVisitWrite(ctx, conn)
	case "class":
		err = guardWapIndexEditWrite(ctx, conn, "class", wapIndexEditClassDDLProven)
	case "wap_bbs":
		err = guardWAPBBSXiNuHan(ctx, conn)
	case "wap_message":
		err = guardWAPVisitWrite(ctx, conn, "wap_message", wapBookReplyMessageDDLProven)
	case "wap_log":
		err = guardWAPLogVisitWrite(ctx, conn)
	default:
		return fail("original management table guard")
	}
	if err != nil {
		return 0, err
	}
	if plan.insert {
		if err := guardWAPVisitInsertIdentity(ctx, conn); err != nil {
			return 0, err
		}
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		var native *mysql.MySQLError
		if plan.insert && errors.As(err, &native) && (native.Number == 1264 || native.Number == 1406 || native.Number == 1048 || native.Number == 1062) {
			return fail("failed INSERT identity allocation")
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return fail("ExecuteQuery Int32 row count")
	}
	return int32(count), nil
}

func (b *WAPUserBLL) UpdateWAPBookEndSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPBookEndQuery, ErrWAPBookEndWritePending)
}

func (b *WAPUserBLL) UpdateWAPBookDownSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPBookDownQuery, ErrWAPBookDownWritePending)
}

func (b *WAPUserBLL) updateBookManagementSQL(ctx context.Context, source legacy.Text, execute func(*WAPBLLConnection, context.Context, legacy.Text) (int32, error), pending error) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, source legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, fmt.Errorf("%w: saved MainBLL DAL receiver", pending)
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return auth.UpdateSQLWAPUserDAL(source, auth.WAPUserVisitDALSteps{
			Connection: func() (any, error) { return dal.connection, nil },
			ExecuteQuery: func(owner any, source legacy.Text) (int32, error) {
				connection, ok := owner.(*WAPBLLConnection)
				if !ok {
					return 0, fmt.Errorf("%w: saved MainBLL DAL connection", pending)
				}
				return execute(connection, ctx, source)
			},
		})
	}})
}
