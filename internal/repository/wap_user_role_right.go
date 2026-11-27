package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPUserRoleRightPending = errors.New("original MainBll siteRight update compatibility is pending")

const roleRightUpdateQuery = "UPDATE `user` SET `siteRight`=? WHERE `siteid`=?"

func roleRightPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPUserRoleRightPending, stage)
}

func planWAPRoleRight(source legacy.Text) ([]any, error) {
	tokens, literals, err := userVisitWriteTokensWithSymbols(source, "=+-")
	if err != nil || len(literals) != 0 {
		return nil, roleRightPending("raw SMALLINT literal command")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}}
	if !p.take("update") || p.ident() != "user" || !p.take("set") || p.ident() != "siteright" || !p.take("=") {
		return nil, roleRightPending("original siteRight assignment")
	}
	var value any
	if !p.take("null") {
		n, err := p.integer()
		if err != nil || n < math.MinInt16 || n > math.MaxInt16 {
			return nil, roleRightPending("SMALLINT literal/native failure domain")
		}
		value = n
	}
	if !p.take("where") || p.ident() != "siteid" || !p.take("=") {
		return nil, roleRightPending("original all-site scope")
	}
	site, err := p.integer()
	if err != nil || p.pos != len(tokens) {
		return nil, roleRightPending("BigInt site/trailing command domain")
	}
	return []any{value, site}, nil
}

func (c *WAPBLLConnection) executeWAPRoleRight(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, roleRightPending("saved MainBll command connection")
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
	if len(source) == 1 && source[0] == ' ' {
		return -1, nil
	}
	args, err := planWAPRoleRight(source)
	if err != nil {
		return 0, err
	}
	if !c.userVisitWriteFoundRows {
		return 0, roleRightPending("matched-row connector capability")
	}
	if err := guardWAPUserPersonal(ctx, conn, 4096); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrWAPUserRoleRightPending, err)
	}
	result, err := conn.ExecContext(ctx, roleRightUpdateQuery, args...)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("%w: post-command RowsAffected: %w", ErrWAPUserRoleRightPending, err)
	}
	if count < math.MinInt32 || count > math.MaxInt32 {
		return 0, roleRightPending("post-command Int32 result")
	}
	return int32(count), nil
}

func (b *WAPUserBLL) UpdateSQLRoleRight(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, raw legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, roleRightPending("saved MainBll DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return auth.UpdateSQLWAPUserDAL(raw, auth.WAPUserVisitDALSteps{
			Connection: func() (any, error) { return dal.connection, nil },
			ExecuteQuery: func(owner any, raw legacy.Text) (int32, error) {
				c, ok := owner.(*WAPBLLConnection)
				if !ok {
					return 0, roleRightPending("saved command receiver")
				}
				return c.executeWAPRoleRight(ctx, raw)
			},
		})
	}})
}
