package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// These plans describe witnessed Visit write shapes, not arbitrary SQL.
// Batches and unproved expressions remain explicit migration dependencies.
type userVisitWritePlan struct {
	table       string
	query       string
	args        []any
	insert      bool
	chargeMoney bool
}

type userVisitWriteParser struct {
	visitSQLParser
	literals []legacy.Text
}

func (p *userVisitWriteParser) take(text string) bool {
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind == "quoted" {
		return false
	}
	return p.visitSQLParser.take(text)
}

func (p *userVisitWriteParser) ident() string {
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "identifier" && p.tokens[p.pos].kind != "quoted" {
		return ""
	}
	value := strings.ToLower(p.tokens[p.pos].text)
	p.pos++
	return value
}

// Keep literal UTF16 until the original non-N CP936 roundtrip. Text.String
// would irreversibly replace lone surrogates before that conversion.
func userVisitWriteTokens(source legacy.Text) ([]visitToken, []legacy.Text, error) {
	return userVisitWriteTokensWithSymbols(source, "(),=+-")
}

func userVisitWriteTokensWithSymbols(source legacy.Text, symbols string) ([]visitToken, []legacy.Text, error) {
	var tokens []visitToken
	var literals []legacy.Text
	for i := 0; i < len(source); {
		c := source[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		if c == '\'' {
			i++
			value := legacy.Text{}
			closed := false
			for i < len(source) {
				if source[i] == '\'' {
					i++
					if i < len(source) && source[i] == '\'' {
						value = append(value, '\'')
						i++
						continue
					}
					closed = true
					break
				}
				value = append(value, source[i])
				i++
			}
			if !closed {
				return nil, nil, userVisitStoragePending("UPDATE literal syntax")
			}
			tokens = append(tokens, visitToken{"string", strconv.Itoa(len(literals))})
			literals = append(literals, value)
			continue
		}
		if c < 128 && strings.ContainsRune(symbols, rune(c)) {
			tokens = append(tokens, visitToken{"symbol", string(rune(c))})
			i++
			continue
		}
		bracket := c == '['
		if bracket {
			i++
		}
		start := i
		for i < len(source) && (source[i] >= 'a' && source[i] <= 'z' || source[i] >= 'A' && source[i] <= 'Z' || source[i] >= '0' && source[i] <= '9' || source[i] == '_') {
			i++
		}
		if i == start {
			return nil, nil, userVisitStoragePending("UPDATE token domain")
		}
		value := source[start:i].String()
		kind := "identifier"
		if !bracket && value[0] >= '0' && value[0] <= '9' {
			kind = "integer"
		}
		if bracket {
			if i >= len(source) || source[i] != ']' {
				return nil, nil, userVisitStoragePending("UPDATE bracket syntax")
			}
			i++
			kind = "quoted"
		}
		tokens = append(tokens, visitToken{kind, value})
	}
	return tokens, literals, nil
}

func (p *userVisitWriteParser) number() (string, error) {
	sign := ""
	if p.take("-") {
		sign = "-"
	}
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "integer" {
		return "", userVisitStoragePending("UPDATE numeric literal")
	}
	value := sign + p.tokens[p.pos].text
	p.pos++
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || strconv.FormatInt(n, 10) != value {
		// SQL numeric constants are NOT Int64.Parse calls. Do not fabricate CLR
		// Format/Overflow for decimal/scientific/out-of-range SQL literals.
		return "", userVisitStoragePending("UPDATE numeric literal outside original Int64 formatting domain")
	}
	return value, nil
}

func (p *userVisitWriteParser) assignment(column string) (string, []any, error) {
	switch column {
	case "lastlogintime":
		if p.take("getdate") && p.take("(") && p.take(")") {
			return visitSmallClockSQL("CURRENT_TIMESTAMP(6)"), nil, nil
		}
	case "lastloginip":
		if p.pos < len(p.tokens) && p.tokens[p.pos].kind == "string" {
			i, _ := strconv.Atoi(p.tokens[p.pos].text)
			p.pos++
			value, err := legacy.ClassSQLText(p.literals[i], 20)
			if err != nil {
				// Assignment truncation can depend on matching rows. An eager
				// validator must not invent a SQL error before an empty UPDATE.
				return "", nil, userVisitStoragePending("LastLoginIP non-N literal storage")
			}
			return "?", []any{value}, nil
		}
	case "logintimes", "expr":
		if p.ident() == column && p.take("+") {
			value, err := p.number()
			if err != nil {
				return "", nil, err
			}
			// Exact decimal arithmetic followed by the original BIGINT column
			// assignment preserves nullable sums and signed range failure. No
			// Go read/modify/write or transaction replaces the original UPDATE.
			return "CAST(`" + column + "` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))", []any{value}, nil
		}
	}
	return "", nil, userVisitStoragePending("UPDATE assignment")
}

func planUserVisitWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "user" || !p.take("set") {
		return userVisitWritePlan{}, userVisitStoragePending("UpdateSQL statement shape")
	}
	var columns, assignments []string
	var args []any
	for {
		column := p.ident()
		if !p.take("=") {
			return userVisitWritePlan{}, userVisitStoragePending("UPDATE assignment syntax")
		}
		value, values, err := p.assignment(column)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		columns = append(columns, column)
		assignments = append(assignments, "`"+column+"`="+value)
		args = append(args, values...)
		if !p.take(",") {
			break
		}
	}
	shape := strings.Join(columns, ",")
	if shape != "lastloginip,logintimes,lastlogintime" && shape != "lastlogintime,logintimes,expr" || !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return userVisitWritePlan{}, userVisitStoragePending("original Visit user UPDATE shape")
	}
	id, err := p.number()
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("UpdateSQL trailing expression/batch")
	}
	args = append(args, id)
	return userVisitWritePlan{table: "user", query: "UPDATE `user` SET " + strings.Join(assignments, ",") + " WHERE `userid`=CAST(? AS DECIMAL(38,0))", args: args}, nil
}

