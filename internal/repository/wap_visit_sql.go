package repository

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrVisitSQLPending = errors.New("original visit SQL expression adapter pending")

type visitToken struct{ kind, text string }
type visitSQLParser struct {
	tokens []visitToken
	pos    int
}

// This parser handles the six replayed VisiteCount SQL shapes only. Unsupported
// literals/expressions fail explicitly; they are never treated as parameter data.
func parseVisitSQL(source string) (string, []any, error) {
	tokens, err := visitSQLTokens(source)
	if err != nil {
		return "", nil, err
	}
	p := visitSQLParser{tokens: tokens}
	var query string
	var args []any
	switch {
	case p.take("insert"):
		if !p.take("into") {
			return "", nil, ErrVisitSQLPending
		}
		table := p.ident()
		if table != "fcount" && table != "wap_log" || !p.take("(") {
			return "", nil, ErrVisitSQLPending
		}
		var columns []string
		for {
			column := p.ident()
			if !visitColumnAllowed(table, column, true) {
				return "", nil, ErrVisitSQLPending
			}
			columns = append(columns, "`"+column+"`")
			if !p.take(",") {
				break
			}
		}
		if !p.take(")") || !p.take("values") || !p.take("(") {
			return "", nil, ErrVisitSQLPending
		}
		var values []string
		for i, column := range columns {
			value, arg, err := p.value(table, strings.Trim(column, "`"), false)
			if err != nil {
				return "", nil, err
			}
			values, args = append(values, value), append(args, arg...)
			if i < len(columns)-1 && !p.take(",") {
				return "", nil, ErrVisitSQLPending
			}
		}
		if !p.take(")") {
			return "", nil, ErrVisitSQLPending
		}
		if !visitStatementShape(table, "insert", columns, nil) {
			return "", nil, ErrVisitSQLPending
		}
		// Original defaults are SQL Server datetime/smalldatetime, not MySQL
		// DATETIME rounding. Keep the same column and explicit default value.
		if table == "fcount" {
			columns, values = append(columns, "`ftime`"), append(values, visitSmallClockSQL("CURRENT_TIMESTAMP(6)"))
		} else {
			columns, values = append(columns, "`oper_time`"), append(values, visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)"))
		}
		query = "INSERT INTO `" + table + "` (" + strings.Join(columns, ",") + ") VALUES (" + strings.Join(values, ",") + ")"
	case p.take("update"):
		table := p.ident()
		if table != "fcount" && table != "user" && table != "vcount" || !p.take("set") {
			return "", nil, ErrVisitSQLPending
		}
		var assignments []string
		var assignmentColumns []string
		for {
			column := p.ident()
			if !visitColumnAllowed(table, column, false) || !p.take("=") {
				return "", nil, ErrVisitSQLPending
			}
			value, arg, err := p.value(table, column, false)
			if err != nil {
				return "", nil, err
			}
			assignments, args = append(assignments, "`"+column+"`="+value), append(args, arg...)
			assignmentColumns = append(assignmentColumns, column)
			if !p.take(",") {
				break
			}
		}
		if !p.take("where") {
			return "", nil, ErrVisitSQLPending
		}
		var predicates []string
		var predicateColumns []string
		for {
			column := p.ident()
			if !visitPredicateAllowed(table, column) || !p.take("=") {
				return "", nil, ErrVisitSQLPending
			}
			value, arg, err := p.value(table, column, true)
			if err != nil {
				return "", nil, err
			}
			predicates, args = append(predicates, "`"+column+"`="+value), append(args, arg...)
			predicateColumns = append(predicateColumns, column)
			if !p.take("and") {
				break
			}
		}
		if !visitStatementShape(table, "update", assignmentColumns, predicateColumns) {
			return "", nil, ErrVisitSQLPending
		}
		query = "UPDATE `" + table + "` SET " + strings.Join(assignments, ",") + " WHERE " + strings.Join(predicates, " AND ")
	default:
		return "", nil, ErrVisitSQLPending
	}
	if p.pos != len(tokens) {
		return "", nil, ErrVisitSQLPending
	}
	return query, args, nil
}

func (p *visitSQLParser) take(text string) bool {
	if p.pos < len(p.tokens) && p.tokens[p.pos].kind != "string" && strings.EqualFold(p.tokens[p.pos].text, text) {
		p.pos++
		return true
	}
	return false
}

