package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// WapTool has a distinct four-column dataset read, not MobileUABLL.GetModel.
func (c *WAPBLLConnection) QueryWAPUAUBB(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
	pending := func(stage string) error {
		return fmt.Errorf("%w: GetUAUBB storage %s", auth.ErrWAPExtendPending, stage)
	}
	if c == nil || c.CommandDB == nil {
		return nil, pending("saved CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	const prefix = "select  namecn,nameen,mode,remark from wap2_mobile_ua where id="
	if command != 1 || !strings.HasPrefix(source.String(), prefix) {
		return nil, pending("original SELECT shape")
	}
	value := strings.TrimPrefix(source.String(), prefix)
	if _, err := bbsHasReplyInteger(legacy.TextFromString(value)); err != nil {
		return nil, pending("raw numeric id domain")
	}
	rows, err := conn.QueryContext(ctx, "SELECT `namecn`,`nameen`,`mode`,`remark` FROM `wap2_mobile_UA` WHERE `id`="+value)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	want := []string{"namecn", "nameen", "mode", "remark"}
	for i, name := range names {
		names[i] = strings.ToLower(name)
	}
	if !slices.Equal(names, want) {
		return nil, pending("four-column projection")
	}
	result := []*auth.WAPCounterRow{}
	for rows.Next() {
		var cells [4]sql.NullString
		if err := rows.Scan(&cells[0], &cells[1], &cells[2], &cells[3]); err != nil {
			return nil, err
		}
		row := &auth.WAPCounterRow{Cells: map[string]any{}}
		for i, cell := range cells {
			if cell.Valid {
				row.Cells[want[i]] = &auth.WAPCountString{Value: legacy.TextFromString(cell.String)}
			} else {
				row.Cells[want[i]] = &auth.WAPCountDBNull{}
			}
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
