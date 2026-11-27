package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPSigninMainWritePending = errors.New("original signin MainBLL write adapter pending")

func signinMainWritePending(domain string) error {
	return fmt.Errorf("%w: %s", ErrWAPSigninMainWritePending, domain)
}

func planWAPSigninMainWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, signinMainWritePending("original token/literal domain")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	var plan userVisitWritePlan
	switch {
	case p.take("insert"):
		prefix := legacy.TextFromString(auth.WAPSigninDefaultConfigInsertPrefix)
		if len(source) < len(prefix) || !slices.Equal(source[:len(prefix)], prefix) {
			return plan, signinMainWritePending("only original default Config INSERT")
		}
		plan, err = planSigninDefaultInsert(&p)
	case p.take("update"):
		plan, err = planSigninStaleReset(&p)
	case p.take("delete"):
		plan, err = planSigninPageDelete(&p)
	default:
		err = signinMainWritePending("original signin statement")
	}
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, signinMainWritePending("trailing expression/batch")
	}
	return plan, nil
}

func planSigninDefaultInsert(p *userVisitWriteParser) (userVisitWritePlan, error) {
	if !p.take("into") || p.ident() != "wap_qiandao_config" || !p.take("(") {
		return userVisitWritePlan{}, signinMainWritePending("default Config table")
	}
	columns := []string{"coin", "experience", "face", "SigninCap", "SigninFloor", "CoinIncrease", "ExperienceIncrease", "NewSigninTop",
		"StarSigninTop", "FirstSigninCoin", "FirstSigninExperience", "ALLFirstSigninCoin", "ALLFirstSigninExperience", "ALLCoinIncrease", "Greetings", "Sitename", "siteid"}
	for i, column := range columns {
		if i > 0 && !p.take(",") || p.ident() != strings.ToLower(column) {
			return userVisitWritePlan{}, signinMainWritePending("default Config columns/order")
		}
	}
	if !p.take(")") || !p.take("values") || !p.take("(") {
		return userVisitWritePlan{}, signinMainWritePending("default Config values")
	}
	var names, values []string
	var args []any
	for i, column := range columns {
		if i > 0 && !p.take(",") {
			return userVisitWritePlan{}, signinMainWritePending("default Config value separator")
		}
		names = append(names, "`"+column+"`")
		switch column {
		case "face", "CoinIncrease", "ExperienceIncrease", "Greetings", "Sitename":
			if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "string" {
				return userVisitWritePlan{}, signinMainWritePending("default Config non-N literal")
			}
			index, _ := strconv.Atoi(p.tokens[p.pos].text)
			p.pos++
			// Original destination is NVARCHAR, not VARCHAR bytes. Apply the
			// non-N literal code-page roundtrip without an invented byte cap.
			literal, err := legacy.SQLVarCharCP936(p.literals[index])
			if err != nil {
				return userVisitWritePlan{}, err
			}
			values = append(values, "?")
			args = append(args, literal.String())
		default:
			number, err := chargeMoneyInteger(p)
			if err != nil {
				return userVisitWritePlan{}, signinMainWritePending("default Config numeric domain")
			}
			values = append(values, "CAST(? AS DECIMAL(38,0))")
			args = append(args, number)
		}
	}
	if !p.take(")") {
		return userVisitWritePlan{}, signinMainWritePending("default Config closing parenthesis")
	}
	return userVisitWritePlan{table: "wap_qiandao_config", insert: true,
		query: "INSERT INTO `wap_qiandao_config` (" + strings.Join(names, ",") + ") VALUES(" + strings.Join(values, ",") + ")", args: args}, nil
}

func signinWriteSiteAndID(p *userVisitWriteParser, last string) (string, string, error) {
	if !p.take("where") || p.ident() != "siteid" || !p.take("=") {
		return "", "", signinMainWritePending("original site predicate")
	}
	site, err := chargeMoneyInteger(p)
	if err != nil || !p.take("and") || p.ident() != last || !p.take("=") {
		return "", "", signinMainWritePending("original second predicate")
	}
	id, err := chargeMoneyInteger(p)
	if err != nil {
		return "", "", signinMainWritePending("original predicate numeric domain")
	}
	return site, id, nil
}

func planSigninStaleReset(p *userVisitWriteParser) (userVisitWritePlan, error) {
	if p.ident() != "wap_qiandao_total" || !p.take("set") || p.ident() != "total" || !p.take("=") || !p.take("0") ||
		!p.take(",") || p.ident() != "lastsignintime" || !p.take("=") || p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "string" {
		return userVisitWritePlan{}, signinMainWritePending("original stale reset assignments/order")
	}
	index, _ := strconv.Atoi(p.tokens[p.pos].text)
	p.pos++
	date, err := legacy.ParseCLRVisitGeneralDateZhCN(p.literals[index])
	if err != nil || date.Ticks < 552877920000000000 {
		return userVisitWritePlan{}, signinMainWritePending("original general date DATETIME literal domain")
	}
	civil := time.Unix(date.Ticks/10000000-62135596800, 0).UTC().Format("2006-01-02 15:04:05")
	site, user, err := signinWriteSiteAndID(p, "userid")
	if err != nil {
		return userVisitWritePlan{}, err
	}
	return userVisitWritePlan{table: "wap_qiandao_total", query: "UPDATE `wap_qiandao_total` SET `Total`=0,`LastSigninTime`=? WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))", args: []any{civil, site, user}}, nil
}

