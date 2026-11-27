package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const titleWMLSQLPrefix = "select book_content,book_content2 from [wap_wml] where id="

func titleWMLStoragePending(stage string) error {
	return fmt.Errorf("%w: getwml %s", auth.ErrWAPTitlePending, stage)
}

func prepareTitleWMLSQL(source legacy.Text) (string, error) {
	prefix := legacy.TextFromString(titleWMLSQLPrefix)
	if len(source) < len(prefix) || !slices.Equal(source[:len(prefix)], prefix) {
		return "", titleWMLStoragePending("SQL structure")
	}
	id := source[len(prefix):]
	valid, err := legacy.CLRIsNumericZhCN(id)
	if err != nil || !valid {
		return "", titleWMLStoragePending("original numeric selector domain")
	}
	// Keep the original literal, including signs/leading zeroes. CLR numeric
	// acceptance is not permission to normalize a different SQL expression.
	literal := strings.ReplaceAll(id.String(), "\x00", " ")
	if !codeSQLInteger(literal) {
		return "", titleWMLStoragePending("SQL numeric literal grammar")
	}
	return "select book_content,book_content2 from `wap_wml` where id=" + literal, nil
}

func (c *WAPBLLConnection) QueryTitleWML(ctx context.Context, source legacy.Text) (*auth.WAPTitleDataset, error) {
	if c == nil || c.Users.DB == nil {
		return nil, titleWMLStoragePending("database mapping")
	}
	ctx, cancel := context.WithTimeout(ctx, c.Users.Timeout)
	defer cancel()
	conn, err := c.Users.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	statement, err := prepareTitleWMLSQL(source)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, statement)
	if err != nil {
		var native *mysql.MySQLError
		if errors.As(err, &native) && (native.Number == 1146 || native.Number == 1054) {
			return nil, titleWMLStoragePending("original wap_wml projection unavailable")
		}
		return nil, err
	}
	defer rows.Close()
	data := &auth.WAPTitleDataset{Tables: [][]map[string]legacy.Text{{}}}
	for rows.Next() {
		var first, second sql.NullString
		if err := rows.Scan(&first, &second); err != nil {
			return nil, err
		}
		if !utf8.ValidString(first.String) || !utf8.ValidString(second.String) {
			return nil, titleWMLStoragePending("UTF-8 storage")
		}
		// SQL NULL is DataRow DBNull.ToString(), not a null String reference.
		data.Tables[0] = append(data.Tables[0], map[string]legacy.Text{
			"book_content": legacy.TextFromString(first.String), "book_content2": legacy.TextFromString(second.String),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return data, nil
}
