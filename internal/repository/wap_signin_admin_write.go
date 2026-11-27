package repository

import (
	"context"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

func planWAPSigninAdminWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, signinMainWritePending("Admin token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "wap_qiandao_config" || !p.take("set") || p.pos >= len(p.tokens) {
		return userVisitWritePlan{}, signinMainWritePending("Admin exact Config UPDATE")
	}
	var columns []string
	switch strings.ToLower(p.tokens[p.pos].text) {
	case "sitename":
		columns = []string{"Sitename", "face", "Greetings", "DLLKEY"}
	case "coin":
		columns = []string{"coin", "experience", "CoinIncrease", "ExperienceIncrease", "ALLCoinIncrease", "FirstSigninCoin", "FirstSigninExperience", "ALLFirstSigninCoin", "ALLFirstSigninExperience"}
	case "signincap":
		columns = []string{"SigninCap", "SigninFloor", "NewSigninTop", "StarSigninTop"}
	default:
		return userVisitWritePlan{}, signinMainWritePending("Admin original assignment group")
	}
	var assignments []string
	var args []any
	for i, column := range columns {
		if i > 0 && !p.take(",") || p.ident() != strings.ToLower(column) || !p.take("=") {
			return userVisitWritePlan{}, signinMainWritePending("Admin assignment columns/order")
		}
		switch column {
		case "Sitename", "face", "Greetings", "DLLKEY", "CoinIncrease", "ExperienceIncrease":
			if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "string" {
				return userVisitWritePlan{}, signinMainWritePending("Admin original non-N literal")
			}
			index, _ := strconv.Atoi(p.tokens[p.pos].text)
			p.pos++
			value, err := legacy.SQLVarCharCP936(p.literals[index])
			if err != nil {
				return userVisitWritePlan{}, err
			}
			args = append(args, value.String())
			assignments = append(assignments, "`"+column+"`=?")
		default:
			number, err := chargeMoneyInteger(&p)
			if err != nil {
				return userVisitWritePlan{}, signinMainWritePending("Admin numeric literal domain")
			}
			args = append(args, number)
			assignments = append(assignments, "`"+column+"`=CAST(? AS DECIMAL(38,0))")
		}
	}
	if !p.take("where") || p.ident() != "siteid" || !p.take("=") {
		return userVisitWritePlan{}, signinMainWritePending("Admin exact site-only predicate")
	}
	site, err := chargeMoneyInteger(&p)
	if err != nil || p.pos != len(tokens) {
		return userVisitWritePlan{}, signinMainWritePending("Admin site numeric/trailing domain")
	}
	args = append(args, site)
	return userVisitWritePlan{table: "wap_qiandao_config", query: "UPDATE `wap_qiandao_config` SET " + strings.Join(assignments, ",") + " WHERE `siteid`=CAST(? AS DECIMAL(38,0))", args: args}, nil
}

func (c *WAPBLLConnection) ExecuteWAPSigninAdminQuery(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, signinMainWritePending("Admin saved MainBLL command pool")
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
		return 0, signinMainWritePending("Admin CLIENT_FOUND_ROWS proof")
	}
	plan, err := planWAPSigninAdminWrite(source)
	if err != nil {
		return 0, err
	}
	if err := guardWAPSigninMainWrite(ctx, conn, plan.table); err != nil {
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
	if count < 0 || count > 2147483647 {
		return 0, signinMainWritePending("Admin ExecuteQuery Int32 count")
	}
	return int32(count), nil
}

func (b *WAPUserBLL) UpdateWAPSigninAdminSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPSigninAdminQuery, ErrWAPSigninMainWritePending)
}
