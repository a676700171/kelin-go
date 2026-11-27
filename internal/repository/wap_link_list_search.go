package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

type linkListSearch struct {
	column  string
	pattern legacy.Text
	days    bool
	limit   int64
}

func parseLinkListSearch(p *userVisitWriteParser, column string) (*linkListSearch, error) {
	if column == "(" {
		if !p.take("datediff") || !p.take("(") || !p.take("dd") || !p.take(",") || p.ident() != "book_date" || !p.take(",") || !p.take("getdate") || !p.take("(") || !p.take(")") || !p.take(")") || !p.take("<") {
			return nil, linkListStoragePending("original days grammar")
		}
		value, err := linkReturnNumber(p)
		if err != nil || !p.take(")") {
			return nil, linkListStoragePending("days SQL numeric literal")
		}
		limit, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, linkListStoragePending("days literal range")
		}
		return &linkListSearch{days: true, limit: limit}, nil
	}
	if !p.take("like") || p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "string" {
		return nil, linkListStoragePending("LIKE non-N literal grammar")
	}
	i, err := strconv.Atoi(p.tokens[p.pos].text)
	if err != nil || i < 0 || i >= len(p.literals) {
		return nil, linkListStoragePending("LIKE literal token identity")
	}
	p.pos++
	pattern, err := legacy.SQLVarCharCP936(p.literals[i])
	if err != nil {
		return nil, err
	}
	// The Page already chose/escaped the pattern. The lexer only unquotes its
	// SQL literal; no second Trim, escaping, percent wrapping or case folding.
	return &linkListSearch{column: column, pattern: pattern}, nil
}

func linkListDaysProjection() string {
	clock := visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")
	return "DATEDIFF(" + clock + ",`book_date`) AS `_link_days`,DATE_FORMAT(" + clock + ",'%Y-%m-%d %H:%i:%s.%f') AS `_link_clock`"
}

func guardLinkListDaysClock(ctx context.Context, conn *sql.Conn) error {
	var clock string
	if err := conn.QueryRowContext(ctx, "SELECT CURRENT_TIMESTAMP(6)").Scan(&clock); err != nil {
		return err
	}
	if _, err := time.Parse("2006-01-02 15:04:05.999999", clock); err != nil || clock < "1753-01-01" || clock >= "9999-12-31 23:59:59.998500" {
		return linkListStoragePending("days SQL DATETIME clock domain")
	}
	return nil
}

type linkListLike func(sql80resources.SQLText, sql80resources.SQLText) (sql80resources.SQLTruth, error)

func linkListMatcher(plan *linkListSearch) (linkListLike, error) {
	if plan == nil || plan.days {
		return nil, nil
	}
	bundle, err := sql80resources.OriginalPatternBundle()
	if err != nil {
		return nil, fmt.Errorf("%w: Link LIKE resource: %w", auth.ErrWAPLinkPending, err)
	}
	return bundle.Like, nil
}

func linkListTextMatches(ctx context.Context, cell sql.NullString, plan *linkListSearch, like linkListLike) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !cell.Valid {
		// Known SQL NULL is Unknown even when a non-NULL invocation would exceed
		// the emulator's allocation budget; the budget is not a SQL type width.
		return false, nil
	}
	width := 255
	if plan.column == "book_author" {
		width = 50
	}
	if !utf8.ValidString(cell.String) {
		return false, linkListStoragePending("LIKE subject UTF16 domain")
	}
	subject := legacy.TextFromString(cell.String)
	if len(subject) > width || like == nil {
		return false, linkListStoragePending("LIKE original subject width/matcher")
	}
	truth, err := like(sql80resources.SQLText{Units: subject}, sql80resources.SQLText{Null: plan.pattern == nil, Units: plan.pattern})
	if err != nil {
		return false, fmt.Errorf("%w: Link LIKE execution: %w", auth.ErrWAPLinkPending, err)
	}
	if truth != sql80resources.SQLTrue && truth != sql80resources.SQLFalse && truth != sql80resources.SQLUnknown {
		return false, linkListStoragePending("LIKE unknown SQL truth")
	}
	return truth == sql80resources.SQLTrue, nil
}

