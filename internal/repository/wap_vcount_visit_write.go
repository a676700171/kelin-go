package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

func vcountVisitSmallLiteral(column, value string) (string, error) {
	var civil time.Time
	var err error
	if column == "vdate" {
		civil, err = time.Parse("2006-01-02 15:04:05", value)
		if err != nil || civil.Format("2006-01-02 15:04:05") != value || civil.Hour() != 0 || civil.Minute() != 0 || civil.Second() != 0 {
			return "", userVisitStoragePending("vcount original midnight literal")
		}
	} else {
		civil, err = time.Parse("2006/1/2 15:04:05", value)
		if err != nil || fmt.Sprintf("%d/%d/%d %d:%02d:%02d", civil.Year(), civil.Month(), civil.Day(), civil.Hour(), civil.Minute(), civil.Second()) != value {
			return "", userVisitStoragePending("vcount original zh-CN boxed DateTime literal")
		}
	}
	// SQL SMALLDATETIME is a civil value. Do not send a literal through local
	// timezone/DST normalization; original boxed DateTime omits fractional seconds.
	minute := civil.Truncate(time.Minute)
	if civil.Second() >= 30 {
		minute = minute.Add(time.Minute)
	}
	stored := minute.Format("2006-01-02 15:04:05")
	if _, err := counterSmallDate(stored); err != nil {
		return "", userVisitStoragePending("vcount SMALLDATETIME literal range")
	}
	return stored, nil
}

func (p *userVisitWriteParser) vcountAssignment(column string) (string, []any, error) {
	if column == "vdate" || column == "vstarttime" {
		value, err := p.literal()
		if err != nil {
			return "", nil, err
		}
		value, err = vcountVisitSmallLiteral(column, value)
		return "?", []any{value}, err
	}
	if column == "vip" {
		// Match-dependent truncation must remain a native assignment: the
		// original oversized vip with no matching row returns zero, not 8152.
		value, err := p.literal()
		return "?", []any{value}, err
	}
	if column == "vmonth" || column == "vyear" || column == "vweeknum" {
		value, err := p.literal()
		if err != nil {
			return "", nil, err
		}
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || n <= 0 || strconv.FormatInt(n, 10) != value {
			return "", nil, userVisitStoragePending("vcount original positive Int32 text literal")
		}
		return "?", []any{value}, nil
	}
	switch column {
	case "vtoday", "vtotal", "vnowmonth", "vnowyear", "vweek", "vtotal1":
		if p.pos < len(p.tokens) && (p.tokens[p.pos].kind == "identifier" || p.tokens[p.pos].kind == "quoted") {
			if p.ident() != column || !p.take("+") {
				return "", nil, userVisitStoragePending("vcount original increment expression")
			}
			one, err := p.number()
			if err != nil || one != "1" {
				return "", nil, userVisitStoragePending("vcount original increment by one")
			}
			return "CAST(`v`.`" + column + "` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0))", []any{one}, nil
		}
		if column == "vtotal" || column == "vtotal1" {
			return "", nil, userVisitStoragePending("vcount total requires original increment")
		}
		one, err := p.number()
		if err != nil || one != "1" {
			return "", nil, userVisitStoragePending("vcount original reset to one")
		}
		return "CAST(? AS DECIMAL(38,0))", []any{one}, nil
	case "vyestaday", "vpremonth":
		value, err := p.number()
		return "CAST(? AS DECIMAL(38,0))", []any{value}, err
	default:
		return "", nil, userVisitStoragePending("vcount original assignment column")
	}
}

func vcountVisitStoredKeySQL(ref string) string {
	pattern := "[^-a-zA-Z0-9._@ ?'\uff10-\uff19\uff21-\uff3a\uff41-\uff5a]"
	pattern = strings.ReplaceAll(pattern, "'", "''")
	return "CASE WHEN " + ref + " IS NULL THEN NULL" +
		" WHEN CHAR_LENGTH(" + ref + ")<=50 AND NOT REGEXP_LIKE(" + ref + ",'" + pattern + "','c')" +
		" THEN CAST(LOWER(RTRIM(" + wapVuserNarrowSQL(ref) + ")) AS BINARY)" +
		" ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_VCOUNT_KEY_PENDING:'," + ref + "),'$') AS BINARY) END"
}

func planVcountVisitWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "vcount" || !p.take("set") {
		return userVisitWritePlan{}, userVisitStoragePending("original Visit vcount UPDATE shape")
	}
	var columns, assignments []string
	resets := make(map[string]bool)
	var args []any
	for {
		column := p.ident()
		if !p.take("=") {
			return userVisitWritePlan{}, userVisitStoragePending("vcount assignment syntax")
		}
		value, values, err := p.vcountAssignment(column)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		columns = append(columns, column)
		resets[column] = value == "CAST(? AS DECIMAL(38,0))"
		assignments = append(assignments, "`v`.`"+column+"`="+value)
		args = append(args, values...)
		if !p.take(",") {
			break
		}
	}
	if !visitCounterShape.MatchString(strings.Join(columns, ",")) || !p.take("where") || p.ident() != "vuser" || !p.take("=") {
		return userVisitWritePlan{}, userVisitStoragePending("vcount original assignment shape/order/predicate")
	}
	// Original rollover branches reset a counter AND save its corresponding
	// period/history fields. Matching only column order admits hybrid branches.
	for _, branch := range [][2]string{{"vtoday", "vyestaday"}, {"vnowmonth", "vpremonth"}, {"vnowyear", "vyear"}, {"vweek", "vweeknum"}} {
		_, rollover := resets[branch[1]]
		if resets[branch[0]] != rollover {
			return userVisitWritePlan{}, userVisitStoragePending("vcount original rollover expression/column association")
		}
	}
	owner, err := p.literal()
	if err != nil {
		return userVisitWritePlan{}, err
	}
	key, err := wapVuserComparisonKey(owner)
	if err != nil {
		return userVisitWritePlan{}, userVisitStoragePending("vcount literal comparison outside witnessed key domain")
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("vcount trailing expression/batch")
	}
	args = append(args, key)
	// Window functions force materialization inside this single UPDATE. Check
	// all equivalent key groups (including NULL) before any write; MySQL's bin
	// UNIQUE index alone does not enforce the original CI UNIQUE legal states.
	// Recheck the current target key, not merely a previously derived vid.
	query := "UPDATE `vcount` AS `v` JOIN (SELECT `vid`,MAX(`__key_count`) OVER() AS `__max_key_count`" +
		" FROM (SELECT `vid`,COUNT(*) OVER(PARTITION BY " + vcountVisitStoredKeySQL("`vuser`") + ") AS `__key_count` FROM `vcount`) AS `keys`) AS `guard` ON `guard`.`vid`=`v`.`vid`" +
		" SET " + strings.Join(assignments, ",") +
		" WHERE CASE WHEN `guard`.`__max_key_count`>1 THEN CAST(JSON_EXTRACT(CONCAT('KELIN_VCOUNT_UNIQUE_PENDING:',`v`.`vid`),'$') AS SIGNED)" +
		" ELSE " + vcountVisitStoredKeySQL("`v`.`vuser`") + "=CAST(? AS BINARY) END"
	return userVisitWritePlan{table: "vcount", query: query, args: args}, nil
}

type WAPVcountVisitWriteOverflow struct{ Cause error }

func (e *WAPVcountVisitWriteOverflow) Error() string {
	return "original Visit vcount BIGINT assignment overflow"
}
func (e *WAPVcountVisitWriteOverflow) Unwrap() error { return e.Cause }
func (*WAPVcountVisitWriteOverflow) CLRType() string { return "System.Data.SqlClient.SqlException" }
func (*WAPVcountVisitWriteOverflow) SQLNumber() int  { return 8115 }

type WAPVcountVisitWriteTruncation struct{ Cause error }

func (e *WAPVcountVisitWriteTruncation) Error() string {
	return "original Visit vcount NVARCHAR(100) assignment truncation"
}
func (e *WAPVcountVisitWriteTruncation) Unwrap() error { return e.Cause }
func (*WAPVcountVisitWriteTruncation) CLRType() string { return "System.Data.SqlClient.SqlException" }
func (*WAPVcountVisitWriteTruncation) SQLNumber() int  { return 8152 }

func guardVcountVisitWrite(ctx context.Context, conn *sql.Conn) error {
	return guardWAPVisitWrite(ctx, conn, "vcount", vcountVisitWriteDDLProven)
}

func vcountVisitWriteDDLProven(ddl string) bool {
	if strings.HasPrefix(ddl, "CREATE TEMPORARY TABLE `vcount` (") {
		ddl = strings.Replace(ddl, "CREATE TEMPORARY TABLE `vcount` (", "CREATE TABLE `vcount` (", 1)
	}
	textColumns := map[string]string{
		"vip": "varchar(100)", "vmonth": "varchar(10)", "vyear": "varchar(10)",
		"vweeknum": "varchar(50)", "vuser": "varchar(50)", "vpass": "varchar(50)",
		"vemail": "varchar(50)", "vtitle": "varchar(50)", "vurl": "varchar(50)",
		"vcontent": "varchar(50)", "vbanzhu": "varchar(50)",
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
		if strings.HasPrefix(declaration, prefix) {
			tail := declaration[len(prefix):]
			if tail == "" || tail[0] == ' ' || tail[0] == ',' {
				lines[i] = "  `" + name + "` " + typeName + " COLLATE utf8mb4_bin" + tail
			}
		}
	}
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "04C961E9E99612E9AFD9135C8765E312D9ADAB38E9C5F99D8D77DDE66795A6BF"
}
