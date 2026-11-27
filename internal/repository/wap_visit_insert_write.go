package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"strings"

	"kelin-go/internal/legacy"
)

// Only successful witnessed INSERT domains are admitted. SQL Server consumes
// IDENTITY on data errors, unlike the observed native MySQL allocator. Rejecting
// those domains as pending is not an emulation of their original SQL exception.
func planWAPVisitInsert(source legacy.Text) (userVisitWritePlan, error) {
	return planWAPVisitInsertType(source, "1")
}

// Management logs share the original columns and literal conversions, not
// Visit's oper_type. Callers keep separate statement scopes.
func planWAPVisitInsertType(source legacy.Text, operType string) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("insert") || !p.take("into") {
		return userVisitWritePlan{}, userVisitStoragePending("original Visit INSERT shape")
	}
	table := p.ident()
	if operType != "1" && (operType != "0" || table != "wap_log") {
		return userVisitWritePlan{}, userVisitStoragePending("management log statement scope")
	}
	var columns []string
	switch table {
	case "fcount":
		columns = strings.Split("fuser,fyear,fmonth,fday,fweek,fweeknum,fhour,fsystem,fwindows,furl,fip,userid,nickname,classname,fuserid,classid", ",")
	case "wap_log":
		columns = strings.Split("siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip", ",")
	default:
		return userVisitWritePlan{}, userVisitStoragePending("Visit INSERT table")
	}
	if !p.take("(") {
		return userVisitWritePlan{}, userVisitStoragePending("Visit INSERT columns")
	}
	for i, column := range columns {
		if i > 0 && !p.take(",") || p.ident() != column {
			return userVisitWritePlan{}, userVisitStoragePending("Visit INSERT column shape/order")
		}
	}
	if !p.take(")") || !p.take("values") || !p.take("(") {
		return userVisitWritePlan{}, userVisitStoragePending("Visit INSERT values")
	}
	var names, values []string
	var args []any
	for i, column := range columns {
		if i > 0 && !p.take(",") {
			return userVisitWritePlan{}, userVisitStoragePending("Visit INSERT value order")
		}
		names = append(names, "`"+column+"`")
		if limit, text := visitStringColumns[table+"."+column]; text {
			value, err := p.literal()
			if err != nil {
				return userVisitWritePlan{}, err
			}
			units := legacy.TextFromString(value)
			if limit > 0 && len(units) > limit {
				for _, unit := range units[limit:] {
					if unit != ' ' {
						return userVisitWritePlan{}, userVisitStoragePending("INSERT " + column + " truncation/IDENTITY allocation")
					}
				}
				value = units[:limit].String()
			}
			values = append(values, "?")
			args = append(args, value)
			continue
		}
		if p.take("null") {
			if table != "fcount" {
				return userVisitWritePlan{}, userVisitStoragePending("INSERT NOT NULL/IDENTITY allocation")
			}
			values = append(values, "NULL")
			continue
		}
		value, err := p.number()
		if err != nil {
			return userVisitWritePlan{}, err
		}
		if column == "oper_type" && value != operType {
			if operType == "1" {
				return userVisitWritePlan{}, userVisitStoragePending("original Visit INSERT oper_type=1")
			}
			return userVisitWritePlan{}, userVisitStoragePending("original management INSERT oper_type=0")
		}
		values = append(values, "CAST(? AS DECIMAL(38,0))")
		args = append(args, value)
	}
	if !p.take(")") || p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("Visit INSERT trailing expression/batch")
	}
	if table == "fcount" {
		names = append(names, "`ftime`")
		values = append(values, visitSmallClockSQL("CURRENT_TIMESTAMP(6)"))
	} else {
		names = append(names, "`oper_time`")
		values = append(values, visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)"))
	}
	return userVisitWritePlan{table: table, insert: true, query: "INSERT INTO `" + table + "` (" + strings.Join(names, ",") + ") VALUES(" + strings.Join(values, ",") + ")", args: args}, nil
}

func guardWAPVisitInsertIdentity(ctx context.Context, conn *sql.Conn) error {
	var increment, offset int64
	if err := conn.QueryRowContext(ctx, "SELECT @@session.auto_increment_increment,@@session.auto_increment_offset").Scan(&increment, &offset); err != nil {
		return err
	}
	if increment != 1 || offset != 1 {
		return userVisitStoragePending("INSERT original IDENTITY(1,1) session profile")
	}
	return nil
}

func guardWAPLogVisitWrite(ctx context.Context, conn *sql.Conn) error {
	return guardWAPVisitWrite(ctx, conn, "wap_log", wapLogVisitWriteDDLProven)
}

func wapLogVisitWriteDDLProven(ddl string) bool {
	if strings.HasPrefix(ddl, "CREATE TEMPORARY TABLE `wap_log` (") {
		ddl = strings.Replace(ddl, "CREATE TEMPORARY TABLE `wap_log` (", "CREATE TABLE `wap_log` (", 1)
	}
	textColumns := map[string]string{"oper_nickname": "varchar(50)", "log_info": "longtext", "oper_ip": "varchar(50)"}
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
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "4B10CAF2C10E5531A6BD2A9899C6CA66E1931562F714781C7220BCA32C62317E"
}