func planSigninPageDelete(p *userVisitWriteParser) (userVisitWritePlan, error) {
	if !p.take("from") || p.ident() != "wap_qiandao" {
		return userVisitWritePlan{}, signinMainWritePending("original New DELETE table")
	}
	site, id, err := signinWriteSiteAndID(p, "id")
	if err != nil {
		return userVisitWritePlan{}, err
	}
	return userVisitWritePlan{table: "wap_qiandao", query: "DELETE FROM `wap_qiandao` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `ID`=CAST(? AS DECIMAL(38,0))", args: []any{site, id}}, nil
}

var signinWriteIdentityCounter = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)

var signinWriteDDL = map[string]string{
	"wap_qiandao":        "CREATE TABLE `wap_qiandao` (\n  `ID` bigint NOT NULL AUTO_INCREMENT,\n  `userid` bigint DEFAULT NULL,\n  `content` varchar(150) COLLATE utf8mb4_bin DEFAULT NULL,\n  `date` datetime(3) DEFAULT NULL,\n  `siteid` bigint DEFAULT NULL,\n  `hangbiaoshi` int DEFAULT NULL,\n  KEY `kelin_signin_identity_id` (`ID`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC",
	"wap_qiandao_total":  "CREATE TABLE `wap_qiandao_total` (\n  `ID` bigint NOT NULL AUTO_INCREMENT,\n  `userid` bigint DEFAULT NULL,\n  `Total` bigint DEFAULT NULL,\n  `LastSigninTime` datetime(3) DEFAULT NULL,\n  `siteid` bigint DEFAULT NULL,\n  `hangbiaoshi` int DEFAULT NULL,\n  KEY `kelin_signin_identity_id` (`ID`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC",
	"wap_qiandao_config": "CREATE TABLE `wap_qiandao_config` (\n  `ID` bigint NOT NULL AUTO_INCREMENT,\n  `coin` bigint DEFAULT NULL,\n  `experience` bigint DEFAULT NULL,\n  `face` varchar(250) COLLATE utf8mb4_bin DEFAULT NULL,\n  `SigninCap` bigint DEFAULT NULL,\n  `SigninFloor` bigint DEFAULT NULL,\n  `CoinIncrease` varchar(4) COLLATE utf8mb4_bin DEFAULT NULL,\n  `ExperienceIncrease` varchar(4) COLLATE utf8mb4_bin DEFAULT NULL,\n  `NewSigninTop` bigint DEFAULT NULL,\n  `StarSigninTop` bigint DEFAULT NULL,\n  `FirstSigninCoin` bigint DEFAULT NULL,\n  `FirstSigninExperience` bigint DEFAULT NULL,\n  `ALLFirstSigninCoin` bigint DEFAULT NULL,\n  `ALLFirstSigninExperience` bigint DEFAULT NULL,\n  `ALLCoinIncrease` bigint DEFAULT NULL,\n  `Sitename` varchar(250) COLLATE utf8mb4_bin DEFAULT NULL,\n  `Greetings` varchar(250) COLLATE utf8mb4_bin DEFAULT NULL,\n  `siteid` bigint DEFAULT NULL,\n  `DLLKEY` varchar(250) COLLATE utf8mb4_bin DEFAULT NULL,\n  `hangbiaoshi` int DEFAULT NULL,\n  KEY `kelin_signin_identity_id` (`ID`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC",
}

func signinMainDDLProven(table, ddl string) bool {
	expected, ok := signinWriteDDL[table]
	if !ok {
		return false
	}
	ddl = signinWriteIdentityCounter.ReplaceAllString(ddl, "")
	ddl = strings.ReplaceAll(ddl, " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", " COLLATE utf8mb4_bin")
	return ddl == expected
}

func guardWAPSigninMainWrite(ctx context.Context, conn *sql.Conn, table string) error {
	var mode, client, connection, results, catalog, roles string
	var auto int
	if err := conn.QueryRowContext(ctx, "SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").Scan(&mode, &auto, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_ALL_TABLES" || flag == "STRICT_TRANS_TABLES"
	}
	if !strict || auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" {
		return signinMainWritePending("strict/autocommit/charset/role profile")
	}
	return guardWAPWriteTableMetadata(ctx, conn, table, func(ddl string) bool { return signinMainDDLProven(table, ddl) }, catalog)
}

func (c *WAPBLLConnection) ExecuteWAPSigninMainQuery(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, signinMainWritePending("saved MainBLL command pool")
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
		return 0, signinMainWritePending("CLIENT_FOUND_ROWS proof")
	}
	plan, err := planWAPSigninMainWrite(source)
	if err != nil {
		return 0, err
	}
	if err := guardWAPSigninMainWrite(ctx, conn, plan.table); err != nil {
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
			return 0, signinMainWritePending("failed INSERT identity allocation")
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < 0 || count > 2147483647 {
		return 0, signinMainWritePending("ExecuteQuery Int32 count")
	}
	return int32(count), nil
}

func (b *WAPUserBLL) UpdateWAPSigninSQL(ctx context.Context, source legacy.Text) (int64, error) {
	return b.updateBookManagementSQL(ctx, source, (*WAPBLLConnection).ExecuteWAPSigninMainQuery, ErrWAPSigninMainWritePending)
}
