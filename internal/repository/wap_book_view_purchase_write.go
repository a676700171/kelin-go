package repository

import (
	"context"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Purchase commands are separate from the column-charge command family. In
// particular, the original buyer/author balance predicate has no siteid.
func planWAPBookViewPurchaseWrite(source legacy.Text) (userVisitWritePlan, error) {
	// Dispatch before lexing: an original adjacent -- can comment out quotes
	// and other otherwise-invalid tokens as well as the userid predicate.
	if isWAPChargeMoneyWrite(source) {
		return planWAPBookViewPurchaseMoneyWrite(source)
	}
	if isWAPBookViewPurchaseRMBWrite(source) {
		return planWAPBookViewPurchaseRMBWrite(source)
	}
	if isWAPChargeBanklogWrite(source) {
		return planWAPChargeBanklogWrite(source)
	}
	tokens, _, err := chargeBanklogSQLTokens(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}}
	if !p.take("update") {
		return userVisitWritePlan{}, userVisitStoragePending("purchase INSERT money/IDENTITY native evidence")
	}
	switch p.ident() {
	case "fcount":
		if !p.take("set") || p.ident() != "submoneyflag" {
			return userVisitWritePlan{}, userVisitStoragePending("purchase flag assignment shape")
		}
		return planFcountPasswordFlagWrite(source)
	case "user":
		return planWAPBookViewPurchaseMoneyWrite(source)
	default:
		return userVisitWritePlan{}, userVisitStoragePending("purchase original table profile")
	}
}

func planWAPBookViewPurchaseMoneyWrite(source legacy.Text) (userVisitWritePlan, error) {
	clean, comment, err := chargeMoneyUncomment(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	tokens, literals, err := userVisitWriteTokens(clean)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "user" || !p.take("set") {
		return userVisitWritePlan{}, userVisitStoragePending("purchase balance UPDATE shape")
	}
	column := p.ident()
	if column == "rmb" {
		return planWAPBookViewPurchaseRMBWrite(source)
	}
	if column != "money" || !p.take("=") || p.ident() != "money" {
		return userVisitWritePlan{}, userVisitStoragePending("purchase money assignment")
	}
	assignment := "`money`"
	var args []any
	operator := ""
	if p.take("-") {
		operator = "-"
	} else if p.take("+") {
		operator = "+"
	}
	if operator != "" {
		amount, err := chargeMoneyInteger(&p)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		assignment = "CAST(`money` AS DECIMAL(38,0))" + operator + "CAST(? AS DECIMAL(38,0))"
		args = append(args, amount)
	} else if !comment {
		return userVisitWritePlan{}, userVisitStoragePending("purchase money operator/comment shape")
	}
	query := "UPDATE `user` SET `money`=" + assignment
	if p.take("where") {
		if p.ident() != "userid" || !p.take("=") {
			return userVisitWritePlan{}, userVisitStoragePending("purchase original userid-only predicate")
		}
		user, err := chargeMoneyInteger(&p)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		query += " WHERE `userid`=CAST(? AS DECIMAL(38,0))"
		args = append(args, user)
	} else if !comment {
		return userVisitWritePlan{}, userVisitStoragePending("purchase money missing original WHERE")
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("purchase money trailing expression/batch")
	}
	return userVisitWritePlan{table: "user", query: query, args: args, chargeMoney: true}, nil
}

// ExecuteWAPBookViewPurchaseQuery executes only one original command. Callers
// must not batch the five calls, add a transaction, or undo an earlier success.
// This bounded adapter is not evidence that the complete purchase is ready.
func (c *WAPBLLConnection) ExecuteWAPBookViewPurchaseQuery(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, userVisitStoragePending("saved purchase user DAL command pool")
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
		return 0, userVisitStoragePending("purchase connector CLIENT_FOUND_ROWS proof")
	}
	plan, err := planWAPBookViewPurchaseWrite(source)
	if err != nil {
		return 0, err
	}
	switch plan.table {
	case "fcount":
		err = guardFcountVisitWrite(ctx, conn)
	case "user":
		err = guardUserVisitWrite(ctx, conn)
		if err == nil && isWAPBookViewPurchaseRMBWrite(source) {
			err = guardWAPBookViewPurchaseRMBWrite(ctx, conn)
		}
	case "wap_banklog":
		err = guardWAPChargeBanklogWrite(ctx, conn)
	default:
		err = userVisitStoragePending("purchase mapped table profile")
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
		if errors.As(err, &native) {
			if isWAPBookViewPurchaseRMBWrite(source) && native.Number == 1264 && wapBookViewPurchaseRMBOverflowMessage(native.Message) {
				return 0, &WAPBookViewPurchaseRMBOverflow{Cause: err}
			}
			if plan.chargeMoney && native.Number == 1264 && chargeMoneyOverflowMessage(native.Message) {
				return 0, &WAPChargeMoneyWriteOverflow{Cause: err}
			}
			if plan.insert && (native.Number == 1406 || native.Number == 1264 || native.Number == 1048) {
				return 0, wapBookViewPurchaseInsertIdentityFailure(plan.table, err)
			}
			if plan.table == "fcount" && native.Number == 3141 {
				return 0, userVisitStoragePending("purchase atomic fip comparison outside witnessed stored domain")
			}
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, userVisitStoragePending("purchase ExecuteQuery Int32 matched row count")
	}
	return int32(count), nil
}

func (b *WAPUserBLL) UpdateWAPBookViewPurchaseSQL(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, source legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, userVisitStoragePending("purchase DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		p := auth.WAPUserVisitDALSteps{
			Connection: func() (any, error) { return dal.connection, nil },
			ExecuteQuery: func(owner any, sql legacy.Text) (int32, error) {
				connection, ok := owner.(*WAPBLLConnection)
				if !ok {
					return 0, userVisitStoragePending("purchase saved connection provider")
				}
				return connection.ExecuteWAPBookViewPurchaseQuery(ctx, sql)
			},
		}
		return auth.UpdateSQLWAPUserDAL(source, p)
	}})
}