type WAPUserVisitWriteOverflow struct{ Cause error }

func (e *WAPUserVisitWriteOverflow) Error() string {
	return "original Visit BIGINT assignment overflow"
}
func (e *WAPUserVisitWriteOverflow) Unwrap() error { return e.Cause }
func (*WAPUserVisitWriteOverflow) CLRType() string { return "System.Data.SqlClient.SqlException" }
func (*WAPUserVisitWriteOverflow) SQLNumber() int  { return 8115 }

type WAPUserVisitEmptyCommand struct{}

func (*WAPUserVisitEmptyCommand) Error() string {
	return "original ExecuteNonQuery CommandText is empty"
}
func (*WAPUserVisitEmptyCommand) CLRType() string { return "System.InvalidOperationException" }

var userVisitWriteAutoIncrement = regexp.MustCompile(`AUTO_INCREMENT=[0-9]+`)

func visitWriteDDLIdentityLine(line string) string {
	// SHOW CREATE omits AUTO_INCREMENT for the untouched next-id=1 table.
	if line == ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin" {
		return ") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
	}
	if strings.HasPrefix(line, ") ENGINE=InnoDB ") {
		return userVisitWriteAutoIncrement.ReplaceAllString(line, "AUTO_INCREMENT=0")
	}
	return line
}

// Full witnessed mapped DDL, not five selected columns. Only the legitimate
// changing identity counter and the temporary-table prefix are normalized.
func userVisitWriteDDLProven(ddl string) bool {
	if strings.HasPrefix(ddl, "CREATE TEMPORARY TABLE `user` (") {
		ddl = strings.Replace(ddl, "CREATE TEMPORARY TABLE `user` (", "CREATE TABLE `user` (", 1)
	}
	// MySQL's temporary SHOW CREATE spells out an otherwise redundant charset
	// on these 39 witnessed declarations. Never rewrite defaults or unknown types.
	textColumns := map[string]string{
		"username": "varchar(20)", "nickname": "varchar(16)", "password": "varchar(20)",
		"managerlvl": "varchar(2)", "shenggao": "varchar(20)", "tizhong": "varchar(20)",
		"xingzuo": "varchar(20)", "aihao": "varchar(100)", "fenfuo": "varchar(10)",
		"zhiye": "varchar(30)", "city": "varchar(50)", "mobile": "varchar(15)",
		"email": "varchar(50)", "moneyname": "longtext", "moneyregular": "longtext",
		"LastLoginIP": "varchar(20)", "headimg": "varchar(100)", "remark": "varchar(50)",
		"sitename": "varchar(50)", "siteimg": "varchar(100)", "siteuptip": "longtext",
		"sitedowntip": "longtext", "siteposition": "varchar(10)", "siterowremark": "longtext",
		"SaveUpFilesPath": "varchar(20)", "UpFileType": "longtext", "CharFilter": "longtext",
		"UAFilter": "longtext", "MailServer": "longtext", "MailServerUserName": "varchar(15)",
		"MailServerPassWord": "varchar(10)", "sitemoneyname": "varchar(10)", "SidTimeOut": "varchar(16)",
		"lvlNumer": "longtext", "lvlTimeImg": "longtext", "lvlRegular": "longtext",
		"chuiNiu": "varchar(1)", "version": "longtext", "siteVIP": "varchar(1)",
	}
	lines := strings.Split(ddl, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "  `") {
			continue
		}
		name, declaration, ok := strings.Cut(line[3:], "` ")
		typeName, known := textColumns[name]
		if !ok || !known {
			continue
		}
		prefix := typeName + " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"
		if !strings.HasPrefix(declaration, prefix) {
			continue
		}
		tail := declaration[len(prefix):]
		if tail == "" || tail[0] == ' ' || tail[0] == ',' {
			lines[i] = "  `" + name + "` " + typeName + " COLLATE utf8mb4_bin" + tail
		}
	}
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	ddl = strings.Join(lines, "\n")
	return fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) == "3641D681F4CACF4260888D052CD8A35A94D379458F576AE548F41740DC3AAACA"
}

