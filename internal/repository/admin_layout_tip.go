package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var ErrAdminLayoutTipStoragePending = errors.New("original admin layout tip storage adapter pending")

type adminLayoutTipPlan struct {
	query, table string
	args         []any
	write        bool
}

// Accept only the eight SQL shapes emitted by original AddTop/AddDown.
// Keep string literals as UTF-16 until the original non-N CP936 conversion.
func planAdminLayoutTip(source legacy.Text) (adminLayoutTipPlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return adminLayoutTipPlan{}, fmt.Errorf("%w: token domain", ErrAdminLayoutTipStoragePending)
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	plan := adminLayoutTipPlan{}
	var column string
	if p.take("select") {
		column = p.ident()
		if !p.take("as") || p.ident() != "topdata" || !p.take("from") {
			return plan, ErrAdminLayoutTipStoragePending
		}
		plan.table = p.ident()
	} else if p.take("update") {
		plan.write = true
		plan.table = p.ident()
		if !p.take("set") {
			return plan, ErrAdminLayoutTipStoragePending
		}
		column = p.ident()
		if !p.take("=") || p.pos >= len(tokens) || tokens[p.pos].kind != "string" {
			return plan, ErrAdminLayoutTipStoragePending
		}
		index, _ := strconv.Atoi(tokens[p.pos].text)
		p.pos++
		value, err := legacy.ClassSQLText(literals[index], 0)
		if err != nil {
			return plan, fmt.Errorf("%w: non-N literal conversion", ErrAdminLayoutTipStoragePending)
		}
		plan.args = append(plan.args, value)
	} else {
		return plan, ErrAdminLayoutTipStoragePending
	}
	if !(plan.table == "user" && (column == "siteuptip" || column == "sitedowntip") || plan.table == "class" && (column == "introduce" || column == "sitedowntip")) || !p.take("where") {
		return plan, ErrAdminLayoutTipStoragePending
	}
	predicates := []string{"userid"}
	if plan.table == "class" {
		predicates = []string{"classid", "userid"}
	}
	var where []string
	for i, name := range predicates {
		if i != 0 && !p.take("and") || p.ident() != name || !p.take("=") {
			return plan, ErrAdminLayoutTipStoragePending
		}
		value, err := p.number()
		if err != nil {
			return plan, fmt.Errorf("%w: SQL numeric expression domain", ErrAdminLayoutTipStoragePending)
		}
		where = append(where, "`"+name+"`=CAST(? AS DECIMAL(38,0))")
		plan.args = append(plan.args, value)
	}
	if p.pos != len(tokens) {
		return plan, ErrAdminLayoutTipStoragePending
	}
	if plan.write {
		plan.query = "UPDATE `" + plan.table + "` SET `" + column + "`=?"
	} else {
		plan.query = "SELECT `" + column + "` AS `topdata` FROM `" + plan.table + "`"
	}
	plan.query += " WHERE " + strings.Join(where, " AND ")
	return plan, nil
}

// QueryLayoutTip consumes the complete original result, without LIMIT or a
// fabricated row. Callers retain SQL NULL separately from an empty string.
func (c *WAPBLLConnection) QueryLayoutTip(ctx context.Context, source legacy.Text) ([]sql.NullString, error) {
	if c == nil || c.CommandDB == nil {
		return nil, ErrAdminLayoutTipStoragePending
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// DbHelperSQL opens the connection before PrepareCommand sets 120 seconds.
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planAdminLayoutTip(source)
	if err != nil || plan.write {
		return nil, ErrAdminLayoutTipStoragePending
	}
	rows, err := conn.QueryContext(ctx, plan.query, plan.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []sql.NullString{}
	for rows.Next() {
		var value sql.NullString
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return result, nil
}

func (c *WAPBLLConnection) ExecLayoutTip(ctx context.Context, source legacy.Text) (int64, error) {
	if c == nil || c.CommandDB == nil {
		return 0, ErrAdminLayoutTipStoragePending
	}
	pool := c.CommandDB
	conn, err := pool.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planAdminLayoutTip(source)
	if err != nil || !plan.write {
		return 0, ErrAdminLayoutTipStoragePending
	}
	// Original DbHelperSQL opens before command preparation or adapter admission.
	if !database.LegacyCommandUsesMatchedRows(pool) {
		return 0, ErrAdminLayoutTipStoragePending
	}
	if err := guardAdminLayoutTipWrite(ctx, conn, plan.table); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return 0, err
	}
	return adminLayoutTipRowsAffected(result)
}

func guardAdminLayoutTipWrite(ctx context.Context, conn *sql.Conn, table string) error {
	switch table {
	case "user":
		return guardAdminLayoutTipUserWrite(ctx, conn)
	case "class":
		return guardWapIndexEditWrite(ctx, conn, "class", wapIndexEditClassDDLProven)
	default:
		return ErrAdminLayoutTipStoragePending
	}
}

func adminLayoutTipRowsAffected(result sql.Result) (int64, error) {
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < -2147483648 || count > 2147483647 {
		return 0, fmt.Errorf("%w: ExecuteNonQuery Int32 result", ErrAdminLayoutTipStoragePending)
	}
	return count, nil
}

func guardAdminLayoutTipUserWrite(ctx context.Context, conn *sql.Conn) error {
	var auto int
	var client, connection, results, catalog, roles string
	if err := conn.QueryRowContext(ctx, "SELECT @@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()").Scan(&auto, &client, &connection, &results, &catalog, &roles); err != nil {
		return err
	}
	if auto != 1 || client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" || roles != "NONE" {
		return ErrAdminLayoutTipStoragePending
	}
	return guardWAPWriteTableMetadata(ctx, conn, "user", userVisitWriteDDLProven, catalog)
}
