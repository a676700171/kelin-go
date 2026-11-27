package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/legacy"
)

func signinSubmitLiteral(p *userVisitWriteParser) (legacy.Text, error) {
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "string" {
		return nil, signinMainWritePending("submit non-N string literal")
	}
	index, err := strconv.Atoi(p.tokens[p.pos].text)
	if err != nil || index < 0 || index >= len(p.literals) {
		return nil, signinMainWritePending("submit literal index")
	}
	p.pos++
	return p.literals[index], nil
}

func signinSubmitString(p *userVisitWriteParser) (string, error) {
	text, err := signinSubmitLiteral(p)
	if err != nil {
		return "", err
	}
	value, err := legacy.SQLVarCharCP936(text)
	return value.String(), err
}

func signinSubmitDate(p *userVisitWriteParser) (string, error) {
	text, err := signinSubmitLiteral(p)
	if err != nil {
		return "", err
	}
	date, err := legacy.ParseCLRVisitGeneralDateZhCN(text)
	if err != nil || date.Ticks < 552877920000000000 {
		return "", signinMainWritePending("submit original general DATETIME literal")
	}
	return time.Unix(date.Ticks/10000000-62135596800, 0).UTC().Format("2006-01-02 15:04:05"), nil
}

func signinSubmitUserWhere(p *userVisitWriteParser) (string, error) {
	if !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return "", signinMainWritePending("submit userid-only predicate")
	}
	return chargeMoneyInteger(p)
}

func planWAPSigninSubmitWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, signinMainWritePending("submit token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	var plan userVisitWritePlan
	switch {
	case p.take("insert"):
		if !p.take("into") {
			return plan, signinMainWritePending("submit INSERT INTO")
		}
		table := p.ident()
		var columns, values []string
		switch table {
		case "wap_qiandao":
			columns = []string{"userid", "content", "date", "siteid"}
			values = []string{"number", "text", "date", "number"}
		case "wap_qiandao_total":
			columns = []string{"userid", "Total", "LastSigninTime", "siteid"}
			values = []string{"number", "one", "date", "number"}
		case "wap_message":
			columns = []string{"siteid", "userid", "nickname", "title", "content", "touserid", "issystem"}
			values = []string{"number", "number", "text", "text", "text", "number", "zero"}
		default:
			return plan, signinMainWritePending("submit INSERT table")
		}
		if !p.take("(") {
			return plan, signinMainWritePending("submit INSERT columns")
		}
		var names []string
		for i, column := range columns {
			if i > 0 && !p.take(",") || p.ident() != strings.ToLower(column) {
				return plan, signinMainWritePending("submit exact INSERT column order")
			}
			names = append(names, "`"+column+"`")
		}
		if !p.take(")") || !p.take("values") || !p.take("(") {
			return plan, signinMainWritePending("submit INSERT values")
		}
		var placeholders []string
		var args []any
		for i, kind := range values {
			if i > 0 && !p.take(",") {
				return plan, signinMainWritePending("submit INSERT separator")
			}
			var value string
			placeholder := "?"
			switch kind {
			case "text":
				value, err = signinSubmitString(&p)
			case "date":
				value, err = signinSubmitDate(&p)
			default:
				value, err = chargeMoneyInteger(&p)
				placeholder = "CAST(? AS DECIMAL(38,0))"
				if err == nil && (kind == "one" && value != "1" || kind == "zero" && value != "0") {
					err = signinMainWritePending("submit literal Total/issystem")
				}
			}
			if err != nil {
				return plan, err
			}
			args = append(args, value)
			placeholders = append(placeholders, placeholder)
		}
		if !p.take(")") {
			return plan, signinMainWritePending("submit INSERT terminator")
		}
		plan = userVisitWritePlan{table: table, insert: true, query: "INSERT INTO `" + table + "` (" + strings.Join(names, ",") + ") VALUES(" + strings.Join(placeholders, ",") + ")", args: args}
		if table == "wap_message" {
			// Original addtime is omitted and evaluates GETDATE -> SMALLDATETIME.
			// Restored MySQL lost that default; translate it in this SQL only.
			names = append(names, "`addtime`")
			placeholders = append(placeholders, visitSmallClockSQL("CURRENT_TIMESTAMP(6)"))
			plan.query = "INSERT INTO `wap_message` (" + strings.Join(names, ",") + ") VALUES(" + strings.Join(placeholders, ",") + ")"
		}
	case p.take("update"):
		table := p.ident()
		if !p.take("set") {
			return plan, signinMainWritePending("submit UPDATE assignments")
		}
		column := p.ident()
		if !p.take("=") {
			return plan, signinMainWritePending("submit UPDATE value")
		}
		switch {
		case table == "user" && column == "moneyname":
			value, err := signinSubmitString(&p)
			if err != nil {
				return plan, err
			}
			id, err := signinSubmitUserWhere(&p)
			if err != nil {
				return plan, err
			}
			plan = userVisitWritePlan{table: table, query: "UPDATE `user` SET `moneyname`=? WHERE `userid`=CAST(? AS DECIMAL(38,0))", args: []any{value, id}}
		case table == "wap_qiandao_total" && column == "total":
			if p.ident() != "total" || !p.take("+") || !p.take("1") || !p.take(",") || p.ident() != "lastsignintime" || !p.take("=") {
				return plan, signinMainWritePending("submit Total increment order")
			}
			date, err := signinSubmitDate(&p)
			if err != nil {
				return plan, err
			}
			id, err := signinSubmitUserWhere(&p)
			if err != nil {
				return plan, err
			}
			plan = userVisitWritePlan{table: table, query: "UPDATE `wap_qiandao_total` SET `Total`=CAST(`Total` AS DECIMAL(38,0))+1,`LastSigninTime`=? WHERE `userid`=CAST(? AS DECIMAL(38,0))", args: []any{date, id}}
		case table == "user" && column == "money":
			if p.ident() != "money" || !p.take("+") {
				return plan, signinMainWritePending("submit money addition")
			}
			coin, err := chargeMoneyInteger(&p)
			if err != nil || !p.take(",") || p.ident() != "expr" || !p.take("=") || p.ident() != "expr" || !p.take("+") {
				return plan, signinMainWritePending("submit reward assignment order")
			}
			experience, err := chargeMoneyInteger(&p)
			if err != nil {
				return plan, err
			}
			id, err := signinSubmitUserWhere(&p)
			if err != nil {
				return plan, err
			}
			plan = userVisitWritePlan{table: table, query: "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))", args: []any{coin, experience, id}}
		default:
			return plan, signinMainWritePending("submit original UPDATE shape")
		}
	default:
		return plan, signinMainWritePending("submit original statement")
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, signinMainWritePending("submit trailing expression/batch")
	}
	return plan, nil
}

