package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/legacy"
)

var wapChargeBanklogPrefix = regexp.MustCompile(`(?i)^[ \t\r\n\x00]*insert[ \t\r\n\x00]+into[ \t\r\n\x00]+(?:wap_banklog|\[wap_banklog\])[ \t\r\n\x00]*\(`)

func isWAPChargeBanklogWrite(source legacy.Text) bool {
	return wapChargeBanklogPrefix.MatchString(source.String())
}

// NUL outside a string is a SQL Server token separator. Literal UTF16,
// including doubled quotes and NUL, must reach the non-N CP936 conversion.
func chargeBanklogSQLTokens(source legacy.Text) ([]visitToken, []legacy.Text, error) {
	clean := make(legacy.Text, 0, len(source))
	quoted := false
	for i := 0; i < len(source); i++ {
		unit := source[i]
		if unit == '\'' {
			clean = append(clean, unit)
			if quoted && i+1 < len(source) && source[i+1] == '\'' {
				clean = append(clean, source[i+1])
				i++
			} else {
				quoted = !quoted
			}
			continue
		}
		if !quoted && unit == 0 {
			unit = ' '
		}
		clean = append(clean, unit)
	}
	return userVisitWriteTokens(clean)
}

func chargeBanklogLiteral(p *userVisitWriteParser, column string, limit int) (string, error) {
	value, err := p.literalWithByteLimit(8000)
	if err != nil {
		return "", err
	}
	units := legacy.TextFromString(value)
	if len(units) > limit {
		for _, unit := range units[limit:] {
			if unit != ' ' {
				return "", userVisitStoragePending("banklog " + column + " truncation/IDENTITY allocation")
			}
		}
		value = units[:limit].String()
	}
	return value, nil
}

func planWAPChargeBanklogWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := chargeBanklogSQLTokens(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("insert") || !p.take("into") || p.ident() != "wap_banklog" || !p.take("(") {
		return userVisitWritePlan{}, userVisitStoragePending("original charge banklog INSERT shape")
	}
	for i, column := range []string{"siteid", "userid", "remark", "money"} {
		if i > 0 && !p.take(",") || p.ident() != column {
			return userVisitWritePlan{}, userVisitStoragePending("charge banklog original column order")
		}
	}
	if !p.take(")") || !p.take("values") || !p.take("(") {
		return userVisitWritePlan{}, userVisitStoragePending("charge banklog original VALUES shape")
	}
	site, err := chargeMoneyInteger(&p)
	if err != nil || !p.take(",") {
		return userVisitWritePlan{}, userVisitStoragePending("banklog siteid literal/NOT NULL/IDENTITY domain")
	}
	user, err := chargeMoneyInteger(&p)
	if err != nil || !p.take(",") {
		return userVisitWritePlan{}, userVisitStoragePending("banklog userid literal/NOT NULL/IDENTITY domain")
	}
	remark, err := chargeBanklogLiteral(&p, "remark", 500)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if !p.take(",") {
		return userVisitWritePlan{}, userVisitStoragePending("banklog money literal order")
	}
	money, err := chargeBanklogLiteral(&p, "money", 50)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if !p.take(")") || p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("banklog trailing expression/batch")
	}
	query := "INSERT INTO `wap_banklog` (`siteid`,`userid`,`remark`,`money`,`addtime`) VALUES(CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0)),?,?," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ")"
	return userVisitWritePlan{table: "wap_banklog", insert: true, query: query, args: []any{site, user, remark, money}}, nil
}

const wapChargeBanklogMappedDDL = "CREATE TABLE `wap_banklog` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `userid` bigint NOT NULL,\n" +
	"  `remark` varchar(500) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `money` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `addtime` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

func wapChargeBanklogWriteDDLProven(ddl string) bool {
	ddl = strings.Replace(ddl, "CREATE TEMPORARY TABLE `wap_banklog` (", "CREATE TABLE `wap_banklog` (", 1)
	for _, declaration := range []string{"varchar(500)", "varchar(50)"} {
		ddl = strings.ReplaceAll(ddl, declaration+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", declaration+" COLLATE utf8mb4_bin")
	}
	lines := strings.Split(ddl, "\n")
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return strings.Join(lines, "\n") == wapChargeBanklogMappedDDL
}

func guardWAPChargeBanklogWrite(ctx context.Context, conn *sql.Conn) error {
	err := guardWAPVisitWrite(ctx, conn, "wap_banklog", wapChargeBanklogWriteDDLProven)
	var native *mysql.MySQLError
	if errors.As(err, &native) && native.Number == 1146 {
		return fmt.Errorf("%w: mapped banklog table unavailable: %w", userVisitStoragePending("banklog full original table mapping"), err)
	}
	return err
}
