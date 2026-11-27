package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkListDailyDDLProven(ddl string) bool {
	if i := strings.LastIndex(ddl, "\n) ENGINE="); i >= 0 {
		ddl = ddl[:i] + strings.ReplaceAll(userVisitWriteAutoIncrement.ReplaceAllString(ddl[i:], ""), "  ", " ")
	}
	return fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))) == "9B3F0780494274799C6DB01227F47925DC3CAE8F562886900B481800259880DD"
}

func linkListDDLProven(table, ddl string) bool {
	switch table {
	case "wap_link":
		return linkAddDDLProven(ddl)
	case "class":
		return linkReturnClassDDLProven(ddl)
	case "wap_vcount_everydate":
		return linkListDailyDDLProven(ddl)
	}
	return false
}

const linkListSessionSQL = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),CURRENT_TIMESTAMP(6)"

func guardWAPLinkList(ctx context.Context, conn *sql.Conn, view bool) error {
	var mode, zone, client, encoding, results, catalog, roles, clock string
	var auto int
	if err := conn.QueryRowContext(ctx, linkListSessionSQL).Scan(&mode, &zone, &auto, &client, &encoding, &results, &catalog, &roles, &clock); err != nil {
		return err
	}
	strict := false
	for _, flag := range strings.Split(mode, ",") {
		strict = strict || flag == "STRICT_TRANS_TABLES" || flag == "STRICT_ALL_TABLES"
	}
	if !strict || zone != "+08:00" || auto != 1 || client != "utf8mb4" || encoding != "utf8mb4" || results != "utf8mb4" || catalog == "" || roles != "NONE" || view && (clock < "1753-01-01" || clock >= "9999-12-31 23:59:59.998500") {
		return linkListStoragePending("session charset/autocommit/DATETIME profile")
	}
	tables := []string{"wap_link"}
	if view {
		tables = append(tables, "class", "wap_vcount_everydate")
	}
	for _, table := range tables {
		var name, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
			return err
		}
		if name != table || !linkListDDLProven(table, ddl) {
			return linkListStoragePending("mapped full " + table + " DDL")
		}
	}
	return nil
}

func linkListCell(column string, v sql.NullString) (any, error) {
	if !v.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	switch column {
	case "book_date", "last_time", "everyDate":
		if column == "book_date" {
			date, err := time.Parse("2006-01-02 15:04:05.999999", v.String)
			if err != nil || date.Before(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)) || date.After(time.Date(2079, 6, 6, 23, 59, 0, 0, time.UTC)) || date.Second() != 0 || date.Nanosecond() != 0 {
				return nil, linkListStoragePending("original SMALLDATETIME materialization")
			}
		}
		cell, err := signinListDateCell(v.String)
		if err != nil {
			return nil, linkListStoragePending("SQL DATETIME materialization " + column)
		}
		return cell, nil
	case "book_title", "book_author", "book_pub", "book_content", "classname", "redirectURL", "book_img":
		if !utf8.ValidString(v.String) {
			return nil, linkListStoragePending("UTF16 String materialization")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(v.String)}, nil
	default:
		bits := 64
		if column == "book_good" || column == "book_top" || column == "HangBiaoShi" {
			bits = 32
		}
		if column == "ishidden" || column == "Expr1" {
			bits = 16
		}
		n, err := strconv.ParseInt(v.String, 10, bits)
		if err != nil || strconv.FormatInt(n, 10) != v.String {
			return nil, linkListStoragePending("boxed integer materialization " + column)
		}
		if bits == 16 {
			return &auth.WAPLinkListInt16{Value: int16(n)}, nil
		}
		if bits == 32 {
			return &auth.WAPCounterInt32{Value: int32(n)}, nil
		}
		return &auth.WAPCountInt64{Value: n}, nil
	}
}

func queryWAPLinkListDataset(ctx context.Context, conn *sql.Conn, plan wapLinkListPlan) (*auth.WAPLinkListDataset, error) {
	rows, err := conn.QueryContext(ctx, plan.query, plan.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, linkListColumns) {
		return nil, linkListStoragePending("original26 column projection")
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(names))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		// Do not invent MySQL's unrestricted CHAR rendering for the original
		// SQL Server varchar(16) overflow fallback when the class is missing.
		if !cells[14].Valid && cells[2].Valid && len(cells[2].String) > 16 {
			return nil, linkListStoragePending("missing-class varchar(16) overflow")
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, len(names))}
		for i, name := range names {
			cell, err := linkListCell(name, cells[i])
			if err != nil {
				return nil, err
			}
			row.Cells[name] = cell
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCounterDataset(result), nil
}

func (c *WAPBLLConnection) linkListConnection(ctx context.Context) (*sql.Conn, error) {
	if c == nil || c.CommandDB == nil {
		return nil, linkListStoragePending("saved command pool")
	}
	return c.CommandDB.Conn(ctx)
}

func (c *WAPBLLConnection) QueryWAPLinkList(ctx context.Context, kind int32, source legacy.Text, params []*auth.WAPLinkListParameter) (*auth.WAPLinkListDataset, error) {
	conn, err := c.linkListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if kind != 1 {
		return nil, linkListStoragePending("CommandType.Text")
	}
	plan, err := planWAPLinkListPage(source, params)
	if err != nil {
		return nil, err
	}
	if err := guardWAPLinkList(ctx, conn, true); err != nil {
		return nil, err
	}
	if plan.search != nil {
		return queryLinkListSearch(ctx, conn, plan)
	}
	return queryWAPLinkListDataset(ctx, conn, plan)
}

func (c *WAPBLLConnection) ScalarWAPLinkCount(ctx context.Context, kind int32, source legacy.Text) (any, error) {
	conn, err := c.linkListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if kind != 1 {
		return nil, linkListStoragePending("scalar CommandType.Text")
	}
	plan, err := planWAPLinkListCount(source)
	if err != nil {
		return nil, err
	}
	if err := guardWAPLinkList(ctx, conn, false); err != nil {
		return nil, err
	}
	if plan.readClass {
		// Child Count reads base+class only. Do not use the view guard and add
		// unrelated daily-table/DATETIME failures to this scalar operation.
		var name, ddl string
		if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `class`").Scan(&name, &ddl); err != nil {
			return nil, err
		}
		if name != "class" || !linkListDDLProven("class", ddl) {
			return nil, linkListStoragePending("Count child class full DDL")
		}
	}
	if plan.search != nil {
		if plan.search.days {
			if err := guardLinkListDaysClock(ctx, conn); err != nil {
				return nil, err
			}
		}
		n, err := countLinkListSearch(ctx, conn, plan)
		if err != nil {
			return nil, err
		}
		return &auth.WAPCounterInt32{Value: n}, nil
	}
	var n int64
	if err := conn.QueryRowContext(ctx, plan.query, plan.args...).Scan(&n); err != nil {
		return nil, err
	}
	if n < 0 || n > math.MaxInt32 {
		return nil, linkListStoragePending("native SQL COUNT(*) Int32 overflow")
	}
	return &auth.WAPCounterInt32{Value: int32(n)}, nil
}
