package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/legacy"
)

var wapBookViewPurchaseOrderPrefix = regexp.MustCompile(`(?i)^[ \t\r\n\x00]*insert[ \t\r\n\x00]+into[ \t\r\n\x00]+(?:chinabank_wap_order|\[chinabank_wap_order\])[ \t\r\n\x00]*\(`)

func isWAPBookViewPurchaseOrderWrite(source legacy.Text) bool {
	return wapBookViewPurchaseOrderPrefix.MatchString(source.String())
}

// The buyer's hidden negative price produces amount=--1. SQL Server comments
// out the remaining VALUES, rather than turning it into a bound positive value.
func wapBookViewPurchaseOrderUncomment(source legacy.Text) legacy.Text {
	clean := make(legacy.Text, 0, len(source))
	quoted := false
	for i := 0; i < len(source); i++ {
		if source[i] == '\'' {
			clean = append(clean, source[i])
			if quoted && i+1 < len(source) && source[i+1] == '\'' {
				clean = append(clean, source[i+1])
				i++
			} else {
				quoted = !quoted
			}
			continue
		}
		if !quoted && source[i] == '-' && i+1 < len(source) && source[i+1] == '-' {
			i += 2
			for i < len(source) && source[i] != '\r' && source[i] != '\n' {
				i++
			}
			if i == len(source) {
				break
			}
		}
		clean = append(clean, source[i])
	}
	return clean
}

func wapBookViewPurchaseOrderSite(p *userVisitWriteParser) (string, error) {
	value, err := p.literalWithByteLimit(8000)
	if err != nil {
		return "", err
	}
	value = strings.Trim(value, " ")
	if _, err := strconv.ParseInt(value, 10, 64); err != nil {
		return "", userVisitStoragePending("purchase order quoted siteid conversion/failed IDENTITY")
	}
	return value, nil
}

func wapBookViewPurchaseOrderAmount(p *userVisitWriteParser) (string, error) {
	amount, err := chargeMoneyInteger(p)
	if err != nil {
		return "", err
	}
	value, _ := strconv.ParseInt(amount, 10, 64)
	if value < -922337203685477 || value > 922337203685477 {
		return "", userVisitStoragePending("purchase order SQL MONEY overflow/failed IDENTITY")
	}
	return amount, nil
}

func wapBookViewPurchaseOrderLiteral(p *userVisitWriteParser, column string) (string, error) {
	value, err := p.literalWithByteLimit(8000)
	if err != nil {
		return "", err
	}
	units := legacy.TextFromString(value)
	if len(units) > 50 {
		for _, unit := range units[50:] {
			if unit != ' ' {
				return "", userVisitStoragePending("purchase order " + column + " truncation/failed IDENTITY")
			}
		}
		value = units[:50].String()
	}
	return value, nil
}

func planWAPBookViewPurchaseOrderWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := chargeBanklogSQLTokens(wapBookViewPurchaseOrderUncomment(source))
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("insert") || !p.take("into") || p.ident() != "chinabank_wap_order" || !p.take("(") {
		return userVisitWritePlan{}, userVisitStoragePending("purchase order original INSERT shape")
	}
	columns := []string{"siteid", "userid", "orderid", "amount", "cardno", "cardpwd", "frpid", "code", "codeinfo", "banktype"}
	for i, column := range columns {
		if i > 0 && !p.take(",") || p.ident() != column {
			return userVisitWritePlan{}, userVisitStoragePending("purchase order original ten-column order")
		}
	}
	if !p.take(")") || !p.take("values") || !p.take("(") {
		return userVisitWritePlan{}, userVisitStoragePending("purchase order original VALUES shape")
	}
	args := make([]any, 0, len(columns))
	for i, column := range columns {
		if i > 0 && !p.take(",") {
			return userVisitWritePlan{}, userVisitStoragePending("purchase order original value order")
		}
		var value string
		switch column {
		case "siteid":
			value, err = wapBookViewPurchaseOrderSite(&p)
		case "userid":
			value, err = chargeMoneyInteger(&p)
		case "amount":
			value, err = wapBookViewPurchaseOrderAmount(&p)
		case "banktype":
			value, err = chargeMoneyInteger(&p)
			if err == nil {
				if _, e := strconv.ParseInt(value, 10, 32); e != nil {
					err = userVisitStoragePending("purchase order INT bankType overflow/failed IDENTITY")
				}
			}
		default:
			value, err = wapBookViewPurchaseOrderLiteral(&p, column)
		}
		if err != nil {
			return userVisitWritePlan{}, err
		}
		args = append(args, value)
	}
	if !p.take(")") || p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("purchase order trailing expression/batch")
	}
	query := "INSERT INTO `chinabank_wap_order` (`siteid`,`userid`,`orderID`,`Amount`,`cardNO`,`cardPwd`,`FrpID`,`Code`,`CodeInfo`,`bankType`,`addtime`) VALUES(CAST(? AS DECIMAL(38,0)),CAST(? AS DECIMAL(38,0)),?,CAST(? AS DECIMAL(19,4)),?,?,?,?,?,CAST(? AS DECIMAL(38,0))," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ")"
	return userVisitWritePlan{table: "chinabank_wap_order", insert: true, query: query, args: args}, nil
}

const wapBookViewPurchaseOrderMappedDDL = "CREATE TABLE `chinabank_wap_order` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `userid` bigint NOT NULL,\n" +
	"  `orderID` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `Amount` decimal(19,4) NOT NULL,\n" +
	"  `cardNO` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `cardPwd` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `FrpID` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `Code` varchar(50) COLLATE utf8mb4_bin NOT NULL DEFAULT '0',\n" +
	"  `CodeInfo` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `addtime` datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),\n" +
	"  `bankType` int NOT NULL DEFAULT '0',\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=0 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

func wapBookViewPurchaseOrderWriteDDLProven(ddl string) bool {
	ddl = strings.Replace(ddl, "CREATE TEMPORARY TABLE `chinabank_wap_order` (", "CREATE TABLE `chinabank_wap_order` (", 1)
	ddl = strings.ReplaceAll(ddl, "varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", "varchar(50) COLLATE utf8mb4_bin")
	lines := strings.Split(ddl, "\n")
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return strings.Join(lines, "\n") == wapBookViewPurchaseOrderMappedDDL
}

func guardWAPBookViewPurchaseOrderWrite(ctx context.Context, conn *sql.Conn) error {
	err := guardWAPVisitWrite(ctx, conn, "chinabank_wap_order", wapBookViewPurchaseOrderWriteDDLProven)
	var native *mysql.MySQLError
	if errors.As(err, &native) && native.Number == 1146 {
		return fmt.Errorf("%w: mapped purchase order unavailable: %w", userVisitStoragePending("purchase original full order table mapping"), err)
	}
	return err
}