func linkListDaysMatches(dateCell, deltaCell, clockCell sql.NullString, limit int64) (bool, error) {
	if !clockCell.Valid {
		return false, linkListStoragePending("days NULL statement clock")
	}
	clock, err := time.Parse("2006-01-02 15:04:05.999999", clockCell.String)
	if err != nil || clock.Year() < 1753 || clock.Year() > 9999 || clock.Nanosecond()%1000000 != 0 {
		return false, linkListStoragePending("days statement DATETIME clock")
	}
	ms := clock.Nanosecond() / 1000000
	if ms%10 != 0 && ms%10 != 3 && ms%10 != 7 {
		return false, linkListStoragePending("days statement DATETIME quantum")
	}
	if !dateCell.Valid {
		if deltaCell.Valid {
			return false, linkListStoragePending("days NULL date has non-NULL delta")
		}
		return false, nil
	}
	date, err := time.Parse("2006-01-02 15:04:05.999999", dateCell.String)
	if err != nil || date.Before(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)) || date.After(time.Date(2079, 6, 6, 23, 59, 0, 0, time.UTC)) || date.Second() != 0 || date.Nanosecond() != 0 || !deltaCell.Valid {
		return false, linkListStoragePending("days original SMALLDATETIME/delta")
	}
	delta, err := strconv.ParseInt(deltaCell.String, 10, 32)
	if err != nil || strconv.FormatInt(delta, 10) != deltaCell.String {
		return false, linkListStoragePending("days SQL Int32 delta")
	}
	// Dates are civil labels from the +08 SQL session, not elapsed durations.
	// UTC midnights merely give overflow-safe Gregorian day ordinals.
	ordinal := func(t time.Time) int64 {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
	}
	if delta != ordinal(clock)-ordinal(date) {
		return false, linkListStoragePending("days SQL/civil delta mismatch")
	}
	return delta < limit, nil
}

