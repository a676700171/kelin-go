package repository

import (
	"regexp"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

var wapChargeMoneyPrefix = regexp.MustCompile(`(?i)^[ \t\r\n\x00]*update[ \t\r\n\x00]+(?:user|\[user\])[ \t\r\n\x00]+set[ \t\r\n\x00]+(?:money|\[money\])[ \t\r\n\x00]*=`)

// The prefix contains ASCII only. Keep the original UTF16 source for lexing;
// converting the complete SQL to Go text would lose its literal/NUL boundaries.
func isWAPChargeMoneyWrite(source legacy.Text) bool {
	return wapChargeMoneyPrefix.MatchString(source.String())
}

// SQL Server starts a line comment at adjacent --, without MySQL's following
// whitespace requirement. Removing it can remove WHERE: do not add it back.
// No other statement's lexer is changed by this original charge-only adapter.
func chargeMoneyUncomment(source legacy.Text) (legacy.Text, bool, error) {
	clean := make(legacy.Text, 0, len(source))
	comment := false
	for i := 0; i < len(source); i++ {
		if source[i] == '-' && i+1 < len(source) && source[i+1] == '-' {
			comment = true
			i += 2
			for i < len(source) && source[i] != '\r' && source[i] != '\n' {
				i++
			}
			if i == len(source) {
				break
			}
		}
		if source[i] == '\'' {
			return nil, false, userVisitStoragePending("charge money SQL quoted expression domain")
		}
		// Original SqlClient/SQL Server treats NUL as a token separator, but
		// not as a line-comment terminator or a C-string boundary.
		unit := source[i]
		if unit == 0 {
			unit = ' '
		}
		clean = append(clean, unit)
	}
	return clean, comment, nil
}

// A SQL integer literal is not Int64.Parse. Retain sign/leading zero bytes in
// parameters and leave actual arithmetic to the database, not a Go balance.
func chargeMoneyInteger(p *userVisitWriteParser) (string, error) {
	sign := ""
	if p.take("-") {
		sign = "-"
	} else if p.take("+") {
		sign = "+"
	}
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "integer" {
		return "", userVisitStoragePending("charge money SQL integer literal")
	}
	digits := p.tokens[p.pos].text
	p.pos++
	for _, unit := range digits {
		if unit < '0' || unit > '9' {
			return "", userVisitStoragePending("charge money SQL integer token domain")
		}
	}
	value := sign + digits
	if _, err := strconv.ParseInt(value, 10, 64); err != nil {
		return "", userVisitStoragePending("charge money SQL literal outside witnessed Int64 input domain")
	}
	return value, nil
}

func planWAPChargeMoneyWrite(source legacy.Text) (userVisitWritePlan, error) {
	clean, comment, err := chargeMoneyUncomment(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	tokens, literals, err := userVisitWriteTokens(clean)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "user" || !p.take("set") || p.ident() != "money" || !p.take("=") || p.ident() != "money" {
		return userVisitWritePlan{}, userVisitStoragePending("original charge money UPDATE shape")
	}
	assignment := "`money`"
	var args []any
	if p.take("-") {
		value, err := chargeMoneyInteger(&p)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		assignment = "CAST(`money` AS DECIMAL(38,0))-CAST(? AS DECIMAL(38,0))"
		args = append(args, value)
	} else if !comment {
		return userVisitWritePlan{}, userVisitStoragePending("original charge money subtraction/comment shape")
	}
	query := "UPDATE `user` SET `money`=" + assignment
	if p.take("where") {
		if p.ident() != "siteid" || !p.take("=") {
			return userVisitWritePlan{}, userVisitStoragePending("charge money site predicate")
		}
		site, err := chargeMoneyInteger(&p)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		if !p.take("and") || p.ident() != "userid" || !p.take("=") {
			return userVisitWritePlan{}, userVisitStoragePending("charge money user predicate")
		}
		user, err := chargeMoneyInteger(&p)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		query += " WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))"
		args = append(args, site, user)
	} else if !comment {
		return userVisitWritePlan{}, userVisitStoragePending("charge money missing original WHERE")
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("charge money trailing expression/batch")
	}
	return userVisitWritePlan{table: "user", query: query, args: args, chargeMoney: true}, nil
}

type WAPChargeMoneyWriteOverflow struct{ Cause error }

func (*WAPChargeMoneyWriteOverflow) Error() string {
	return "original charge money BIGINT arithmetic/assignment overflow"
}
func (e *WAPChargeMoneyWriteOverflow) Unwrap() error { return e.Cause }
func (*WAPChargeMoneyWriteOverflow) CLRType() string { return "System.Data.SqlClient.SqlException" }
func (*WAPChargeMoneyWriteOverflow) SQLNumber() int  { return 8115 }

func chargeMoneyOverflowMessage(message string) bool {
	return strings.Contains(strings.ToLower(message), "for column 'money'")
}
