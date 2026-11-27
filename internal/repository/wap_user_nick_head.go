package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"kelin-go/internal/legacy"
)

// These raw leaves do not expand either Visit's or password's SQL grammar.
func planWAPUserNickHead(source legacy.Text, column string) (wapUserPersonalPlan, error) {
	limit := 16
	if column == "headimg" {
		limit = 100
	} else if column != "nickname" {
		return wapUserPersonalPlan{}, personalWritePending("nickname/headimg column")
	}
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return wapUserPersonalPlan{}, personalWritePending("nickname/headimg raw token domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "user" || !p.take("set") || p.ident() != column || !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" || len(literals) != 1 {
		return wapUserPersonalPlan{}, personalWritePending("original nickname/headimg command shape")
	}
	p.pos++
	if !p.take("where") || p.ident() != "siteid" || !p.take("=") {
		return wapUserPersonalPlan{}, personalWritePending("nickname/headimg site predicate")
	}
	site, err := p.number()
	if err != nil {
		return wapUserPersonalPlan{}, personalWritePending("nickname/headimg site literal")
	}
	if !p.take("and") || p.ident() != "userid" || !p.take("=") {
		return wapUserPersonalPlan{}, personalWritePending("nickname/headimg user predicate")
	}
	user, err := p.number()
	if err != nil || p.pos != len(tokens) {
		return wapUserPersonalPlan{}, personalWritePending("nickname/headimg user literal or trailing command")
	}
	// Original raw SQL has a non-N literal, unlike nickname's typed lookup.
	wire, err := legacy.SQLVarCharCP936(literals[0])
	if err != nil {
		return wapUserPersonalPlan{}, err
	}
	if len(wire) > limit {
		return wapUserPersonalPlan{}, personalWritePending("nickname/headimg original column overflow domain")
	}
	return wapUserPersonalPlan{
		query: "UPDATE `user` SET `" + column + "`=? WHERE `siteid`=" + site + " AND `userid`=" + user,
		args:  []any{wire.String()}, packetBytes: 4096 + int64(len(wire.String()))*2,
	}, nil
}

func (b *WAPUserBLL) UpdateSQLPersonalNickname(ctx context.Context, source legacy.Text) error {
	return b.executePersonal(ctx, true, func() (wapUserPersonalPlan, error) { return planWAPUserNickHead(source, "nickname") })
}

func (b *WAPUserBLL) UpdateSQLPersonalHead(ctx context.Context, source legacy.Text) error {
	return b.executePersonal(ctx, true, func() (wapUserPersonalPlan, error) { return planWAPUserNickHead(source, "headimg") })
}

const wapUserNicknameLookupSQL = "SELECT `userid`,`nickname` FROM `user` WHERE `siteid`=?"

func personalNicknameKey(value legacy.Text) (string, error) {
	if !replyAddWellFormed(value) {
		return "", personalWritePending("nickname NVARCHAR surrogate comparison domain")
	}
	key, err := wapVuserComparisonKey(value.String())
	if err != nil {
		return "", fmt.Errorf("%w: nickname Chinese_PRC_CI_AS comparison domain", ErrWAPUserPersonalWritePending)
	}
	return key, nil
}

// Preserve the saved DAL and typed BigInt/NVarChar lookup. MySQL's imported
// binary collation is not a substitute for the original CI_AS equality.
func (b *WAPUserBLL) HasExistPersonalNickname(ctx context.Context, site, nickname legacy.Text) (bool, error) {
	if b == nil || b.dal == nil {
		return false, legacy.ErrCLRNullString
	}
	c := b.dal.connection
	if c == nil || c.CommandDB == nil {
		return false, personalWritePending("saved nickname DAL CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	number, err := legacy.CoerceSQLBigInt(site)
	if err != nil {
		return false, err
	}
	var key string
	if nickname != nil {
		key, err = personalNicknameKey(nickname)
		if err != nil {
			return false, err
		}
	}
	rows, err := conn.QueryContext(ctx, wapUserNicknameLookupSQL, number)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var unknown error
	matched := false
	for rows.Next() {
		var user, candidate sql.NullString
		if err := rows.Scan(&user, &candidate); err != nil {
			return false, err
		}
		if !candidate.Valid || nickname == nil {
			continue
		}
		other, err := personalNicknameKey(legacy.TextFromString(candidate.String))
		if err != nil {
			unknown = err
			continue
		}
		matched = matched || other == key
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if matched {
		return true, nil
	}
	return false, unknown
}
