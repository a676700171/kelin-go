package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapCardIDPrefix = "select * from [wap2_smallType] where siteid = "
const wapCardIDMiddle = " and systype='card' and id in ("
const wapCardIDSelect = "SELECT * FROM `wap2_smallType` WHERE siteid=? AND id IN ("

var wapCardIDColumns = []string{"id", "siteid", "subclassName", "maker", "rank", "systype", "addtime", "HangBiaoShi"}
var wapCardIDTypes = []string{"BIGINT", "BIGINT", "VARCHAR", "BIGINT", "BIGINT", "VARCHAR", "DATETIME", "INT"}

func cardStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPCardIDNamesPending, stage)
}

func cardIntegerLiteral(value legacy.Text) (any, error) {
	// Both original predicates compare the same SQL BIGINT literal domain.
	n, err := rolePassIntegerLiteral(value)
	if err != nil {
		return nil, cardStoragePending("original SQL BIGINT literal outside verified domain")
	}
	return n, nil
}

func parseWAPCardIDSQL(source legacy.Text) (string, []any, error) {
	prefix, middle := legacy.TextFromString(wapCardIDPrefix), legacy.TextFromString(wapCardIDMiddle)
	if len(source) < len(prefix)+len(middle)+2 || !slices.Equal(source[:len(prefix)], prefix) || source[len(source)-1] != ')' {
		return "", nil, cardStoragePending("non-Card SELECT shape")
	}
	body := source[len(prefix) : len(source)-1]
	split := -1
	for i := 0; i+len(middle) <= len(body); i++ {
		if slices.Equal(body[i:i+len(middle)], middle) {
			if split >= 0 {
				return "", nil, cardStoragePending("ambiguous Card WHERE shape")
			}
			split = i
		}
	}
	if split < 0 {
		return "", nil, cardStoragePending("non-Card WHERE shape")
	}
	site, err := cardIntegerLiteral(body[:split])
	if err != nil {
		return "", nil, err
	}
	list := body[split+len(middle):]
	for _, unit := range list {
		if unit > 127 || unit == 0 {
			return "", nil, cardStoragePending("original IN literal encoding/grammar")
		}
	}
	ids := strings.Split(list.String(), ",")
	if len(ids) == 0 || ids[len(ids)-1] != "0" {
		return "", nil, cardStoragePending("original appended zero sentinel")
	}
	args := []any{site}
	for _, id := range ids {
		n, err := cardIntegerLiteral(legacy.TextFromString(id))
		if err != nil {
			return "", nil, err
		}
		args = append(args, n)
	}
	// The original NVARCHAR predicate is Chinese_PRC_CI_AS, not MySQL's
	// imported binary collation. Filter its verified ASCII domain after SELECT;
	// preserve the database's enumeration order without inventing ORDER BY.
	return wapCardIDSelect + strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",") + ")", args, nil
}

func cardTypeMatches(value string) (bool, error) {
	if len(legacy.TextFromString(value)) > 50 {
		return false, cardStoragePending("original systype NVARCHAR(50) storage range")
	}
	for _, unit := range []byte(value) {
		if unit != ' ' && !(unit >= 'A' && unit <= 'Z') && !(unit >= 'a' && unit <= 'z') {
			return false, cardStoragePending("original systype comparison outside verified ASCII letters/space domain")
		}
	}
	return strings.ToLower(strings.TrimRight(value, " ")) == "card", nil
}

func (c *WAPBLLConnection) QueryCardIDNames(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCardIDDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, cardStoragePending("saved WapTool command database mapping")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 {
		return nil, cardStoragePending("non-Text command type")
	}
	query, args, err := parseWAPCardIDSQL(source)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, wapCardIDColumns) {
		return nil, cardStoragePending("original Card projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != len(wapCardIDTypes) {
		return nil, cardStoragePending("original Card type count")
	}
	for i, typ := range types {
		nullable, known := typ.Nullable()
		if typ.DatabaseTypeName() != wapCardIDTypes[i] || !known || nullable != (i >= 6) {
			return nil, cardStoragePending("original Card type/nullability mapping")
		}
	}
	var result []*auth.WAPCardIDRow
	for rows.Next() {
		var cells [8]sql.NullString
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if !cells[5].Valid {
			continue
		}
		matches, err := cardTypeMatches(cells[5].String)
		if err != nil {
			return nil, err
		}
		if !matches {
			continue
		}
		var name any = &auth.WAPCountDBNull{}
		if cells[2].Valid {
			if !utf8.ValidString(cells[2].String) {
				return nil, cardStoragePending("Card UTF-8 to original UTF-16")
			}
			text := legacy.TextFromString(cells[2].String)
			if len(text) > 200 {
				return nil, cardStoragePending("original subclassName NVARCHAR(200) storage range")
			}
			name = &auth.WAPCountString{Value: text}
		}
		result = append(result, &auth.WAPCardIDRow{Cells: map[string]any{"subclassName": name}})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCardIDDataset(result), nil
}
