package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPTitleQueries struct {
	DB             *sql.DB
	Timeout        time.Duration
	GUID           func() (legacy.SQLGUID, error)
	NativeTieOrder bool
	OrderPolicy    TitleOrderPolicy
}

var errTitleOrderPending = fmt.Errorf("original TOP ordering unresolved: %w", auth.ErrWAPTitlePending)

func (c *WAPBLLConnection) QueryTitle(ctx context.Context, source legacy.Text) (*auth.WAPTitleDataset, error) {
	if c == nil || c.Users.DB == nil {
		return nil, fmt.Errorf("%w: GetTitle database mapping", auth.ErrWAPTitlePending)
	}
	return (WAPTitleQueries{DB: c.Users.DB, Timeout: c.Users.Timeout, NativeTieOrder: c.Users.NativeTitleTieOrder, OrderPolicy: c.Users.TitleOrderPolicy}).Query(ctx, source)
}

// Query translates the original SELECT structure, then performs real read-only
// MySQL access. It does not create tables, repair data, or return fixture rows.
func (r WAPTitleQueries) Query(ctx context.Context, source legacy.Text) (*auth.WAPTitleDataset, error) {
	if r.DB == nil {
		return nil, fmt.Errorf("%w: GetTitle database mapping", auth.ErrWAPTitlePending)
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// The original string overload opens SqlConnection before SQL execution.
	// A failed open must precede a malformed TOP/predicate translation.
	plan, err := parseTitleSQL(source)
	if err != nil {
		return nil, err
	}
	leaf := plan
	if plan.inner != nil {
		leaf = plan.inner
		if leaf.inner != nil || leaf.random {
			return nil, auth.ErrWAPTitlePending
		}
	}
	table, view, err := titleTableSource(leaf.table)
	if err != nil {
		return nil, err
	}
	if leaf.star && view {
		return nil, auth.ErrWAPTitlePending
	}
	columns := leaf.columns
	if view && leaf.class {
		columns += ",`__title_source_classid`,`__title_missing_classname`"
	}
	for i, name := range leaf.orderKeys {
		columns += fmt.Sprintf(",`%s` AS `__title_order_%d`", name, i)
	}
	statement := "SELECT " + columns + " FROM " + table + " WHERE " + leaf.where
	if leaf.order != "" {
		statement += " ORDER BY " + leaf.order
	}
	statement += " LIMIT ?"
	limit := leaf.top
	if plan.random && plan.top == 0 {
		limit = 0
	}
	readLimit := int64(limit)
	if limit != 0 {
		// Inspect the cutoff too: a tied winner for TOP 1 is just as unresolved
		// as a tie inside TOP 5. Never invent an ID tie-breaker across engines.
		readLimit++
	}
	args := append(slices.Clone(leaf.args), readLimit)
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, statement, args...)
	if err != nil {
		var e *mysql.MySQLError
		if errors.As(err, &e) {
			if e.Number == 1054 {
				return nil, &TitleSQLError{207}
			}
			if e.Number == 1146 {
				return nil, auth.ErrWAPTitlePending // Original table exists; target import is missing.
			}
		}
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	var result []map[string]legacy.Text
	var previousOrder []sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(names))
		dest := make([]any, len(names))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err = rows.Scan(dest...); err != nil {
			return nil, err
		}
		order := cells[len(cells)-len(leaf.orderKeys):]
		orderTypes := types[len(types)-len(leaf.orderKeys):]
		for _, typ := range orderTypes {
			switch typ.DatabaseTypeName() {
			case "BIGINT", "INT", "SMALLINT", "TINYINT", "MEDIUMINT", "DECIMAL", "DATETIME":
			default:
				return nil, auth.ErrWAPTitlePending // Original collation/float ordering is not proven.
			}
		}
		if len(result) != 0 && (len(order) == 0 || (!r.NativeTieOrder && !r.OrderPolicy.permitsEqualSourceKeys() && slices.Equal(order, previousOrder))) {
			// No ORDER BY is still unresolved. Exact-engine comparison also rejects
			// equal keys; source-key policy retains the database's permitted order.
			return nil, errTitleOrderPending
		}
		previousOrder = slices.Clone(order)
		if len(result) == int(limit) {
			break // The extra row was only a boundary witness, never a candidate.
		}
		if view && leaf.class {
			end := len(cells) - len(leaf.orderKeys)
			cid, missing := cells[end-2], cells[end-1]
			if missing.String == "1" && cid.Valid && len(cid.String) > 16 {
				// The source BIGINT->varchar(16) overflow/evaluation boundary under
				// nested TOP still needs replay; do not silently alter its result.
				return nil, auth.ErrWAPTitlePending
			}
		}
		row := make(map[string]legacy.Text, len(names))
		for i, name := range names {
			if name == "__title_source_classid" || name == "__title_missing_classname" || strings.HasPrefix(name, "__title_order_") {
				continue
			}
			text, err := titleCellText(cells[i], types[i].DatabaseTypeName())
			if err != nil {
				return nil, err
			}
			row[name] = text
		}
		result = append(result, row)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	if plan.random {
		type candidate struct {
			row map[string]legacy.Text
			key legacy.SQLGUID
		}
		items := make([]candidate, len(result))
		for i, row := range result {
			var key legacy.SQLGUID
			if r.GUID != nil {
				key, err = r.GUID()
			} else {
				key, err = legacy.NewSQLGUID(nil)
			}
			if err != nil {
				return nil, err
			}
			items[i] = candidate{row: row, key: key}
		}
		slices.SortStableFunc(items, func(a, b candidate) int { return legacy.CompareSQLGUID(a.key, b.key) })
		if len(items) > int(plan.top) {
			items = items[:int(plan.top)]
		}
		result = make([]map[string]legacy.Text, len(items))
		for i, item := range items {
			result[i] = item.row
		}
	}
	return &auth.WAPTitleDataset{Tables: [][]map[string]legacy.Text{result}}, nil
}

func titleCellText(value sql.NullString, typ string) (legacy.Text, error) {
	if !value.Valid {
		return legacy.Text{}, nil // Actual DBNull.ToString(), not a null string.
	}
	if strings.EqualFold(typ, "DATETIME") {
		d, err := time.ParseInLocation("2006-01-02 15:04:05", value.String, legacy.Shanghai())
		if err != nil {
			return nil, auth.ErrWAPTitlePending
		}
		return legacy.TextFromString(fmt.Sprintf("%d/%d/%d %d:%02d:%02d", d.Year(), d.Month(), d.Day(), d.Hour(), d.Minute(), d.Second())), nil
	}
	return legacy.TextFromString(value.String), nil
}