func guardUserVisitWrite(ctx context.Context, conn *sql.Conn) error {
	return guardWAPVisitWrite(ctx, conn, "user", userVisitWriteDDLProven)
}

func guardWAPVisitWrite(ctx context.Context, conn *sql.Conn, table string, ddlProven func(string) bool) error {
	if table != "user" && table != "fcount" && table != "wap_log" && table != "vcount" && table != "wap_banklog" && table != "chinabank_wap_order" && table != "wap_message" || ddlProven == nil {
		return userVisitStoragePending("UPDATE table profile")
	}
	var mode, zone, clock, client, connection, results, catalog, roles string
	var auto int
	if err := conn.QueryRowContext(ctx, "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,CURRENT_TIMESTAMP(6),@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").Scan(&mode, &zone, &auto, &clock, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	strict := false
	for _, value := range strings.Split(mode, ",") {
		strict = strict || value == "STRICT_ALL_TABLES" || value == "STRICT_TRANS_TABLES"
	}
	// Exclude the upper SMALLDATETIME boundary day where a live clock sampling
	// race could cross its range after validation. No unsupported clock is stored.
	clockValid := clock >= "1900-01-01" && clock < "2079-06-06"
	clockProfile := "SMALLDATETIME"
	if table == "wap_banklog" || table == "chinabank_wap_order" {
		clockValid = clock >= "1753-01-01" && clock < "9999-12-31 23:59:59.998500"
		clockProfile = "DATETIME"
	}
	if !strict || zone != "+08:00" || auto != 1 || !clockValid || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" {
		return userVisitStoragePending("UPDATE strict/autocommit/Shanghai/" + clockProfile + " clock profile")
	}
	return guardWAPWriteTableMetadata(ctx, conn, table, ddlProven, catalog)
}

// Separate mapped table and trigger evidence from Visit's timestamp profile.
// AddTop/AddDown do not evaluate or assign a business clock.
func guardWAPWriteTableMetadata(ctx context.Context, conn *sql.Conn, table string, ddlProven func(string) bool, catalog string) error {
	if table != "user" && table != "fcount" && table != "wap_log" && table != "vcount" && table != "wap_banklog" && table != "wap2_smalltype" && table != "chinabank_wap_order" && table != "class" && table != "wap2_style" && table != "wap_bbs" && table != "wap_bbsre" && table != "wap_message" && table != "wap_sms_reg" && table != "domainname" && table != "favdetail" && table != "favsubject" && table != "wap_albumre" && table != "wap_album" && table != "sys_wap_files" && table != "wap_qiandao" && table != "wap_qiandao_config" && table != "wap_qiandao_total" && table != "wap_link" || ddlProven == nil || catalog == "" {
		return userVisitStoragePending("UPDATE table profile")
	}
	var observedTable, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&observedTable, &ddl); err != nil {
		return err
	}
	if observedTable != table || !ddlProven(ddl) {
		return userVisitStoragePending("UPDATE full witnessed mapped " + table + " DDL")
	}
	rows, err := conn.QueryContext(ctx, "SHOW GRANTS")
	if err != nil {
		return err
	}
	defer rows.Close()
	visible := false
	escapedVisible := false
	quotedCatalog := "`" + strings.ReplaceAll(catalog, "`", "``") + "`"
	escapedCatalog := strings.NewReplacer("\\", "\\\\", "_", "\\_", "%", "\\%").Replace(catalog)
	escapedDatabaseScope := "`" + strings.ReplaceAll(escapedCatalog, "`", "``") + "`.*"
	for rows.Next() {
		var grant string
		if err := rows.Scan(&grant); err != nil {
			return err
		}
		if strings.HasPrefix(grant, "REVOKE ") {
			return userVisitStoragePending("UPDATE effective trigger visibility with partial revokes")
		}
		parts := strings.SplitN(grant, " ON ", 2)
		if len(parts) != 2 || !strings.HasPrefix(parts[0], "GRANT ") {
			continue
		}
		scope := strings.SplitN(parts[1], " TO ", 2)
		if len(scope) != 2 {
			continue
		}
		direct := scope[0] == "*.*" || scope[0] == quotedCatalog+".*" || scope[0] == quotedCatalog+".`"+table+"`"
		escaped := scope[0] == escapedDatabaseScope
		for _, privilege := range strings.Split(strings.TrimPrefix(parts[0], "GRANT "), ",") {
			trigger := strings.TrimSpace(privilege) == "TRIGGER" || strings.TrimSpace(privilege) == "ALL PRIVILEGES"
			visible = visible || direct && trigger
			escapedVisible = escapedVisible || escaped && trigger
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !visible && escapedVisible {
		// Database-level GRANT treats escaped '_'/'%' as literal only while
		// partial_revokes is off. Do not infer trigger visibility in the other
		// mode, where those backslashes can belong to a different database.
		var partialRevokes int
		if err := conn.QueryRowContext(ctx, "SELECT @@global.partial_revokes").Scan(&partialRevokes); err != nil {
			return err
		}
		visible = partialRevokes == 0
	}
	if !visible {
		return userVisitStoragePending("UPDATE no existing permission to prove trigger absence")
	}
	var triggers int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='"+table+"'").Scan(&triggers); err != nil {
		return err
	}
	if triggers != 0 {
		return userVisitStoragePending("UPDATE " + table + " triggers are not original witnessed behavior")
	}
	return nil
}

