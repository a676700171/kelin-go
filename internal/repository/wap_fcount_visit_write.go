package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

func planWAPVisitWrite(source legacy.Text) (userVisitWritePlan, error) {
	if isWAPChargeMoneyWrite(source) {
		return planWAPChargeMoneyWrite(source)
	}
	if isWAPChargeBanklogWrite(source) {
		return planWAPChargeBanklogWrite(source)
	}
	tokens, _, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}}
	if p.take("insert") {
		return planWAPVisitInsert(source)
	}
	if !p.take("update") {
		return userVisitWritePlan{}, userVisitStoragePending("UpdateSQL statement shape")
	}
	switch p.ident() {
	case "user":
		return planUserVisitWrite(source)
	case "fcount":
		if p.take("set") && p.ident() == "submoneyflag" {
			return planFcountPasswordFlagWrite(source)
		}
		return planFcountVisitWrite(source)
	case "vcount":
		return planVcountVisitWrite(source)
	default:
		return userVisitWritePlan{}, userVisitStoragePending("UpdateSQL statement shape")
	}
}

func (p *userVisitWriteParser) literal() (string, error) {
	return p.literalWithByteLimit(8000)
}

// Only the witnessed password flag NTEXT assignment admits long non-N
// literals. Keep the existing finite domain for other assignments/predicates.
func (p *userVisitWriteParser) literalWithByteLimit(maxBytes int) (string, error) {
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "string" {
		return "", userVisitStoragePending("UPDATE non-N literal")
	}
	i, err := strconv.Atoi(p.tokens[p.pos].text)
	if err != nil || i < 0 || i >= len(p.literals) {
		return "", userVisitStoragePending("UPDATE literal token")
	}
	p.pos++
	// Keep the non-N literal's full CP936 result until its column-specific
	// assignment conversion; do not first replace lone UTF16 surrogates in Go.
	encoded, err := legacy.EncodeSQLVarCharCP936(p.literals[i])
	if err != nil || maxBytes > 0 && len(encoded) > maxBytes {
		return "", userVisitStoragePending("fcount non-N literal VARCHAR(MAX) type/packet domain")
	}
	value, err := legacy.ClassSQLText(p.literals[i], 0)
	if err != nil || len(legacy.TextFromString(value)) > 1073741823 {
		return "", userVisitStoragePending("UPDATE literal CP936/NTEXT domain")
	}
	return value, nil
}

// This is the original online Visit shape. The WHERE predicate must select
// every matching row atomically, not select fids and later update them in Go.
func planFcountVisitWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "fcount" || !p.take("set") {
		return userVisitWritePlan{}, userVisitStoragePending("original Visit fcount UPDATE shape")
	}
	var args []any
	for i, column := range []string{"userid", "nickname", "classid", "classname", "ftime"} {
		if i > 0 && !p.take(",") || p.ident() != column || !p.take("=") {
			return userVisitWritePlan{}, userVisitStoragePending("fcount UPDATE assignment shape/order")
		}
		if column == "ftime" {
			if !p.take("getdate") || !p.take("(") || !p.take(")") {
				return userVisitWritePlan{}, userVisitStoragePending("fcount UPDATE SMALLDATETIME expression")
			}
			continue
		}
		var value string
		if column == "userid" || column == "classid" {
			value, err = p.number()
		} else {
			value, err = p.literal()
		}
		if err != nil {
			return userVisitWritePlan{}, err
		}
		args = append(args, value)
	}
	if !p.take("where") || p.ident() != "fip" || !p.take("=") {
		return userVisitWritePlan{}, userVisitStoragePending("fcount UPDATE fip predicate")
	}
	ip, err := p.literal()
	if err != nil {
		return userVisitWritePlan{}, err
	}
	key, err := userVisitIPKey(legacy.TextFromString(ip))
	if err != nil {
		return userVisitWritePlan{}, err
	}
	for _, column := range []string{"fuserid", "userid"} {
		if !p.take("and") || p.ident() != column || !p.take("=") {
			return userVisitWritePlan{}, userVisitStoragePending("fcount UPDATE numeric predicate order")
		}
		value, err := p.number()
		if err != nil {
			return userVisitWritePlan{}, err
		}
		args = append(args, value)
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("fcount UPDATE trailing expression/batch")
	}
	args = append(args, key)
	query := "UPDATE `fcount` SET `userid`=CAST(? AS DECIMAL(38,0)),`nickname`=?,`classid`=CAST(? AS DECIMAL(38,0)),`classname`=?,`ftime`=" + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") +
		" WHERE CASE WHEN `fuserid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) THEN" +
		" CASE WHEN `fip` IS NULL THEN 0" +
		" WHEN CHAR_LENGTH(`fip`)<=200 AND NOT REGEXP_LIKE(`fip`,'[^-a-zA-Z0-9._@ :]','c')" +
		" THEN CAST(LOWER(RTRIM(`fip`)) AS BINARY)=CAST(? AS BINARY)" +
		" ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_FCOUNT_COMPARISON_PENDING:',`fip`),'$') AS SIGNED) END ELSE 0 END"
	return userVisitWritePlan{table: "fcount", query: query, args: args}, nil
}

type WAPFcountVisitWriteTruncation struct{ Cause error }

func (e *WAPFcountVisitWriteTruncation) Error() string {
	return "original Visit NVARCHAR(50) assignment truncation"
}
func (e *WAPFcountVisitWriteTruncation) Unwrap() error { return e.Cause }
func (*WAPFcountVisitWriteTruncation) CLRType() string { return "System.Data.SqlClient.SqlException" }
func (*WAPFcountVisitWriteTruncation) SQLNumber() int  { return 8152 }

func fcountVisitWriteDDLProven(ddl string) bool {
	if strings.HasPrefix(ddl, "CREATE TEMPORARY TABLE `fcount` (") {
		ddl = strings.Replace(ddl, "CREATE TEMPORARY TABLE `fcount` (", "CREATE TABLE `fcount` (", 1)
	}
	textColumns := map[string]string{
		"fyear": "varchar(50)", "fmonth": "varchar(50)", "fweek": "varchar(50)",
		"fday": "varchar(50)", "fhour": "varchar(50)", "fip": "varchar(200)",
		"fwindows": "varchar(50)", "fsystem": "varchar(50)", "furl": "varchar(250)",
		"fweeknum": "varchar(50)", "fuser": "varchar(50)", "nickname": "varchar(50)",
		"classname": "longtext", "SubMoneyFlag": "longtext",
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
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "A0CE024B207E6F6ADA1EDC0A7F72FD5FC01CAE3D5504A5C5C079169D6F93B502"
}

func guardFcountVisitWrite(ctx context.Context, conn *sql.Conn) error {
	return guardWAPVisitWrite(ctx, conn, "fcount", fcountVisitWriteDDLProven)
}
