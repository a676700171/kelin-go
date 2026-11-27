package repository

import (
	"context"
	"database/sql"
	"time"

	"kelin-go/internal/legacy"
)

func planWAPBookAddReward(source legacy.Text) (userVisitWritePlan, error) {
	// Preserve SQL Server's adjacent -- boundary before parameterizing signs.
	clean, _, err := chargeMoneyUncomment(source)
	if err != nil {
		return userVisitWritePlan{}, bbsAddStoragePending("post reward literal/token domain")
	}
	tokens, literals, err := chargeBanklogSQLTokens(clean)
	if err != nil {
		return userVisitWritePlan{}, bbsAddStoragePending("post reward literal/token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "user" || !p.take("set") || p.ident() != "money" || !p.take("=") || !p.take("(") || p.ident() != "money" || !p.take("+") {
		return userVisitWritePlan{}, bbsAddStoragePending("original post reward shape")
	}
	money, err := chargeMoneyInteger(&p)
	if err != nil || !p.take("-") {
		return userVisitWritePlan{}, bbsAddStoragePending("original post reward sum/subtraction")
	}
	send, err := chargeMoneyInteger(&p)
	if err != nil || !p.take(")") || !p.take(",") || p.ident() != "expr" || !p.take("=") || p.ident() != "expr" || !p.take("+") {
		return userVisitWritePlan{}, bbsAddStoragePending("original post reward assignment order")
	}
	expr, err := chargeMoneyInteger(&p)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	id, err := bookReplyWriteWhere(&p, "userid")
	if err != nil || p.pos != len(tokens) {
		return userVisitWritePlan{}, bbsAddStoragePending("original post reward predicate/trailing expression")
	}
	return userVisitWritePlan{table: "user", query: "UPDATE `user` SET `money`=(CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0))),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))", args: []any{money, send, expr, id}}, nil
}

func (b *WAPUserBLL) UpdateWAPBookAddReward(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil || b.dal == nil {
		return 0, legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil {
		return 0, bbsAddStoragePending("saved post MainBLL command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	plan, err := planWAPBookAddReward(source)
	if err != nil {
		return 0, err
	}
	if !c.userVisitWriteFoundRows {
		return 0, bbsAddStoragePending("post reward CLIENT_FOUND_ROWS proof")
	}
	if err := guardWAPBookAddReward(ctx, conn); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return 0, err
	}
	return adminLayoutTipRowsAffected(result)
}

// The page must prove its normal continuation before its first INSERT. This
// metadata check does not evaluate future reward values or execute that UPDATE.
func (b *WAPUserBLL) CheckBookAddRewardProfile(ctx context.Context) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil || !c.userVisitWriteFoundRows {
		return bbsAddStoragePending("saved post MainBLL matched-row pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return guardWAPBookAddReward(ctx, conn)
}

// Shared saved pools may have a single connection. Admission must not wait for
// a second lease while the post holds the only one; no command is written here.
func (b *WAPUserBLL) CheckBookAddRewardProfileOn(ctx context.Context, owner *WAPBLLConnection, held *sql.Conn) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil || !c.userVisitWriteFoundRows {
		return bbsAddStoragePending("saved post MainBLL matched-row pool")
	}
	if owner != nil && owner.CommandDB == c.CommandDB {
		if held == nil {
			return bbsAddStoragePending("post admission held connection")
		}
		return guardWAPBookAddReward(ctx, held)
	}
	return b.CheckBookAddRewardProfile(ctx)
}
