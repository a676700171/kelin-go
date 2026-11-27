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

var ErrWAPBookLockWritePending = errors.New("original lock continuation storage is pending")

func bookLockWritePending(domain string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookLockWritePending, domain)
}

// Only the lock/unlock post update and its two independent inserts. Other
// management actions need their own original assignments and acceptance.
func planWAPBookLockWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := chargeBanklogSQLTokens(source)
	if err != nil {
		return userVisitWritePlan{}, bookLockWritePending("original token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if p.take("insert") {
		next := p
		if next.take("into") && next.ident() == "wap_log" {
			plan, err := planWAPVisitInsertType(source, "0")
			if err != nil {
				return userVisitWritePlan{}, bookLockWritePending(err.Error())
			}
			return plan, nil
		}
		plan, err := planBookReplyMessage(&p)
		if err != nil || p.pos != len(tokens) {
			return userVisitWritePlan{}, bookLockWritePending("original notification INSERT shape/literals")
		}
		return plan, nil
	}
	if !p.take("update") || p.ident() != "wap_bbs" || !p.take("set") || p.ident() != "islock" || !p.take("=") {
		return userVisitWritePlan{}, bookLockWritePending("original lock UPDATE")
	}
	state, err := chargeMoneyInteger(&p)
	if err != nil || state != "0" && state != "1" {
		return userVisitWritePlan{}, bookLockWritePending("lock/unlock assignment")
	}
	if !p.take(",") || p.ident() != "whylock" || !p.take("=") {
		return userVisitWritePlan{}, bookLockWritePending("original reason assignment order")
	}
	reason, err := p.literalWithByteLimit(8000)
	if err != nil {
		return userVisitWritePlan{}, bookLockWritePending("reason non-N literal")
	}
	if !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return userVisitWritePlan{}, bookLockWritePending("original site predicate")
	}
	site, err := chargeMoneyInteger(&p)
	if err != nil || !p.take("and") || p.ident() != "id" || !p.take("=") {
		return userVisitWritePlan{}, bookLockWritePending("original post predicate")
	}
	id, err := chargeMoneyInteger(&p)
	if err != nil || p.pos != len(tokens) {
		return userVisitWritePlan{}, bookLockWritePending("post predicate/trailing expression")
	}
	return userVisitWritePlan{table: "wap_bbs", query: "UPDATE `wap_bbs` SET `islock`=CAST(? AS DECIMAL(38,0)),`whylock`=? WHERE `userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))", args: []any{state, reason, site, id}}, nil
}

func (c *WAPBLLConnection) ExecuteWAPBookLockQuery(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, bookLockWritePending("saved MainBLL command pool")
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
		return 0, bookLockWritePending("CLIENT_FOUND_ROWS proof")
	}
	plan, err := planWAPBookLockWrite(source)
	if err != nil {
		return 0, err
	}
	switch plan.table {
	case "wap_bbs":
		err = guardWAPBBSXiNuHan(ctx, conn)
	case "wap_message":
		err = guardWAPVisitWrite(ctx, conn, "wap_message", wapBookReplyMessageDDLProven)
	case "wap_log":
		err = guardWAPLogVisitWrite(ctx, conn)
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
			return 0, bookLockWritePending("failed INSERT identity allocation")
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, bookLockWritePending("ExecuteQuery Int32 row count")
	}
	return int32(count), nil
}

// Preserve the BLL/DAL owners and one independent ExecuteQuery per command.
func (b *WAPUserBLL) UpdateWAPBookLockSQL(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, source legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, bookLockWritePending("saved MainBLL DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return auth.UpdateSQLWAPUserDAL(source, auth.WAPUserVisitDALSteps{
			Connection: func() (any, error) { return dal.connection, nil },
			ExecuteQuery: func(owner any, source legacy.Text) (int32, error) {
				connection, ok := owner.(*WAPBLLConnection)
				if !ok {
					return 0, bookLockWritePending("saved MainBLL DAL connection")
				}
				return connection.ExecuteWAPBookLockQuery(ctx, source)
			},
		})
	}})
}
