package repository

import (
	"context"
	"database/sql"
	"regexp"
	"strings"

	"kelin-go/internal/legacy"
)

var wapBookViewPurchaseRMBPrefix = regexp.MustCompile(`(?i)^[ \t\r\n\x00]*update[ \t\r\n\x00]+(?:user|\[user\])[ \t\r\n\x00]+set[ \t\r\n\x00]+(?:rmb|\[rmb\])[ \t\r\n\x00]*=`)

const wapBookViewPurchaseRMBMin = "-922337203685477.5808"
const wapBookViewPurchaseRMBMax = "922337203685477.5807"
const wapBookViewPurchaseRMBStoredDomainSQL = "SELECT COUNT(*) FROM `user` WHERE `RMB`<" + wapBookViewPurchaseRMBMin + " OR `RMB`>" + wapBookViewPurchaseRMBMax

func isWAPBookViewPurchaseRMBWrite(source legacy.Text) bool {
	return wapBookViewPurchaseRMBPrefix.MatchString(source.String())
}

func planWAPBookViewPurchaseRMBWrite(source legacy.Text) (userVisitWritePlan, error) {
	clean, comment, err := chargeMoneyUncomment(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	tokens, literals, err := userVisitWriteTokens(clean)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "user" || !p.take("set") || p.ident() != "rmb" || !p.take("=") || p.ident() != "rmb" {
		return userVisitWritePlan{}, userVisitStoragePending("purchase RMB original assignment")
	}
	assignment := "`RMB`"
	var args []any
	op := ""
	if p.take("-") {
		op = "-"
	} else if p.take("+") {
		op = "+"
	}
	if op != "" {
		amount, err := chargeMoneyInteger(&p)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		// Both SQL MONEY and promoted NUMERIC arithmetic are exact at four
		// places for the witnessed signed Int64 integer domain. The column's
		// DECIMAL(19,4) range is wider than MONEY: force a native assignment
		// overflow in the same UPDATE, only for matched rows outside MONEY.
		expression := "`RMB`" + op + "CAST(? AS DECIMAL(38,0))"
		assignment = "CASE WHEN " + expression + " BETWEEN " + wapBookViewPurchaseRMBMin + " AND " + wapBookViewPurchaseRMBMax + " THEN " + expression + " ELSE 1000000000000000 END"
		args = append(args, amount, amount)
	} else if !comment {
		return userVisitWritePlan{}, userVisitStoragePending("purchase RMB operator/comment shape")
	}
	query := "UPDATE `user` SET `RMB`=" + assignment
	if p.take("where") {
		if p.ident() != "userid" || !p.take("=") {
			return userVisitWritePlan{}, userVisitStoragePending("purchase RMB original userid-only predicate")
		}
		user, err := chargeMoneyInteger(&p)
		if err != nil {
			return userVisitWritePlan{}, err
		}
		query += " WHERE `userid`=CAST(? AS DECIMAL(38,0))"
		args = append(args, user)
	} else if !comment {
		return userVisitWritePlan{}, userVisitStoragePending("purchase RMB missing original WHERE")
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("purchase RMB trailing expression/batch")
	}
	return userVisitWritePlan{table: "user", query: query, args: args}, nil
}

// The existing complete user DDL/trigger/session guard runs first. This is
// admission of the original stored MONEY domain, not a schema alteration.
func guardWAPBookViewPurchaseRMBWrite(ctx context.Context, conn *sql.Conn) error {
	var invalid int64
	if err := conn.QueryRowContext(ctx, wapBookViewPurchaseRMBStoredDomainSQL).Scan(&invalid); err != nil {
		return err
	}
	if invalid != 0 {
		return userVisitStoragePending("purchase stored RMB outside original SQL MONEY range")
	}
	return nil
}

type WAPBookViewPurchaseRMBOverflow struct{ Cause error }

func (*WAPBookViewPurchaseRMBOverflow) Error() string {
	return "original purchase RMB MONEY arithmetic/assignment overflow"
}
func (e *WAPBookViewPurchaseRMBOverflow) Unwrap() error { return e.Cause }
func (*WAPBookViewPurchaseRMBOverflow) CLRType() string { return "System.Data.SqlClient.SqlException" }
func (*WAPBookViewPurchaseRMBOverflow) SQLNumber() int  { return 8115 }

func wapBookViewPurchaseRMBOverflowMessage(message string) bool {
	return strings.Contains(strings.ToLower(message), "for column 'rmb'")
}
