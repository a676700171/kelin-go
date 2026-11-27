package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Only the fixed table delimiter changes. Numeric literals are submitted
// unchanged: this method has no SqlParameter or CLR integer conversion.
func (c *WAPBLLConnection) QueryCodeWEB(ctx context.Context, source legacy.Text) (*auth.WAPTitleDataset, error) {
	if c == nil || c.Users.DB == nil {
		return nil, fmt.Errorf("%w: GetCode_WEB database mapping", auth.ErrWAPToWMLPending)
	}
	ctx, cancel := context.WithTimeout(ctx, c.Users.Timeout)
	defer cancel()
	conn, err := c.Users.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// Original ExecuteDataset opens SqlConnection before executing SQL. A
	// connection failure must not be replaced by a lexical/translation error.
	statement, err := prepareCodeWEBSQL(source)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, statement)
	if err != nil {
		var e *mysql.MySQLError
		if errors.As(err, &e) && e.Number == 1146 {
			return nil, fmt.Errorf("%w: GetCode_WEB original wap3_ModelFunc import", auth.ErrWAPToWMLPending)
		}
		return nil, err
	}
	defer rows.Close()
	result := &auth.WAPTitleDataset{Tables: [][]map[string]legacy.Text{{}}}
	for rows.Next() {
		var value sql.NullString
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		result.Tables[0] = append(result.Tables[0], map[string]legacy.Text{"htmlcontent": legacy.TextFromString(value.String)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return result, nil
}

func prepareCodeWEBSQL(source legacy.Text) (string, error) {
	const prefix = "select htmlcontent from [wap3_ModelFunc] where id ="
	if !strings.HasPrefix(source.String(), prefix) {
		return "", fmt.Errorf("%w: GetCode_WEB SQL structure", auth.ErrWAPToWMLPending)
	}
	// Constant-only original DbHelperSQL probes prove NUL is whitespace, not
	// truncation or digit concatenation. This substitution is outside literals.
	where := strings.ReplaceAll(strings.TrimPrefix(source.String(), prefix), "\x00", " ")
	parts := strings.Split(where, " and siteid=")
	if len(parts) != 2 {
		return "", fmt.Errorf("%w: GetCode_WEB raw SQL expression", auth.ErrWAPToWMLPending)
	}
	if strings.Trim(parts[0], " \t\r\n\v\f") == "" {
		return "", &TitleSQLError{156}
	}
	if strings.Trim(parts[1], " \t\r\n\v\f") == "" {
		return "", &TitleSQLError{102}
	}
	for _, value := range parts {
		if codeSQLInteger(value) {
			continue
		}
		if codeSQLInteger(legacy.TextFromString(value).Trim().String()) {
			// The 25 CLR whitespace units were independently submitted to the
			// original SQL Server. Only the six ASCII units are SQL whitespace;
			// leading U+1680 becomes an unknown identifier (207), others 102.
			number := 102
			if strings.HasPrefix(value, "\u1680") {
				number = 207
			}
			return "", &TitleSQLError{number}
		}
		return "", fmt.Errorf("%w: GetCode_WEB raw SQL expression", auth.ErrWAPToWMLPending)
	}
	return "select htmlcontent from `wap3_ModelFunc` where id =" + where, nil
}

func codeSQLInteger(value string) bool {
	value = strings.Trim(value, " \t\r\n\v\f")
	if len(value) != 0 && (value[0] == '+' || value[0] == '-') {
		value = value[1:]
	}
	if len(value) == 0 {
		return false
	}
	for _, c := range value {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
