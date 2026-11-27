package repository

import (
	"context"
	"database/sql"
	"slices"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapLinkReturnLatestClassSQL = "SELECT `classid`,`smallimg` FROM `class` WHERE `classid`=?"

// Latest gourl captures book_classid from the one loaded model. Do not issue
// the old subquery by LinkID again: a concurrent change must not switch classes.
func (c *WAPBLLConnection) ReadWAPLinkReturnLatestClass(ctx context.Context, capturedClassID int64) (*auth.WAPLinkReturnLatestClass, error) {
	if c == nil || c.CommandDB == nil || capturedClassID < 0 {
		return nil, linkReturnStoragePending("latest captured class scope")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	var name, ddl string
	if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `class`").Scan(&name, &ddl); err != nil {
		return nil, err
	}
	if name != "class" || !linkReturnClassDDLProven(ddl) {
		return nil, linkReturnStoragePending("latest class unique full DDL")
	}
	rows, err := conn.QueryContext(ctx, wapLinkReturnLatestClassSQL, capturedClassID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, []string{"classid", "smallimg"}) {
		return nil, linkReturnStoragePending("latest class projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != 2 || types[0].DatabaseTypeName() != "BIGINT" || types[1].DatabaseTypeName() != "TEXT" {
		return nil, linkReturnStoragePending("latest class provider types")
	}
	for i, typ := range types {
		nullable, known := typ.Nullable()
		if !known || nullable != (i == 1) {
			return nil, linkReturnStoragePending("latest class nullability")
		}
	}
	var result *auth.WAPLinkReturnLatestClass
	for rows.Next() {
		var id sql.NullInt64
		var small sql.NullString
		if err := rows.Scan(&id, &small); err != nil {
			return nil, err
		}
		if result != nil || !id.Valid || id.Int64 != capturedClassID || small.Valid && !utf8.ValidString(small.String) {
			return nil, linkReturnStoragePending("latest captured class row identity/UTF16")
		}
		result = &auth.WAPLinkReturnLatestClass{ID: id.Int64, SmallImage: legacy.TextFromString(small.String)}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return result, nil
}