func (c *WAPBLLConnection) ExecuteWAPUserVisitQuery(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, userVisitStoragePending("saved user DAL command pool")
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
	if !c.userVisitWriteFoundRows {
		return 0, userVisitStoragePending("UPDATE connector CLIENT_FOUND_ROWS proof")
	}
	plan, err := planWAPVisitWrite(source)
	if err != nil {
		return 0, err
	}
	var guard error
	switch plan.table {
	case "fcount", "wap_log", "vcount", "user":
		guard = guardWAPVisitWrite(ctx, conn, plan.table, visitCommandDDLProven(plan))
	case "wap_banklog":
		guard = guardWAPChargeBanklogWrite(ctx, conn)
	default:
		guard = userVisitStoragePending("Visit write table profile")
	}
	if guard != nil {
		return 0, guard
	}
	if plan.insert {
		if err := guardWAPVisitInsertIdentity(ctx, conn); err != nil {
			return 0, err
		}
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		var sqlError *mysql.MySQLError
		if plan.chargeMoney && errors.As(err, &sqlError) && sqlError.Number == 1264 && chargeMoneyOverflowMessage(sqlError.Message) {
			return 0, &WAPChargeMoneyWriteOverflow{Cause: err}
		}
		if plan.table == "vcount" && errors.As(err, &sqlError) {
			if sqlError.Number == 3141 {
				return 0, userVisitStoragePending("vcount atomic key comparison/original CI unique state guard")
			}
			message := strings.ToLower(sqlError.Message)
			if sqlError.Number == 1406 && strings.Contains(message, "for column 'vip'") {
				return 0, &WAPVcountVisitWriteTruncation{Cause: err}
			}
			if sqlError.Number == 1264 {
				for _, column := range []string{"vtoday", "vtotal", "vnowmonth", "vnowyear", "vweek", "vtotal1", "vyestaday", "vpremonth"} {
					if strings.Contains(message, "for column '"+column+"'") {
						return 0, &WAPVcountVisitWriteOverflow{Cause: err}
					}
				}
			}
		}
		if plan.insert && errors.As(err, &sqlError) {
			// SQL Server consumes IDENTITY for these failed INSERTs; MySQL can
			// reject them before allocation. Do not pretend the error is equivalent.
			if sqlError.Number == 1406 || sqlError.Number == 1264 || sqlError.Number == 1048 {
				return 0, userVisitStoragePending("INSERT failure/IDENTITY allocation is not yet adapted")
			}
		}
		if !plan.insert && plan.table == "fcount" && errors.As(err, &sqlError) {
			// The sole JSON expression is a nonconstant, per-row migration guard.
			// InnoDB rolls back the complete UPDATE when an unproved key is met.
			if sqlError.Number == 3141 {
				return 0, userVisitStoragePending("fcount atomic fip comparison outside witnessed stored domain")
			}
			if sqlError.Number == 1406 && strings.Contains(strings.ToLower(sqlError.Message), "for column 'nickname'") {
				return 0, &WAPFcountVisitWriteTruncation{Cause: err}
			}
		}
		if errors.As(err, &sqlError) && sqlError.Number == 1264 && (strings.Contains(strings.ToLower(sqlError.Message), "for column 'logintimes'") || strings.Contains(strings.ToLower(sqlError.Message), "for column 'expr'")) {
			return 0, &WAPUserVisitWriteOverflow{Cause: err}
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, userVisitStoragePending("ExecuteQuery Int32 matched row count")
	}
	return int32(count), nil
}

func (b *WAPUserBLL) UpdateSQL(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, source legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, userVisitStoragePending("DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return auth.UpdateSQLWAPUserDAL(source, auth.WAPUserVisitDatasetSteps(ctx, dal.connection))
	}})
}
