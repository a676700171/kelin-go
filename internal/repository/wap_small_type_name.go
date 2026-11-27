package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapSmallTypeNameSQL = "SELECT `subclassname` FROM `wap2_smalltype` WHERE `siteid`=? AND `id`=?"

func smallTypeStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPSmallTypeNamePending, stage)
}

func parseWAPSmallTypeNameSQL(source legacy.Text) (int64, int64, error) {
	const prefix = "select subclassname from wap2_smalltype where siteid="
	if source == nil || !strings.HasPrefix(source.String(), prefix) {
		return 0, 0, smallTypeStoragePending("original SmallTypeName SELECT")
	}
	parts := strings.Split(strings.TrimPrefix(source.String(), prefix), " and id=")
	if len(parts) != 2 {
		return 0, 0, smallTypeStoragePending("SmallTypeName integer predicate")
	}
	values := [2]int64{}
	for i, part := range parts {
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != part {
			return 0, 0, smallTypeStoragePending("canonical parsed Int64 literal")
		}
		values[i] = n
	}
	return values[0], values[1], nil
}

func (c *WAPBLLConnection) QueryWAPSmallTypeName(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, smallTypeStoragePending("saved WapTool database provider")
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if command != 1 {
		return nil, smallTypeStoragePending("CommandType.Text")
	}
	site, id, err := parseWAPSmallTypeNameSQL(source)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, wapSmallTypeNameSQL, site, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, []string{"subclassname"}) {
		return nil, smallTypeStoragePending("exact subclassname projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	if len(types) != 1 || types[0].DatabaseTypeName() != "VARCHAR" {
		return nil, smallTypeStoragePending("original NVARCHAR to MySQL string mapping")
	}
	result := []*auth.WAPCountRow{}
	for rows.Next() {
		var value sql.NullString
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		if len(result) != 0 {
			return nil, smallTypeStoragePending("unique native first-row ordering witness")
		}
		var cell any = &auth.WAPCountDBNull{}
		if value.Valid {
			if !utf8.ValidString(value.String) {
				return nil, smallTypeStoragePending("subclassname UTF-8 mapping")
			}
			cell = &auth.WAPCountString{Value: legacy.TextFromString(value.String)}
		}
		result = append(result, &auth.WAPCountRow{Cells: map[string]any{"subclassname": cell}})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCountDataset(result), nil
}