func (p *visitSQLParser) ident() string {
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "identifier" {
		return ""
	}
	result := strings.ToLower(p.tokens[p.pos].text)
	p.pos++
	return result
}

func (p *visitSQLParser) integer() (int64, error) {
	sign := ""
	if p.take("+") {
		sign = "+"
	} else if p.take("-") {
		sign = "-"
	}
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "integer" {
		return 0, ErrVisitSQLPending
	}
	n, err := legacy.ParseInt64(sign + p.tokens[p.pos].text)
	p.pos++
	return n, err
}

func (p *visitSQLParser) value(table, column string, predicate bool) (string, []any, error) {
	if p.pos >= len(p.tokens) {
		return "", nil, ErrVisitSQLPending
	}
	token := p.tokens[p.pos]
	if token.kind == "string" {
		if predicate && !(table == "fcount" && column == "fip" || table == "vcount" && column == "vuser") {
			return "", nil, ErrVisitSQLPending
		}
		p.pos++
		value, err := legacy.ClassSQLText(legacy.TextFromString(token.text), 0)
		if err != nil {
			return "", nil, err
		}
		if !predicate {
			if visitDateColumn(table, column) {
				var parsed time.Time
				for _, layout := range []string{"2006-01-02 15:04:05", "2006/1/2 15:04:05"} {
					parsed, err = time.ParseInLocation(layout, value, legacy.Shanghai())
					if err == nil {
						break
					}
				}
				if err != nil {
					return "", nil, ErrVisitSQLPending
				}
				parsed, err = legacy.ClassCreatedTime(parsed)
				if err != nil {
					return "", nil, err
				}
				value = parsed.Format("2006-01-02 15:04:05")
			} else if limit, ok := visitStringColumns[table+"."+column]; ok {
				value, err = legacy.ClassSQLText(legacy.TextFromString(token.text), limit)
				if err != nil {
					return "", nil, err
				}
			} else {
				return "", nil, ErrVisitSQLPending
			}
		}
		return "?", []any{value}, nil
	}
	if token.kind == "identifier" {
		if !predicate && p.take("getdate") && p.take("(") && p.take(")") && visitDateColumn(table, column) {
			return visitSmallClockSQL("CURRENT_TIMESTAMP(6)"), nil, nil
		}
		if !predicate && p.ident() == column && p.take("+") && visitNumericColumn(table, column) {
			n, err := p.integer()
			return "`" + column + "`+?", []any{n}, err
		}
		return "", nil, ErrVisitSQLPending
	}
	if !visitNumericColumn(table, column) {
		return "", nil, ErrVisitSQLPending
	}
	n, err := p.integer()
	return "?", []any{n}, err
}

var visitCounterShape = regexp.MustCompile(`^(vtoday,vtotal|vtoday,vyestaday,vtotal,vdate),(vnowmonth|vpremonth,vnowmonth,vmonth),vnowyear(,vyear)?,vweek(,vweeknum)?(,vstarttime)?(,vip,vtotal1)?$`)

func visitStatementShape(table, kind string, columns, predicates []string) bool {
	list := strings.ReplaceAll(strings.Join(columns, ","), "`", "")
	where := strings.Join(predicates, ",")
	if kind == "insert" {
		return table == "fcount" && list == "fuser,fyear,fmonth,fday,fweek,fweeknum,fhour,fsystem,fwindows,furl,fip,userid,nickname,classname,fuserid,classid" || table == "wap_log" && list == "siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip"
	}
	switch table {
	case "user":
		return where == "userid" && (list == "lastloginip,logintimes,lastlogintime" || list == "lastlogintime,logintimes,expr")
	case "fcount":
		return where == "fip,fuserid,userid" && list == "userid,nickname,classid,classname,ftime"
	case "vcount":
		return where == "vuser" && visitCounterShape.MatchString(list)
	}
	return false
}

var visitStringColumns = map[string]int{
	"fcount.fuser": 50, "fcount.fyear": 50, "fcount.fmonth": 50, "fcount.fday": 50, "fcount.fweek": 50, "fcount.fweeknum": 50, "fcount.fhour": 50,
	"fcount.fsystem": 50, "fcount.fwindows": 50, "fcount.furl": 250, "fcount.fip": 200, "fcount.nickname": 50, "fcount.classname": 0,
	"user.lastloginip": 20, "vcount.vip": 100, "vcount.vmonth": 10, "vcount.vyear": 10, "vcount.vweeknum": 50,
	"wap_log.oper_nickname": 50, "wap_log.oper_ip": 50, "wap_log.log_info": 0,
}