func readLinkListSearchRows(ctx context.Context, conn *sql.Conn, plan wapLinkListPlan, names []string) ([][]sql.NullString, error) {
	rows, err := conn.QueryContext(ctx, plan.query, plan.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, names) {
		return nil, linkListStoragePending("private search projection")
	}
	var result [][]sql.NullString
	for rows.Next() {
		cells, targets := make([]sql.NullString, len(names)), make([]any, len(names))
		for i := range cells {
			targets[i] = &cells[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		result = append(result, cells)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return result, nil
}

func countLinkListSearch(ctx context.Context, conn *sql.Conn, plan wapLinkListPlan) (int32, error) {
	names := []string{plan.search.column}
	if plan.search.days {
		names = []string{"book_date", "_link_days", "_link_clock"}
	}
	rows, err := readLinkListSearchRows(ctx, conn, plan, names)
	if err != nil {
		return 0, err
	}
	like, err := linkListMatcher(plan.search)
	if err != nil {
		return 0, err
	}
	var count int32
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		var matched bool
		if plan.search.days {
			matched, err = linkListDaysMatches(row[0], row[1], row[2], plan.search.limit)
		} else {
			matched, err = linkListTextMatches(ctx, row[0], plan.search, like)
		}
		if err != nil {
			return 0, err
		}
		if matched {
			if count == math.MaxInt32 {
				return 0, linkListStoragePending("search SQL COUNT Int32 overflow")
			}
			count++
		}
	}
	return count, nil
}

type linkListSearchRow struct {
	cells    []sql.NullString
	id, hang int64
	hangNull bool
}

func linkListSearchKeys(cells []sql.NullString) (linkListSearchRow, error) {
	row := linkListSearchRow{cells: cells, hangNull: !cells[13].Valid}
	var err error
	row.id, err = strconv.ParseInt(cells[0].String, 10, 64)
	if !cells[0].Valid || err != nil || strconv.FormatInt(row.id, 10) != cells[0].String {
		return row, linkListStoragePending("search id sorting domain")
	}
	if !row.hangNull {
		row.hang, err = strconv.ParseInt(cells[13].String, 10, 32)
		if err != nil || strconv.FormatInt(row.hang, 10) != cells[13].String {
			return row, linkListStoragePending("search Hang sorting domain")
		}
	}
	return row, nil
}

func compareLinkListSearchRows(a, b linkListSearchRow) int {
	if a.id > b.id {
		return -1
	}
	if a.id < b.id {
		return 1
	}
	if a.hangNull != b.hangNull {
		if a.hangNull {
			return -1
		}
		return 1
	}
	if a.hang < b.hang {
		return -1
	}
	if a.hang > b.hang {
		return 1
	}
	return 0
}

func linkListSearchCut(rows []linkListSearchRow, top int32) ([]linkListSearchRow, error) {
	if top < 0 {
		return nil, &WAPLinkListSQLError{Number: 102}
	}
	if int64(top) >= int64(len(rows)) {
		return rows, nil
	}
	cut := int(top)
	if cut > 0 && compareLinkListSearchRows(rows[cut-1], rows[cut]) == 0 {
		start, end := cut-1, cut+1
		for start > 0 && compareLinkListSearchRows(rows[start-1], rows[cut]) == 0 {
			start--
		}
		for end < len(rows) && compareLinkListSearchRows(rows[end], rows[cut]) == 0 {
			end++
		}
		for i := start + 1; i < end; i++ {
			if !slices.Equal(rows[start].cells, rows[i].cells) {
				return nil, linkListStoragePending("search ambiguous TOP tie winner")
			}
		}
	}
	return rows[:cut], nil
}

func queryLinkListSearch(ctx context.Context, conn *sql.Conn, plan wapLinkListPlan) (*auth.WAPLinkListDataset, error) {
	names := slices.Clone(linkListColumns)
	if plan.search.days {
		names = append(names, "_link_days", "_link_clock")
	}
	raw, err := readLinkListSearchRows(ctx, conn, plan, names)
	if err != nil {
		return nil, err
	}
	like, err := linkListMatcher(plan.search)
	if err != nil {
		return nil, err
	}
	var selected []linkListSearchRow
	for _, cells := range raw {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var matched bool
		if plan.search.days {
			matched, err = linkListDaysMatches(cells[11], cells[26], cells[27], plan.search.limit)
		} else {
			column := 3
			if plan.search.column == "book_author" {
				column = 4
			}
			matched, err = linkListTextMatches(ctx, cells[column], plan.search, like)
		}
		if err != nil {
			return nil, err
		}
		if matched {
			row, err := linkListSearchKeys(cells[:26])
			if err != nil {
				return nil, err
			}
			selected = append(selected, row)
		}
	}
	sort.Slice(selected, func(i, j int) bool { return compareLinkListSearchRows(selected[i], selected[j]) < 0 })
	selected, err = linkListSearchCut(selected, plan.first)
	if err != nil {
		return nil, err
	}
	// Search uses the single id order, whose middle is the exact reverse. Do
	// not reuse this for class's non-reversed book_top composite order.
	sort.Slice(selected, func(i, j int) bool { return compareLinkListSearchRows(selected[i], selected[j]) > 0 })
	selected, err = linkListSearchCut(selected, plan.last)
	if err != nil {
		return nil, err
	}
	sort.Slice(selected, func(i, j int) bool { return compareLinkListSearchRows(selected[i], selected[j]) < 0 })
	var result []*auth.WAPCounterRow
	for _, selectedRow := range selected {
		cells := selectedRow.cells
		if !cells[14].Valid && cells[2].Valid && len(cells[2].String) > 16 {
			return nil, linkListStoragePending("search missing-class varchar16 overflow")
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, 26)}
		for i, name := range linkListColumns {
			cell, err := linkListCell(name, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[name] = cell
		}
		result = append(result, row)
	}
	return auth.NewWAPCounterDataset(result), nil
}
