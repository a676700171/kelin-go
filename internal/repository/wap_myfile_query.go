package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var wapMyFileMessageShape = regexp.MustCompile(`^select count\(id\),\(select count\(id\) from wap_message where siteid=(-?[0-9]+) and  touserid=(-?[0-9]+)\) from wap_message where siteid=(-?[0-9]+) and isnew=1 and  touserid=(-?[0-9]+)$`)
var wapMyFileFriendShape = regexp.MustCompile(`^select count\(id\) from wap_friends where friendtype=0 and userid=(-?[0-9]+)$`)

const wapMyFileMessageSQL = "SELECT COUNT(`id`) AS `0`,(SELECT COUNT(`id`) FROM `wap_message` WHERE `siteid`=? AND `touserid`=?) AS `1` FROM `wap_message` WHERE `siteid`=? AND `isnew`=1 AND `touserid`=?"
const wapMyFileFriendSQL = "SELECT COUNT(`id`) AS `0` FROM `wap_friends` WHERE `friendtype`=0 AND `userid`=?"

func myFileReadPending(stage string) error {
	return fmt.Errorf("%w: statistics storage %s", auth.ErrWAPMyFilePending, stage)
}

func planWAPMyFileQuery(source legacy.Text) (string, []any, int, error) {
	parts := wapMyFileMessageShape.FindStringSubmatch(source.String())
	query, count := wapMyFileMessageSQL, 2
	if parts == nil {
		parts = wapMyFileFriendShape.FindStringSubmatch(source.String())
		query, count = wapMyFileFriendSQL, 1
	}
	if parts == nil {
		return "", nil, 0, myFileReadPending("original SELECT shape")
	}
	args := make([]any, len(parts)-1)
	for i, part := range parts[1:] {
		n, err := bbsHasReplyInteger(legacy.TextFromString(part))
		if err != nil {
			return "", nil, 0, myFileReadPending("raw numeric SQL literal")
		}
		args[i] = n
	}
	return query, args, count, nil
}

// Each DbHelper call opens the locally saved provider before setting its 120s
// command timeout. MyFile resolves that provider once for both calls.
func (c *WAPBLLConnection) QueryWAPMyFile(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, myFileReadPending("saved CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 {
		return nil, myFileReadPending("CommandType.Text")
	}
	query, args, count, err := planWAPMyFileQuery(source)
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	want := []string{"0"}
	if count == 2 {
		want = append(want, "1")
	}
	if !slices.Equal(names, want) {
		return nil, myFileReadPending("ordinal count projection")
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		values := make([]sql.NullInt64, count)
		dest := make([]any, count)
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := &auth.WAPCounterRow{Cells: make(map[string]any, count)}
		for i, value := range values {
			key := strconv.Itoa(i)
			if !value.Valid {
				row.Cells[key] = &auth.WAPCountDBNull{}
			} else if value.Int64 < 0 || value.Int64 > math.MaxInt32 {
				return nil, myFileReadPending("SQL Server COUNT overflow behavior")
			} else {
				row.Cells[key] = &auth.WAPCounterInt32{Value: int32(value.Int64)}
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
	if len(result) != 1 {
		return nil, myFileReadPending("aggregate row cardinality")
	}
	return auth.NewWAPCounterDataset(result), nil
}