func visitDateColumn(table, column string) bool {
	return table == "fcount" && column == "ftime" || table == "user" && column == "lastlogintime" || table == "vcount" && (column == "vstarttime" || column == "vdate")
}

func visitNumericColumn(table, column string) bool {
	return strings.Contains("|"+map[string]string{"fcount": "fuserid|userid|classid", "user": "userid|logintimes|expr", "vcount": "vtoday|vyestaday|vtotal|vnowmonth|vpremonth|vnowyear|vweek|vtotal1", "wap_log": "siteid|oper_userid|oper_type"}[table]+"|", "|"+column+"|") && column != ""
}

func visitColumnAllowed(table, column string, insert bool) bool {
	if table == "user" {
		return !insert && (column == "lastloginip" || column == "lastlogintime" || column == "logintimes" || column == "expr")
	}
	if table == "vcount" {
		_, text := visitStringColumns[table+"."+column]
		return !insert && (text || visitDateColumn(table, column) || visitNumericColumn(table, column))
	}
	_, text := visitStringColumns[table+"."+column]
	return text || visitNumericColumn(table, column) || !insert && visitDateColumn(table, column)
}

func visitPredicateAllowed(table, column string) bool {
	return table == "fcount" && (column == "fip" || column == "fuserid" || column == "userid") || table == "user" && column == "userid" || table == "vcount" && column == "vuser"
}

func visitSQLTokens(source string) ([]visitToken, error) {
	var tokens []visitToken
	for i := 0; i < len(source); {
		c := source[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		if c == '\'' {
			i++
			var value strings.Builder
			closed := false
			for i < len(source) {
				if source[i] == '\'' {
					i++
					if i < len(source) && source[i] == '\'' {
						value.WriteByte('\'')
						i++
						continue
					}
					closed = true
					break
				}
				value.WriteByte(source[i])
				i++
			}
			if !closed {
				return nil, ErrVisitSQLPending
			}
			tokens = append(tokens, visitToken{"string", value.String()})
			continue
		}
		if strings.ContainsRune("(),=+-", rune(c)) {
			tokens = append(tokens, visitToken{"symbol", string(c)})
			i++
			continue
		}
		start, bracket := i, c == '['
		if bracket {
			i++
			start = i
		}
		for i < len(source) && (source[i] >= 'a' && source[i] <= 'z' || source[i] >= 'A' && source[i] <= 'Z' || source[i] >= '0' && source[i] <= '9' || source[i] == '_') {
			i++
		}
		if i == start {
			return nil, ErrVisitSQLPending
		}
		value := source[start:i]
		if bracket {
			if i >= len(source) || source[i] != ']' {
				return nil, ErrVisitSQLPending
			}
			i++
		}
		kind := "identifier"
		if !bracket && value[0] >= '0' && value[0] <= '9' {
			if _, err := strconv.ParseUint(value, 10, 64); err != nil {
				return nil, ErrVisitSQLPending
			}
			kind = "integer"
		}
		tokens = append(tokens, visitToken{kind, value})
	}
	return tokens, nil
}

// Quantization follows replayed datetime2 -> datetime -> smalldatetime casts.
// It does not establish equivalence of the engines' live clock sampling.
func visitSmallClockSQL(clock string) string {
	return fmt.Sprintf("TIMESTAMPADD(MINUTE,(SECOND(%[1]s)*1000+FLOOR((MICROSECOND(%[1]s)+500)/1000)>=29999),DATE_FORMAT(%[1]s,'%%Y-%%m-%%d %%H:%%i:00'))", clock)
}

func visitDateTimeClockSQL(clock string) string {
	return fmt.Sprintf("TIMESTAMPADD(MICROSECOND,FLOOR((FLOOR((FLOOR((MICROSECOND(%[1]s)+500)/1000)*3+5)/10)*1000+150)/300)*1000,DATE_FORMAT(%[1]s,'%%Y-%%m-%%d %%H:%%i:%%s'))", clock)
}

func visitMinuteClockSQL(clock string) string {
	return fmt.Sprintf("TIMESTAMPADD(MINUTE,(SECOND(%[1]s)*1000+FLOOR((MICROSECOND(%[1]s)+500)/1000)>=59999),DATE_FORMAT(%[1]s,'%%Y-%%m-%%d %%H:%%i:00'))", clock)
}