func guardWAPSigninSubmitWrite(ctx context.Context, conn *sql.Conn, table string) error {
	switch table {
	case "wap_qiandao", "wap_qiandao_total":
		return guardWAPSigninMainWrite(ctx, conn, table)
	case "user":
		return guardWAPVisitWrite(ctx, conn, table, signinSubmitUserDDLProven)
	case "wap_message":
		return guardWAPVisitWrite(ctx, conn, table, signinSubmitMessageDDLProven)
	}
	return signinMainWritePending("submit table metadata admission")
}

// Limited to the six parsed Signin statements, not a shared privilege/schema
// relaxation. Updates evaluate no user defaults; message supplies its clock.
func signinSubmitUserDDLProven(ddl string) bool {
	return userVisitWriteDDLProven(ddl) || onlineVisitDDLProven("user", ddl)
}

func signinSubmitMessageDDLProven(ddl string) bool {
	return wapBookReplyMessageDDLProven(ddl) || onlineBookReplyInsertDDLProven("wap_message", ddl)
}

func (c *WAPBLLConnection) ExecuteWAPSigninSubmitQuery(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, signinMainWritePending("saved submit MainBLL command pool")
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
		return 0, signinMainWritePending("submit CLIENT_FOUND_ROWS proof")
	}
	plan, err := planWAPSigninSubmitWrite(source)
	if err != nil {
		return 0, err
	}
	if err := guardWAPSigninSubmitWrite(ctx, conn, plan.table); err != nil {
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
			return 0, signinMainWritePending("failed submit INSERT identity allocation")
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, signinMainWritePending("submit ExecuteQuery Int32 count")
	}
	return int32(count), nil
}

func (b *WAPUserBLL) UpdateWAPSigninSubmitSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPSigninSubmitQuery, ErrWAPSigninMainWritePending)
}
