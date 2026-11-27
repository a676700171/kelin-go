package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPBookReplyWritePending = errors.New("original reply continuation storage is pending")

func bookReplyWritePending(domain string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookReplyWritePending, domain)
}

// These are the three independent MainBll commands after reply Add, not a
// general SQL translator. Numeric text not parsed by the original stays SQL.
func planWAPBookReplyWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := chargeBanklogSQLTokens(source)
	if err != nil {
		return userVisitWritePlan{}, bookReplyWritePending("original token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	var plan userVisitWritePlan
	if p.take("insert") {
		plan, err = planBookReplyMessage(&p)
	} else if p.take("update") {
		switch p.ident() {
		case "wap_bbs":
			plan, err = planBookReplyPost(&p)
		case "user":
			plan, err = planBookReplyUser(&p)
		default:
			err = bookReplyWritePending("original continuation table")
		}
	} else {
		err = bookReplyWritePending("original continuation statement")
	}
	if err != nil {
		return userVisitWritePlan{}, bookReplyWritePending(err.Error())
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, bookReplyWritePending("trailing expression/batch")
	}
	return plan, nil
}

func bookReplyWriteWhere(p *userVisitWriteParser, column string) (string, error) {
	if !p.take("where") || p.ident() != column || !p.take("=") {
		return "", bookReplyWritePending("original single numeric predicate")
	}
	return chargeMoneyInteger(p)
}

func planBookReplyPost(p *userVisitWriteParser) (userVisitWritePlan, error) {
	if !p.take("set") || p.ident() != "book_re" || !p.take("=") || p.ident() != "book_re" || !p.take("+") || !p.take("1") {
		return userVisitWritePlan{}, bookReplyWritePending("post reply-count assignment")
	}
	assignments := []string{"`book_re`=CAST(`book_re` AS DECIMAL(38,0))+1"}
	var args []any
	if p.take(",") {
		column := p.ident()
		if column == "redate" {
			if !p.take("=") || p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "string" {
				return userVisitWritePlan{}, bookReplyWritePending("post original DATETIME literal")
			}
			literal, err := p.literal()
			if err != nil {
				return userVisitWritePlan{}, err
			}
			date, err := legacy.ParseCLRVisitGeneralDateZhCN(legacy.TextFromString(literal))
			if err != nil || date.Ticks < 552877920000000000 {
				return userVisitWritePlan{}, bookReplyWritePending("post original DATETIME range/language")
			}
			civil := time.Unix(date.Ticks/10000000-62135596800, 0).UTC()
			assignments = append(assignments, "`reDate`=?")
			args = append(args, civil.Format("2006-01-02 15:04:05"))
			column = ""
			if p.take(",") {
				column = p.ident()
			}
		}
		if column != "" {
			if column != "freeleftmoney" || !p.take("=") || p.ident() != "freeleftmoney" || !p.take("-") {
				return userVisitWritePlan{}, bookReplyWritePending("post reward assignment/order")
			}
			amount, err := chargeMoneyInteger(p)
			if err != nil || strings.HasPrefix(amount, "-") {
				return userVisitWritePlan{}, bookReplyWritePending("post positive boxed reward")
			}
			assignments = append(assignments, "`freeleftmoney`=CAST(`freeleftmoney` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0))")
			args = append(args, amount)
		}
	}
	id, err := bookReplyWriteWhere(p, "id")
	if err != nil {
		return userVisitWritePlan{}, err
	}
	args = append(args, id)
	return userVisitWritePlan{table: "wap_bbs", query: "UPDATE `wap_bbs` SET " + strings.Join(assignments, ",") + " WHERE `id`=CAST(? AS DECIMAL(38,0))", args: args}, nil
}

func planBookReplyUser(p *userVisitWriteParser) (userVisitWritePlan, error) {
	if !p.take("set") || p.ident() != "money" || !p.take("=") || !p.take("(") || p.ident() != "money" || !p.take("+") {
		return userVisitWritePlan{}, bookReplyWritePending("user original parenthesized money sum")
	}
	money, err := chargeMoneyInteger(p)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if !p.take(")") || !p.take(",") || p.ident() != "expr" || !p.take("=") || p.ident() != "expr" || !p.take("+") {
		return userVisitWritePlan{}, bookReplyWritePending("user original experience assignment/order")
	}
	// Original IsNumeric uses Int64.Parse/catch; Add already replaces invalid
	// getexpr with 0. This SQL boundary does not repeat that input fallback.
	expr, err := chargeMoneyInteger(p)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	id, err := bookReplyWriteWhere(p, "userid")
	if err != nil {
		return userVisitWritePlan{}, err
	}
	query := "UPDATE `user` SET `money`=(CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))"
	return userVisitWritePlan{table: "user", query: query, args: []any{money, expr, id}}, nil
}

func planBookReplyMessage(p *userVisitWriteParser) (userVisitWritePlan, error) {
	if !p.take("into") || p.ident() != "wap_message" || !p.take("(") {
		return userVisitWritePlan{}, bookReplyWritePending("original message INSERT")
	}
	columns := []string{"siteid", "userid", "nickname", "title", "content", "touserid", "issystem"}
	for i, column := range columns {
		if i > 0 && !p.take(",") || p.ident() != column {
			return userVisitWritePlan{}, bookReplyWritePending("original message column order")
		}
	}
	if !p.take(")") || !p.take("values") || !p.take("(") {
		return userVisitWritePlan{}, bookReplyWritePending("original message values")
	}
	var args []any
	values := make([]string, len(columns))
	for i, column := range columns {
		if i > 0 && !p.take(",") {
			return userVisitWritePlan{}, bookReplyWritePending("original message value order")
		}
		if column == "nickname" || column == "title" || column == "content" {
			value, err := p.literalWithByteLimit(8000)
			if err != nil {
				return userVisitWritePlan{}, err
			}
			units := legacy.TextFromString(value)
			if column == "nickname" && len(units) > 50 {
				for _, unit := range units[50:] {
					if unit != ' ' {
						return userVisitWritePlan{}, bookReplyWritePending("message truncation/failed identity")
					}
				}
				value = units[:50].String()
			}
			values[i] = "?"
			args = append(args, value)
			continue
		}
		number, err := chargeMoneyInteger(p)
		if err != nil || column == "issystem" && number != "0" {
			return userVisitWritePlan{}, bookReplyWritePending("message numeric/failed identity domain")
		}
		values[i] = "CAST(? AS DECIMAL(38,0))"
		args = append(args, number)
	}
	if !p.take(")") {
		return userVisitWritePlan{}, bookReplyWritePending("message final parenthesis")
	}
	return userVisitWritePlan{table: "wap_message", insert: true, query: "INSERT INTO `wap_message` (`" + strings.Join(columns, "`,`") + "`,`addtime`) VALUES(" + strings.Join(values, ",") + "," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ")", args: args}, nil
}

const wapBookReplyMessageMappedDDL = "CREATE TABLE `wap_message` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint DEFAULT '0',\n" +
	"  `userid` bigint DEFAULT '0',\n" +
	"  `nickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `title` longtext COLLATE utf8mb4_bin,\n" +
	"  `content` longtext COLLATE utf8mb4_bin,\n" +
	"  `touserid` bigint DEFAULT '0',\n" +
	"  `tonickname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `isnew` smallint DEFAULT '1',\n" +
	"  `issystem` smallint DEFAULT '0',\n" +
	"  `addtime` datetime DEFAULT CURRENT_TIMESTAMP,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`),\n" +
	"  KEY `PK_touserid` (`touserid`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

func wapBookReplyMessageDDLProven(ddl string) bool {
	for name, kind := range map[string]string{"nickname": "varchar(50)", "title": "longtext", "content": "longtext", "tonickname": "varchar(50)"} {
		prefix := "\n  `" + name + "` " + kind
		ddl = strings.Replace(ddl, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", prefix+" COLLATE utf8mb4_bin", 1)
	}
	lines := strings.Split(ddl, "\n")
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return strings.Join(lines, "\n") == wapBookReplyMessageMappedDDL
}

type WAPBookReplyWriteOverflow struct{ Cause error }

func (*WAPBookReplyWriteOverflow) Error() string {
	return "original reply continuation BIGINT overflow"
}
func (e *WAPBookReplyWriteOverflow) Unwrap() error { return e.Cause }
func (*WAPBookReplyWriteOverflow) CLRType() string { return "System.Data.SqlClient.SqlException" }
func (*WAPBookReplyWriteOverflow) SQLNumber() int  { return 8115 }

func (c *WAPBLLConnection) ExecuteWAPBookReplyQuery(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, bookReplyWritePending("saved reply MainBLL command pool")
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
		return 0, bookReplyWritePending("CLIENT_FOUND_ROWS proof")
	}
	plan, err := planWAPBookReplyWrite(source)
	if err != nil {
		return 0, err
	}
	switch plan.table {
	case "user":
		err = guardWAPVisitWrite(ctx, conn, "user", bookReplyRewardDDLProven)
	case "wap_bbs":
		err = guardWAPBBSXiNuHanDDL(ctx, conn, bookReplyPostDDLProven)
	case "wap_message":
		err = guardWAPVisitWrite(ctx, conn, "wap_message", bookReplyMessageDDLProven)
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
			if plan.insert && (native.Number == 1264 || native.Number == 1406 || native.Number == 1048 || native.Number == 1062) {
				return 0, bookReplyWritePending("message failed INSERT identity allocation")
			}
			if !plan.insert && native.Number == 1264 {
				for _, column := range []string{"money", "expr", "book_re", "freeleftmoney"} {
					if strings.Contains(strings.ToLower(native.Message), "for column '"+column+"'") {
						return 0, &WAPBookReplyWriteOverflow{Cause: err}
					}
				}
			}
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, bookReplyWritePending("ExecuteQuery Int32 row count")
	}
	return int32(count), nil
}

// UpdateSQL still captures the original BLL's saved DAL and widens the returned
// Int32. Each command opens/closes its own connection; no encompassing tx.
func (b *WAPUserBLL) UpdateWAPBookReplySQL(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, source legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, bookReplyWritePending("saved MainBLL DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		p := auth.WAPUserVisitDALSteps{
			Connection: func() (any, error) { return dal.connection, nil },
			ExecuteQuery: func(owner any, source legacy.Text) (int32, error) {
				connection, ok := owner.(*WAPBLLConnection)
				if !ok {
					return 0, bookReplyWritePending("saved MainBLL DAL connection")
				}
				return connection.ExecuteWAPBookReplyQuery(ctx, source)
			},
		}
		return auth.UpdateSQLWAPUserDAL(source, p)
	}})
}
