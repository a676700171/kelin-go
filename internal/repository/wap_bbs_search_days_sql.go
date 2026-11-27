package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"kelin-go/internal/legacy"
)

const bbsSearchDaysClockProfileSQL = "SELECT @@session.time_zone,UTC_TIMESTAMP(6),TIMESTAMPDIFF(SECOND,UTC_TIMESTAMP(6),CURRENT_TIMESTAMP(6))"

func (p *bbsListPredicateParser) searchDaysAtom() (string, error) {
	if !p.take("datediff") || !p.take("(") || !p.take("dd") || !p.take(",") || p.ident() != "book_date" || !p.take(",") || !p.take("getdate") || !p.take("(") || !p.take(")") || !p.take(")") || !p.take("<") {
		return "", bbsListPending("Search days DATEDIFF shape")
	}
	index := p.pos
	if index < len(p.tokens) && (p.tokens[index].text == "+" || p.tokens[index].text == "-") {
		index++
	}
	if index < len(p.tokens) && p.tokens[index].kind == "integer" && len(p.tokens[index].text) > 100 {
		return "", bbsListPending("Search days overwidth SQL integer literal")
	}
	value, err := p.value()
	if err != nil {
		return "", err
	}
	p.dateClock = true
	// DATEDIFF counts calendar boundaries, not elapsed 24-hour intervals.
	// GETDATE is SQL DATETIME; retain its quantization and midnight carry.
	return "DATEDIFF(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",`book_date`) < " + value, nil
}

func validateBBSSearchDaysClock(zone, utc string, offset int) error {
	clock, err := time.Parse("2006-01-02 15:04:05.999999", utc)
	if err != nil {
		return bbsListPending("Search days SQL UTC clock storage")
	}
	_, expected := clock.In(legacy.Shanghai()).Zone()
	abs := expected
	sign := "+"
	if abs < 0 {
		sign, abs = "-", -abs
	}
	name := fmt.Sprintf("%s%02d:%02d", sign, abs/3600, abs%3600/60)
	if abs%60 != 0 || offset != expected || zone != name && zone != "Asia/Shanghai" {
		return bbsListPending("Search days SQL clock must explicitly match embedded Asia/Shanghai")
	}
	return nil
}

func requireBBSSearchDaysClock(ctx context.Context, conn *sql.Conn) error {
	var zone, utc string
	var offset int
	if err := conn.QueryRowContext(ctx, bbsSearchDaysClockProfileSQL).Scan(&zone, &utc, &offset); err != nil {
		return err
	}
	return validateBBSSearchDaysClock(zone, utc, offset)
}
